package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/core"
)

type handler func(w http.ResponseWriter, r *http.Request) (any, error)

func handle(fn handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(w, r)
		switch {
		case err != nil:
			writeError(w, err)
		case v == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, http.StatusOK, v)
		}
	}
}

// onPull adapts a handler that works on one pull request.
func onPull(fn func(r *http.Request, ref core.PRRef) (any, error)) http.HandlerFunc {
	return handle(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		ref, err := pullRef(r)
		if err != nil {
			return nil, err
		}
		return fn(r, ref)
	})
}

// onPullBody is onPull with a decoded JSON body.
func onPullBody[T any](fn func(ctx context.Context, ref core.PRRef, body T) (any, error)) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		ref, err := pullRef(r)
		if err != nil {
			return nil, err
		}
		var body T
		if err := readBody(w, r, &body); err != nil {
			return nil, err
		}
		return fn(r.Context(), ref, body)
	})
}

func (s *Server) routes(mux *http.ServeMux) {
	a := s.app
	mux.HandleFunc("GET /api/boot", handle(func(http.ResponseWriter, *http.Request) (any, error) { return a.Boot(), nil }))
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("POST /api/open", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var link struct{ URL string }
		if err := readBody(w, r, &link); err != nil {
			return nil, err
		}
		u, err := url.Parse(link.URL)
		if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
			return nil, fmt.Errorf("%w: %q is not a web address", app.ErrInvalid, link.URL)
		}
		return nil, s.desktop.OpenLink(u.String())
	}))
	mux.HandleFunc("POST /api/code", handle(func(http.ResponseWriter, *http.Request) (any, error) {
		return core.SignIn{Code: s.SignInCode()}, nil
	}))
	mux.HandleFunc("POST /api/window", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var window core.WindowRequest
		if err := readBody(w, r, &window); err != nil {
			return nil, err
		}
		return nil, s.desktop.OpenWindow(window.Route, window.Tab)
	}))
	mux.HandleFunc("GET /api/setup", handle(func(http.ResponseWriter, *http.Request) (any, error) { return a.Setup.State(), nil }))
	mux.HandleFunc("POST /api/setup/download", handle(func(http.ResponseWriter, *http.Request) (any, error) {
		a.Setup.DownloadGH()
		return nil, nil
	}))
	mux.HandleFunc("POST /api/setup/login", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var login core.LoginRequest
		if err := readBody(w, r, &login); err != nil {
			return nil, err
		}
		return nil, a.Login(login.Host)
	}))
	mux.HandleFunc("DELETE /api/setup/login", handle(func(http.ResponseWriter, *http.Request) (any, error) {
		a.Setup.CancelLogin()
		return nil, nil
	}))
	mux.HandleFunc("POST /api/setup/finish", handle(func(http.ResponseWriter, *http.Request) (any, error) { return nil, a.Connect() }))
	mux.HandleFunc("PUT /api/settings", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var settings core.Settings
		if err := readBody(w, r, &settings); err != nil {
			return nil, err
		}
		return nil, a.SaveSettings(settings)
	}))
	mux.HandleFunc("GET /api/board/{host}", handle(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if r.URL.Query().Has("cached") {
			if board := a.CachedBoard(r.PathValue("host")); board != nil {
				return board, nil
			}
			return nil, nil
		}
		return a.Board(r.Context(), r.PathValue("host"))
	}))
	mux.HandleFunc("GET /api/avatar/{host}", s.avatar)
	mux.HandleFunc("GET /api/repos/{host}", handle(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return a.FollowedRepos(r.Context(), r.PathValue("host"))
	}))
	mux.HandleFunc("GET /api/search/{host}", handle(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return a.Search(r.Context(), r.PathValue("host"), r.URL.Query().Get("q"))
	}))
	mux.HandleFunc("POST /api/markdown/{host}/{owner}/{repo}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var body struct {
			Text string `json:"text"`
		}
		if err := readBody(w, r, &body); err != nil {
			return nil, err
		}
		html, err := a.Markdown(r.Context(), repoRef(r), body.Text)
		return map[string]string{"html": html}, err
	}))

	const pull = "/api/pulls/{host}/{owner}/{repo}/{number}"
	s.readRoutes(mux, pull)
	s.codeRoutes(mux, pull)
	s.draftRoutes(mux, pull)
	s.writeRoutes(mux, pull)
}

