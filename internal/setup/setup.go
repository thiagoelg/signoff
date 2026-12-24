// Package setup gets everything that Signoff needs onto this computer:
// the GitHub CLI, git and a login.
package setup

import (
	"context"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/ghauth"
)

const (
	downloadTimeout = 10 * time.Minute
	// GitHub forgets a code after 15 minutes.
	loginTimeout = 16 * time.Minute
)

type Setup struct {
	dir      string
	releases string
	ctx      context.Context
	stop     context.CancelFunc
	running  sync.WaitGroup

	mu          sync.Mutex
	download    *core.Download
	downloading bool
	login       *core.Login
	cancelLogin context.CancelFunc
}

// New lets this process find programs in dir, where Signoff keeps the ones it downloads.
func New(dir string) *Setup {
	extendPath(dir)
	ctx, stop := context.WithCancel(context.Background())
	return &Setup{dir: dir, releases: ghauth.Releases, ctx: ctx, stop: stop, cancelLogin: func() {}}
}

// Close ends downloads and logins, and waits for them.
func (s *Setup) Close() {
	s.stop()
	s.running.Wait()
}

func (s *Setup) State() core.Setup {
	state := core.Setup{GH: ghTool(), Git: gitTool(), Accounts: []core.HostInfo{}}
	hosts, _ := ghauth.Discover()
	static := len(hosts) > 0
	for _, h := range hosts {
		static = static && h.Static != ""
		state.Accounts = append(state.Accounts, core.HostInfo{Name: h.Name, User: h.User})
	}
	state.GH.Found = state.GH.Found || static
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.download != nil {
		download := *s.download
		state.Download = &download
	}
	if s.login != nil {
		login := *s.login
		state.Login = &login
	}
	return state
}

// DownloadGH starts to download the GitHub CLI, unless that is already going on.
func (s *Setup) DownloadGH() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.downloading {
		return
	}
	s.downloading = true
	s.download = &core.Download{}
	s.running.Go(func() {
		ctx, cancel := context.WithTimeout(s.ctx, downloadTimeout)
		defer cancel()
		err := ghauth.Download(ctx, s.releases, s.dir, func(done, total int64) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.download.Done, s.download.Total = done, total
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		s.downloading = false
		s.download = nil
		if err != nil {
			s.download = &core.Download{Problem: err.Error()}
		}
	})
}

// Login starts to log in to host. It replaces a login that still waits for the user.
func (s *Setup) Login(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelLogin()
	ctx, cancel := context.WithTimeout(s.ctx, loginTimeout)
	login := &core.Login{Host: host}
	s.login, s.cancelLogin = login, cancel
	s.running.Go(func() {
		defer cancel()
		err := ghauth.Login(ctx, host, func(code, page string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			login.Code, login.Page = code, page
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.login != login {
			return
		}
		s.login = nil
		if err != nil {
			s.login = &core.Login{Host: host, Problem: err.Error()}
		}
	})
}

func (s *Setup) CancelLogin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelLogin()
	s.login = nil
}
