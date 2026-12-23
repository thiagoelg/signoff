// Package codeintel answers "where is this defined" and "who uses this" for one
// revision of a repository. Providers do the work; Service picks between them.
package codeintel

import (
	"context"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

// Source gives providers access to the files of a repository.
type Source interface {
	Tree(ctx context.Context, sha string) ([]core.TreeEntry, error)
	FetchBlobs(ctx context.Context, sha string, wanted map[string]bool) error
	ReadBlobs(ctx context.Context, oids []string, maxSize int, fn func(i int, data []byte)) error
	Checkout(ctx context.Context, sha, target string) error
}

type Workspace struct {
	Repo   core.RepoRef
	SHA    string
	Source Source
	// Focus lists the paths under review. Providers may use it to limit their work.
	Focus []string
}

func (w Workspace) Key() string { return w.Repo.Key() + "@" + w.SHA }

// Provider is one engine. To add an engine, implement this interface and pass
// the value to New in main.
type Provider interface {
	Name() string
	// Prepare starts loading in the background and must return quickly.
	Prepare(ws Workspace)
	// Ready reports whether the provider can answer for this file right now.
	Ready(ws Workspace, path string) bool
	Definition(ctx context.Context, ws Workspace, q core.CodeQuery) ([]core.Location, error)
	References(ctx context.Context, ws Workspace, q core.CodeQuery) ([]core.Location, error)
	Hover(ctx context.Context, ws Workspace, q core.CodeQuery) (core.Hover, error)
}

const (
	preferredTimeout = 1500 * time.Millisecond
	maxLocations     = 500
)

type Service struct {
	providers []Provider
}

// New takes the providers in order of preference. The last one is the fallback
// and gets as much time as the caller allows.
func New(providers ...Provider) *Service {
	return &Service{providers: providers}
}

func (s *Service) Prepare(ws Workspace) {
	for _, p := range s.providers {
		p.Prepare(ws)
	}
}

// Fallback returns the provider that covers every language.
func (s *Service) Fallback() Provider { return s.providers[len(s.providers)-1] }

type lookup func(Provider, context.Context) ([]core.Location, error)

func (s *Service) Definition(ctx context.Context, ws Workspace, q core.CodeQuery) (core.CodeAnswer, error) {
	return s.locate(ctx, ws, q, func(p Provider, ctx context.Context) ([]core.Location, error) {
		return p.Definition(ctx, ws, q)
	})
}

func (s *Service) References(ctx context.Context, ws Workspace, q core.CodeQuery) (core.CodeAnswer, error) {
	return s.locate(ctx, ws, q, func(p Provider, ctx context.Context) ([]core.Location, error) {
		return p.References(ctx, ws, q)
	})
}

func (s *Service) locate(ctx context.Context, ws Workspace, q core.CodeQuery, find lookup) (core.CodeAnswer, error) {
	answer := core.CodeAnswer{Locations: []core.Location{}}
	err := s.each(ctx, ws, q.Path, func(p Provider, ctx context.Context) (bool, error) {
		found, err := find(p, ctx)
		if err != nil || len(found) == 0 {
			return false, err
		}
		answer.Provider = p.Name()
		answer.Truncated = len(found) > maxLocations
		answer.Locations = found[:min(len(found), maxLocations)]
		return true, nil
	})
	return answer, err
}

func (s *Service) Hover(ctx context.Context, ws Workspace, q core.CodeQuery) (core.Hover, error) {
	var hover core.Hover
	err := s.each(ctx, ws, q.Path, func(p Provider, ctx context.Context) (bool, error) {
		h, err := p.Hover(ctx, ws, q)
		if err != nil || h.Signature == "" {
			return false, err
		}
		h.Provider = p.Name()
		hover = h
		return true, nil
	})
	return hover, err
}

// each asks the ready providers in order until one answers. Only the fallback's
// error is reported, because a failing language server must not break navigation.
func (s *Service) each(ctx context.Context, ws Workspace, path string, ask func(Provider, context.Context) (bool, error)) error {
	for i, p := range s.providers {
		last := i == len(s.providers)-1
		if !last && !p.Ready(ws, path) {
			continue
		}
		askCtx, cancel := ctx, context.CancelFunc(func() {})
		if !last {
			askCtx, cancel = context.WithTimeout(ctx, preferredTimeout)
		}
		done, err := ask(p, askCtx)
		cancel()
		if done {
			return nil
		}
		if last && err != nil {
			return err
		}
	}
	return nil
}
