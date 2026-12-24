package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/demo"
	"github.com/thiagoelg/signoff/internal/ghauth"
	"github.com/thiagoelg/signoff/internal/github"
	"github.com/thiagoelg/signoff/internal/gitrepo"
	"github.com/thiagoelg/signoff/internal/highlight"
	"github.com/thiagoelg/signoff/internal/setup"
	"github.com/thiagoelg/signoff/internal/store"
)

// mirrorMaxAge is how long the mirror of a repository stays after its last use.
const mirrorMaxAge = 30 * 24 * time.Hour

type built struct {
	app   *app.App
	close func()
}

// build connects the modules. It is the only place that knows all of them.
func build(o options, data, cache string) (*built, error) {
	closers := []func(){}
	closeAll := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	found, err := hostsFor(o, &closers)
	if err != nil {
		closeAll()
		return nil, err
	}
	st, err := store.Open(data, cache)
	if err != nil {
		closeAll()
		return nil, err
	}
	events := app.NewEvents()
	mirrors := st.CacheDir("mirrors")
	helper := setup.New(filepath.Join(data, "tools"))
	closers = append(closers, helper.Close)
	a := app.New(app.Deps{
		FindHosts: func() ([]app.Host, error) {
			hosts, err := found()
			if err != nil {
				return nil, err
			}
			var out []app.Host
			for _, h := range hosts {
				out = append(out, connect(h, mirrors, o.readOnly))
			}
			return out, nil
		},
		ExpireRepos: func(ctx context.Context) { gitrepo.Expire(ctx, mirrors, mirrorMaxAge) },
		Store:       st, Highlighter: highlight.New(), Code: codeintel.New(events.RepoStatus), Setup: helper,
		Events: events, ReadOnly: o.readOnly, Demo: o.demo, Version: version,
	})
	closers = append(closers, a.Close)
	if err := a.Connect(); err != nil {
		closeAll()
		return nil, err
	}
	return &built{app: a, close: closeAll}, nil
}

func connect(h *ghauth.Host, mirrors string, readOnly bool) app.Host {
	return app.Host{
		Info:   core.HostInfo{Name: h.Name, User: h.User},
		GitHub: github.NewClient(h, readOnly),
		OpenRepo: func(ref core.RepoRef) (app.Repo, error) {
			dir := filepath.Join(mirrors, filepath.FromSlash(ref.Key()))
			if !strings.HasPrefix(dir, mirrors+string(filepath.Separator)) {
				return nil, app.ErrInvalid
			}
			return gitrepo.Open(dir, h.Git+"/"+ref.Owner+"/"+ref.Repo, h.CredentialHelper())
		},
	}
}

// hostsFor returns what lists the hosts. The demo starts its own hosts once.
func hostsFor(o options, closers *[]func()) (func() ([]*ghauth.Host, error), error) {
	if !o.demo {
		return ghauth.Discover, nil
	}
	dir, err := os.MkdirTemp("", "signoff-demo-")
	if err != nil {
		return nil, err
	}
	*closers = append(*closers, func() { _ = os.RemoveAll(dir) })
	hosts := []*ghauth.Host{}
	for _, start := range []func(string) (*demo.Hub, error){demo.Start, demo.StartEnterprise} {
		hub, err := start(dir)
		if err != nil {
			return nil, err
		}
		*closers = append(*closers, hub.Close)
		hosts = append(hosts, hub.Host())
	}
	return func() ([]*ghauth.Host, error) { return hosts, nil }, nil
}
