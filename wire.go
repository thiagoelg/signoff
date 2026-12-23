package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/codeintel/index"
	"github.com/thiagoelg/signoff/internal/codeintel/lsp"
	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/demo"
	"github.com/thiagoelg/signoff/internal/ghauth"
	"github.com/thiagoelg/signoff/internal/github"
	"github.com/thiagoelg/signoff/internal/gitrepo"
	"github.com/thiagoelg/signoff/internal/highlight"
	"github.com/thiagoelg/signoff/internal/store"
)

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
	hosts, err := hostsFor(o, &closers)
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
	symbols := index.New(events.RepoStatus)
	// Two servers can run side by side, and each one empties its folder on start.
	servers := lsp.New(filepath.Join(st.CacheDir("checkouts"), fmt.Sprint(os.Getpid())), st.TrustsRepo)
	closers = append(closers, servers.Close)

	byName := map[string]*ghauth.Host{}
	deps := app.Deps{
		Store: st, Highlighter: highlight.New(), Code: codeintel.New(servers, symbols), Searcher: symbols, Servers: servers,
		Events: events, ReadOnly: o.readOnly, Demo: o.demo, Version: version,
	}
	for _, h := range hosts {
		byName[h.Name] = h
		deps.Hosts = append(deps.Hosts, app.Host{Info: core.HostInfo{Name: h.Name, User: h.User}, GitHub: github.NewClient(h, o.readOnly)})
	}
	deps.OpenRepo = func(ref core.RepoRef) (app.Repo, error) {
		dir := filepath.Join(st.CacheDir("mirrors"), filepath.FromSlash(ref.Key()))
		if !strings.HasPrefix(dir, st.CacheDir("mirrors")+string(filepath.Separator)) {
			return nil, app.ErrInvalid
		}
		host := byName[ref.Host]
		return gitrepo.Open(dir, host.Git+"/"+ref.Owner+"/"+ref.Repo, credentialHelper(host))
	}
	a := app.New(deps)
	closers = append(closers, a.Close)
	return &built{app: a, close: closeAll}, nil
}

func hostsFor(o options, closers *[]func()) ([]*ghauth.Host, error) {
	if !o.demo {
		return ghauth.Discover()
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
	return hosts, nil
}

// credentialHelper lets git ask gh for the login, so tokens never show up in
// command lines or in the mirror's configuration.
func credentialHelper(h *ghauth.Host) string {
	gh, err := ghauth.GHPath()
	if err != nil || h.Static != "" {
		return ""
	}
	return fmt.Sprintf(`!"%s" auth git-credential`, filepath.ToSlash(gh))
}
