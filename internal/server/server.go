// Package server exposes the use cases of package app over HTTP on the loopback
// interface and serves the web UI.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxBody        = 8 << 20
	keepAlive      = 20 * time.Second
	contentPolicy  = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src * data:; media-src *; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	cookieLifetime = 365 * 24 * 60 * 60
)

// Desktop shows things outside of the server.
type Desktop interface {
	// OpenWindow shows a route of the web UI, in a tab of the default browser if asked.
	OpenWindow(route string, tab bool) error
	// OpenLink shows a web page in the default browser.
	OpenLink(url string) error
}

type Server struct {
	app      *app.App
	token    string
	web      fs.FS
	desktop  Desktop
	handler  http.Handler
	lifetime *lifetime
	codes    codes
}

// New serves the built web UI from web. Every request must carry token.
func New(a *app.App, token string, web fs.FS, desktop Desktop) *Server {
	s := &Server{app: a, token: token, web: web, desktop: desktop, lifetime: newLifetime(), codes: codes{expiry: map[string]time.Time{}}}
	mux := http.NewServeMux()
	s.routes(mux)
	mux.Handle("GET /", s.static())
	s.handler = s.guard(limitAgents(mux))
	return s
}

// SignInCode returns a code that lets one browser sign in with "/?code=".
func (s *Server) SignInCode() string { return s.codes.create() }

// Unused is closed when the last window has closed.
func (s *Server) Unused() <-chan struct{} { return s.lifetime.over }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// cookieName includes the port, because browsers share cookies between all ports of a host.
func cookieName(r *http.Request) string {
	_, port, _ := net.SplitHostPort(r.Host)
	return "signoff_" + port
}

func (s *Server) valid(token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}

// guard keeps other web sites and other users of this machine away from the
// user's GitHub login.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A foreign host name means a DNS rebinding attack.
		if !isLoopback(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if c, err := r.Cookie(cookieName(r)); err == nil && token == "" {
			token = c.Value
		}
		if code := r.URL.Query().Get("code"); code != "" && r.Method == http.MethodGet && r.URL.Path == "/" {
			signedIn := s.valid(token)
			// Another user could read the code before the browser uses it.
			redeemed := (signedIn || fromSameUser(r)) && s.codes.redeem(code)
			if !signedIn && !redeemed {
				http.Error(w, "this link has expired; open Signoff again", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName(r), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: cookieLifetime})
			target := "/"
			if open := r.URL.Query().Get("open"); open != "" {
				target += "#/" + strings.TrimLeft(open, "/#")
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		if !s.valid(token) {
			http.Error(w, "open this page from Signoff", http.StatusForbidden)
			return
		}
		// Browsers cannot send a custom header across origins without a preflight,
		// which this server never answers.
		if r.Method != http.MethodGet && r.Header.Get(core.ClientHeader) == "" {
			http.Error(w, "missing "+core.ClientHeader+" header", http.StatusForbidden)
			return
		}
		if r.Header.Get("Authorization") == "" {
			s.lifetime.extend(reloadTime)
		} else {
			// Only windows use the cookie. Everybody else may be about to open a window.
			s.lifetime.extend(openTime)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

type statusError interface {
	error
	HTTPStatus() int
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	var withStatus statusError
	switch {
	case errors.As(err, &withStatus):
		status = withStatus.HTTPStatus()
	case errors.Is(err, app.ErrInvalid):
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func readBody(w http.ResponseWriter, r *http.Request, out any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("%w: %v", app.ErrInvalid, err)
	}
	return nil
}

func repoRef(r *http.Request) core.RepoRef {
	return core.RepoRef{Host: r.PathValue("host"), Owner: r.PathValue("owner"), Repo: r.PathValue("repo")}
}

func pullRef(r *http.Request) (core.PRRef, error) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		return core.PRRef{}, fmt.Errorf("%w: bad pull request number", app.ErrInvalid)
	}
	return core.PRRef{RepoRef: repoRef(r), Number: n}, nil
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	s.lifetime.windowOpened()
	defer s.lifetime.windowClosed()
	events, cancel := s.app.Events.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case ev := <-events:
			data, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		case <-tick.C:
			_, _ = fmt.Fprint(w, ": keep-alive\n\n")
		case <-r.Context().Done():
			return
		}
		flusher.Flush()
	}
}