func (s *Server) avatar(w http.ResponseWriter, r *http.Request) {
	picture, err := s.app.Avatar(r.Context(), r.PathValue("host"), r.URL.Query().Get("url"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(picture))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(picture)
}

func (s *Server) readRoutes(mux *http.ServeMux, pull string) {
	a := s.app
	mux.HandleFunc("GET "+pull, onPull(func(r *http.Request, ref core.PRRef) (any, error) { return a.Pull(r.Context(), ref) }))
	mux.HandleFunc("GET "+pull+"/cached", onPull(func(_ *http.Request, ref core.PRRef) (any, error) {
		if b := a.Cached(ref); b != nil {
			return b, nil
		}
		return nil, nil
	}))
	mux.HandleFunc("GET "+pull+"/conversation", onPull(func(r *http.Request, ref core.PRRef) (any, error) { return a.Conversation(r.Context(), ref) }))
	mux.HandleFunc("GET "+pull+"/diff", onPull(func(r *http.Request, ref core.PRRef) (any, error) { return a.Diff(r.Context(), ref) }))
	mux.HandleFunc("GET "+pull+"/range", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		q := r.URL.Query()
		return a.RangeDiff(r.Context(), ref, q.Get("from"), q.Get("to"), q.Get("w") == "1")
	}))
	mux.HandleFunc("GET "+pull+"/omitted", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.OmittedFile(r.Context(), ref, r.URL.Query().Get("path"))
	}))
	mux.HandleFunc("GET "+pull+"/tokens", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		q := r.URL.Query()
		return a.Tokens(r.Context(), ref, q.Get("diff"), q.Get("path"))
	}))
	mux.HandleFunc("GET "+pull+"/viewed", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		d, err := a.Diff(r.Context(), ref)
		if err != nil {
			return nil, err
		}
		return a.Viewed(r.Context(), ref, d), nil
	}))
}

func codeQuery(r *http.Request) core.CodeQuery {
	q := r.URL.Query()
	line, _ := strconv.Atoi(q.Get("line"))
	column, _ := strconv.Atoi(q.Get("column"))
	return core.CodeQuery{Path: q.Get("path"), Line: line, Column: column, Word: q.Get("word"), Qualifier: q.Get("qualifier")}
}

func (s *Server) codeRoutes(mux *http.ServeMux, pull string) {
	a := s.app
	mux.HandleFunc("POST "+pull+"/prepare", onPull(func(_ *http.Request, ref core.PRRef) (any, error) {
		a.PrepareCode(ref)
		return nil, nil
	}))
	mux.HandleFunc("GET "+pull+"/definition", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.Definition(r.Context(), ref, codeQuery(r))
	}))
	mux.HandleFunc("GET "+pull+"/references", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.References(r.Context(), ref, codeQuery(r))
	}))
	mux.HandleFunc("GET "+pull+"/hover", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.Hover(r.Context(), ref, codeQuery(r))
	}))
	mux.HandleFunc("GET "+pull+"/symbols", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.Symbols(r.Context(), ref, r.URL.Query().Get("q"))
	}))
	mux.HandleFunc("GET "+pull+"/search", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return a.SearchCode(r.Context(), ref, r.URL.Query().Get("q"))
	}))
	mux.HandleFunc("GET "+pull+"/paths", onPull(func(r *http.Request, ref core.PRRef) (any, error) { return a.Paths(r.Context(), ref) }))
	mux.HandleFunc("GET "+pull+"/file", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		q := r.URL.Query()
		return a.File(r.Context(), ref, q.Get("sha"), q.Get("path"))
	}))
}

