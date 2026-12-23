// Package lsp answers code questions with the language servers installed on
// this machine. It checks the revision out into a cache folder, because
// language servers work on real files.
package lsp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxWorkspaces = 2
	idleLimit     = 10 * time.Minute
	maxCheckout   = 60_000
)

// errNoAnswer makes the caller ask the next provider.
var errNoAnswer = errors.New("the language server cannot answer this")

type Provider struct {
	dir     string
	trusted func(core.RepoRef) bool

	mu         sync.Mutex
	workspaces map[string]*workspace
	closed     bool
}

type workspace struct {
	ws       codeintel.Workspace
	dir      string
	checkout func() error
	lastUsed time.Time
	servers  map[string]*server
}

type server struct {
	state   string
	err     error
	session *session
}

var _ codeintel.Provider = (*Provider)(nil)

// New uses dir for checkouts and empties it first. trusted decides whether
// servers that run repository code may start.
func New(dir string, trusted func(core.RepoRef) bool) *Provider {
	_ = os.RemoveAll(dir)
	p := &Provider{dir: dir, trusted: trusted, workspaces: map[string]*workspace{}}
	go p.stopIdle()
	return p
}

func (p *Provider) Name() string { return "language server" }

func (p *Provider) Prepare(ws codeintel.Workspace) {
	for i := range Catalog {
		spec := &Catalog[i]
		if !slices.ContainsFunc(ws.Focus, spec.handles) || spec.RunsRepoCode && !p.trusted(ws.Repo) {
			continue
		}
		if command := spec.find(); command != nil {
			p.launch(ws, spec, command)
		}
	}
}

func (p *Provider) launch(ws codeintel.Workspace, spec *Spec, command []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	w := p.workspaces[ws.Key()]
	if w == nil {
		p.evict(maxWorkspaces - 1)
		sum := sha256.Sum256([]byte(ws.Key()))
		w = &workspace{ws: ws, dir: filepath.Join(p.dir, hex.EncodeToString(sum[:8])), servers: map[string]*server{}}
		w.checkout = sync.OnceValue(func() error { return checkout(ws, w.dir) })
		p.workspaces[ws.Key()] = w
	}
	w.lastUsed = time.Now()
	if w.servers[spec.Name] != nil {
		return
	}
	srv := &server{state: "starting"}
	w.servers[spec.Name] = srv
	go func() {
		session, err := start(w, spec, command)
		p.mu.Lock()
		defer p.mu.Unlock()
		srv.session, srv.err, srv.state = session, err, "ready"
		if err != nil {
			srv.state = "failed"
			return
		}
		if p.workspaces[ws.Key()] != w {
			go session.stop()
		}
	}()
}

func checkout(ws codeintel.Workspace, dir string) error {
	ctx := context.Background()
	tree, err := ws.Source.Tree(ctx, ws.SHA)
	if err != nil {
		return err
	}
	if len(tree) > maxCheckout {
		return errors.New("the repository is too large to check out for a language server")
	}
	for _, f := range tree {
		// Language servers load their compiler and plugins from here, which would
		// run code from the pull request.
		if strings.HasPrefix(f.Path, "node_modules/") || strings.Contains(f.Path, "/node_modules/") {
			return errors.New("the repository contains node_modules, so language servers stay off")
		}
	}
	return ws.Source.Checkout(ctx, ws.SHA, dir)
}

func start(w *workspace, spec *Spec, command []string) (*session, error) {
	if err := w.checkout(); err != nil {
		return nil, err
	}
	s, err := startSession(context.Background(), spec, command, w.dir)
	if err != nil {
		return nil, err
	}
	// Opening a file makes the server load the project before the first question.
	for _, f := range w.ws.Focus {
		if spec.handles(f) && s.open(f) == nil {
			break
		}
	}
	return s, nil
}

// evict stops the least recently used workspaces until only keep are left.
func (p *Provider) evict(keep int) {
	for len(p.workspaces) > keep {
		var oldest string
		for key, w := range p.workspaces {
			if oldest == "" || w.lastUsed.Before(p.workspaces[oldest].lastUsed) {
				oldest = key
			}
		}
		p.drop(oldest)
	}
}

func (p *Provider) drop(key string) {
	w := p.workspaces[key]
	delete(p.workspaces, key)
	var running []*session
	for _, srv := range w.servers {
		if srv.session != nil {
			running = append(running, srv.session)
		}
	}
	go func() {
		for _, s := range running {
			s.stop()
		}
		_ = os.RemoveAll(w.dir)
		_ = os.Remove(w.dir + ".index")
	}()
}

func (p *Provider) stopIdle() {
	for range time.Tick(time.Minute) {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		for key, w := range p.workspaces {
			if time.Since(w.lastUsed) > idleLimit {
				p.drop(key)
			}
		}
		p.mu.Unlock()
	}
}

// Close stops every server and waits for them.
func (p *Provider) Close() {
	p.mu.Lock()
	p.closed = true
	var running []*session
	for key, w := range p.workspaces {
		for _, srv := range w.servers {
			if srv.session != nil {
				running = append(running, srv.session)
			}
		}
		delete(p.workspaces, key)
	}
	p.mu.Unlock()
	for _, s := range running {
		s.stop()
	}
	_ = os.RemoveAll(p.dir)
}

func (p *Provider) session(ws codeintel.Workspace, file string) *session {
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.workspaces[ws.Key()]
	if w == nil {
		return nil
	}
	w.lastUsed = time.Now()
	for i := range Catalog {
		srv := w.servers[Catalog[i].Name]
		if srv != nil && srv.session != nil && Catalog[i].handles(file) && srv.session.alive() {
			return srv.session
		}
	}
	return nil
}

func (p *Provider) Ready(ws codeintel.Workspace, file string) bool {
	return p.session(ws, file) != nil
}

func (p *Provider) Definition(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) ([]core.Location, error) {
	s := p.session(ws, q.Path)
	if s == nil || q.Line < 1 {
		return nil, errNoAnswer
	}
	return s.locate(ctx, "textDocument/definition", q)
}

func (p *Provider) References(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) ([]core.Location, error) {
	s := p.session(ws, q.Path)
	if s == nil || q.Line < 1 {
		return nil, errNoAnswer
	}
	return s.locate(ctx, "textDocument/references", q)
}

func (p *Provider) Hover(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) (core.Hover, error) {
	s := p.session(ws, q.Path)
	if s == nil || q.Line < 1 {
		return core.Hover{}, errNoAnswer
	}
	return s.hover(ctx, q)
}

// Status lists the servers that matter for the paths under review.
func (p *Provider) Status(ws codeintel.Workspace) []core.ServerStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []core.ServerStatus{}
	for i := range Catalog {
		spec := &Catalog[i]
		if !slices.ContainsFunc(ws.Focus, spec.handles) {
			continue
		}
		st := core.ServerStatus{Name: spec.Name, Languages: spec.Languages, Install: spec.Install, State: "available"}
		if spec.find() == nil {
			st.State = "missing"
		} else if spec.RunsRepoCode && !p.trusted(ws.Repo) {
			st.State = "untrusted"
		}
		if w := p.workspaces[ws.Key()]; w != nil && w.servers[spec.Name] != nil {
			srv := w.servers[spec.Name]
			st.State = srv.state
			if srv.err != nil {
				st.Error = srv.err.Error()
			} else if srv.session != nil && !srv.session.alive() {
				st.State, st.Error = "failed", errClosed.Error()
			}
		}
		out = append(out, st)
	}
	return out
}