func (s *Server) draftRoutes(mux *http.ServeMux, pull string) {
	a := s.app
	mux.HandleFunc("GET "+pull+"/drafts", onPull(func(_ *http.Request, ref core.PRRef) (any, error) { return a.Drafts(ref) }))
	mux.HandleFunc("PUT "+pull+"/drafts", onPullBody(func(ctx context.Context, ref core.PRRef, d core.Draft) (any, error) {
		return a.SaveDraft(ref, agentOf(ctx), d)
	}))
	mux.HandleFunc("DELETE "+pull+"/drafts/{id}", onPull(func(r *http.Request, ref core.PRRef) (any, error) {
		return nil, a.DeleteDraft(ref, agentOf(r.Context()), r.PathValue("id"))
	}))
	mux.HandleFunc("PUT "+pull+"/draft-body", onPullBody(func(ctx context.Context, ref core.PRRef, b textBody) (any, error) {
		return nil, a.SetReviewBody(ref, agentOf(ctx), b.Body)
	}))
}

type textBody struct {
	Body string `json:"body"`
}

func (s *Server) writeRoutes(mux *http.ServeMux, pull string) {
	a := s.app
	mux.HandleFunc("POST "+pull+"/submit", onPullBody(func(ctx context.Context, ref core.PRRef, sub core.Submission) (any, error) {
		return nil, a.Submit(ctx, ref, sub)
	}))
	type viewedBody struct {
		ID     string `json:"id"`
		Path   string `json:"path"`
		SHA    string `json:"sha"`
		Viewed bool   `json:"viewed"`
	}
	mux.HandleFunc("PUT "+pull+"/viewed", onPullBody(func(ctx context.Context, ref core.PRRef, b viewedBody) (any, error) {
		return nil, a.SetViewed(ctx, ref, b.ID, b.Path, b.SHA, b.Viewed)
	}))
	type commentBody struct {
		SHA   string     `json:"sha"`
		Draft core.Draft `json:"draft"`
	}
	mux.HandleFunc("POST "+pull+"/comment-now", onPullBody(func(ctx context.Context, ref core.PRRef, b commentBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.CommentNow(ctx, ref, b.SHA, b.Draft) })
	}))
	mux.HandleFunc("POST "+pull+"/comments", onPullBody(func(ctx context.Context, ref core.PRRef, b textBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.CommentOnPR(ctx, ref, b.Body) })
	}))
	type editBody struct {
		ID     int64  `json:"id"`
		OnCode bool   `json:"onCode"`
		Body   string `json:"body"`
	}
	mux.HandleFunc("POST "+pull+"/reply", onPullBody(func(ctx context.Context, ref core.PRRef, b editBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.Reply(ctx, ref, b.ID, b.Body) })
	}))
	mux.HandleFunc("PATCH "+pull+"/comments", onPullBody(func(ctx context.Context, ref core.PRRef, b editBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error {
			return gh.EditComment(ctx, ref, b.ID, b.OnCode, b.Body)
		})
	}))
	mux.HandleFunc("DELETE "+pull+"/comments", onPullBody(func(ctx context.Context, ref core.PRRef, b editBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.DeleteComment(ctx, ref, b.ID, b.OnCode) })
	}))
	type resolveBody struct {
		ID       string `json:"id"`
		Resolved bool   `json:"resolved"`
	}
	mux.HandleFunc("PUT "+pull+"/resolve", onPullBody(func(ctx context.Context, ref core.PRRef, b resolveBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.ResolveThread(ctx, b.ID, b.Resolved) })
	}))
	type mergeBody struct {
		Method string `json:"method"`
		SHA    string `json:"sha"`
	}
	mux.HandleFunc("POST "+pull+"/merge", onPullBody(func(ctx context.Context, ref core.PRRef, b mergeBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error { return gh.Merge(ctx, ref, b.Method, b.SHA) })
	}))
	type stateBody struct {
		ID    string `json:"id"`
		Open  *bool  `json:"open"`
		Draft *bool  `json:"draft"`
	}
	mux.HandleFunc("PUT "+pull+"/state", onPullBody(func(ctx context.Context, ref core.PRRef, b stateBody) (any, error) {
		return nil, a.Do(ctx, ref, func(ctx context.Context, gh app.GitHub) error {
			if b.Open != nil {
				return gh.SetOpen(ctx, ref, *b.Open)
			}
			if b.Draft != nil {
				return gh.SetDraft(ctx, b.ID, *b.Draft)
			}
			return app.ErrInvalid
		})
	}))
}
