// Package demo is a small GitHub that runs on this machine. It implements the
// parts of the REST and GraphQL APIs that Signoff uses and follows GitHub's
// rules, so reviews can be tried and tested without touching a real pull request.
package demo

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/ghauth"
)

const (
	HostName = "demo.local"
	// EnterpriseHostName is a second host, like a GitHub Enterprise Server of a company.
	EnterpriseHostName = "github.acme.example"
	Viewer             = "you"
	Token              = "demo"
	mainRepo           = "kite"
)

type object = map[string]any

type file struct {
	path, oldPath, status, sha, patch string
	additions, deletions              int
}

type comment struct {
	id      int64
	author  string
	body    string
	created time.Time
	pending bool
}

type thread struct {
	id       string
	draft    core.Draft
	resolved bool
	outdated bool
	reviewID string
	comments []*comment
	hunk     string
}

type review struct {
	id, state, author, body, sha string
	created                      time.Time
}

type repository struct {
	owner string
	name  string
	git   gitDir
	base  string
	rules rules
}

// rules is what the main branch of a repository requires before a merge.
type rules struct {
	approvals     int
	checks        []string
	conversations bool
	canBypass     bool
}

type pull struct {
	repo        *repository
	number      int
	title, body string
	author      string
	branch      string
	state       string
	draft       bool
	commits     []commit
	files       []file
	threads     []*thread
	comments    []*comment
	reviews     []*review
	viewed      map[string]bool
	requested   []string
	updated     time.Time
	merged      time.Time
	checks      []object
	labels      []object
}

func (p *pull) head() string { return p.commits[len(p.commits)-1].sha }

type Hub struct {
	name   string
	owner  string
	mu     sync.Mutex
	server *httptest.Server
	dir    string
	repos  []*repository
	pulls  []*pull
	nextID int64
	// Calls lists the write operations received, for tests.
	Calls []string
}

// Start creates the demo repositories in dir and serves them on a free local port.
func Start(dir string) (*Hub, error) {
	h := &Hub{name: HostName, owner: "kite", dir: dir, nextID: 1000}
	now := time.Now().UTC().Truncate(time.Second)
	builders := []builder{h.buildMain}
	for _, s := range samples {
		builders = append(builders, h.sampleBuilder(s))
	}
	if err := h.build(now, builders); err != nil {
		return nil, err
	}
	h.seedConversation(now)
	h.serve()
	return h, nil
}

// StartEnterprise does the same for the second host.
func StartEnterprise(dir string) (*Hub, error) {
	h := &Hub{name: EnterpriseHostName, owner: "acme", dir: dir, nextID: 1000}
	builders := []builder{}
	for _, s := range enterpriseSamples {
		builders = append(builders, h.sampleBuilder(s))
	}
	if err := h.build(time.Now().UTC().Truncate(time.Second), builders); err != nil {
		return nil, err
	}
	h.serve()
	return h, nil
}

type builder func(now time.Time) (*repository, []*pull, error)

func (h *Hub) build(now time.Time, builders []builder) error {
	repos := make([]*repository, len(builders))
	pulls := make([][]*pull, len(builders))
	errs := make([]error, len(builders))
	var wg sync.WaitGroup
	for i, build := range builders {
		wg.Go(func() { repos[i], pulls[i], errs[i] = build(now) })
	}
	wg.Wait()
	h.repos, h.pulls = repos, slices.Concat(pulls...)
	return errors.Join(errs...)
}

func (h *Hub) serve() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /graphql", h.graphql)
	h.rest(mux)
	h.server = httptest.NewServer(requireToken(mux))
}

func (h *Hub) newRepo(name string) *repository {
	return &repository{owner: h.owner, name: name, git: gitDir(filepath.Join(h.dir, h.owner, name))}
}

func (h *Hub) buildMain(now time.Time) (*repository, []*pull, error) {
	r := h.newRepo(mainRepo)
	base, retry, large, docs, err := r.git.build(now)
	if err != nil {
		return nil, nil, err
	}
	r.base = base.sha
	r.rules = rules{approvals: 1, checks: []string{"build", "test", "lint"}, conversations: true}
	pulls := []*pull{
		{number: 1, title: "Retry requests when the service is overloaded", author: "hubot", branch: "retry", commits: retry, requested: []string{Viewer}, updated: now.Add(-40 * time.Minute), labels: labels("enhancement", "area: client", "needs docs", "v2.4"),
			body:   "The weather service answers **503** for a few seconds after every deploy, and the CLI gave up at once.\n\n- Retries up to four times, with exponential backoff and jitter\n- Shows Beaufort in the web UI and warns about dangerous gusts\n\nCloses #42.",
			checks: []object{check("build", "SUCCESS", "Built in 41s"), check("test", "SUCCESS", "128 tests passed"), check("lint", "FAILURE", "1 problem"), check("deploy preview", "", "")}},
		{number: 2, title: "Rename the handlers everywhere", author: "mona", branch: "large", commits: large, requested: []string{Viewer}, updated: now.Add(-26 * time.Hour), labels: labels("refactoring"), body: "A mechanical rename across 300 files.", checks: []object{check("build", "SUCCESS", "")}},
		{number: 3, title: "Explain how to install Kite", author: Viewer, branch: "docs", commits: docs, updated: now.Add(-3 * 24 * time.Hour), labels: labels("documentation"), body: "Adds the missing install page."},
	}
	return r, pulls, r.finish(pulls)
}

// finish fills in what the pull requests of a repository have in common.
func (r *repository) finish(pulls []*pull) error {
	for _, p := range pulls {
		p.repo, p.state, p.viewed = r, cmp.Or(p.state, "OPEN"), map[string]bool{}
		if p.state == "MERGED" {
			p.merged = p.updated
		}
		var err error
		if p.files, err = r.git.files(r.base, p.head()); err != nil {
			return err
		}
	}
	return nil
}

func check(name, conclusion, title string) object {
	status := "COMPLETED"
	if conclusion == "" {
		status = "IN_PROGRESS"
	}
	return object{"__typename": "CheckRun", "name": name, "status": status, "conclusion": conclusion, "title": title, "detailsUrl": "https://example.com/checks/" + strings.ReplaceAll(name, " ", "-")}
}

func (h *Hub) seedConversation(now time.Time) {
	p := h.pulls[0]
	say := func(author, body string, ago time.Duration) *comment {
		h.nextID++
		return &comment{id: h.nextID, author: author, body: body, created: now.Add(-ago)}
	}
	add := func(review string, d core.Draft, resolved, outdated bool, comments ...*comment) {
		h.nextID++
		p.threads = append(p.threads, &thread{id: fmt.Sprintf("T_%d", h.nextID), reviewID: review, draft: d, resolved: resolved, outdated: outdated, comments: comments, hunk: "@@ -1,2 +1,2 @@\n-	time.Sleep(time.Second)\n+	time.Sleep(backoff(attempt))"})
	}
	add("R_1", core.Draft{Path: "api/client.go", Line: 70, Side: core.SideRight}, false, false,
		say("mona", "This sleeps even when the caller already gave up. Could `Station` take a `context.Context`?", 5*time.Hour),
		say("hubot", "Good point. I would rather do that in a follow-up, because it changes every caller.", 4*time.Hour))
	add("R_1", core.Draft{Path: "web/src/format.ts", Line: 8, StartLine: 6, Side: core.SideRight, StartSide: core.SideRight}, true, false,
		say("mona", "Nice, this is much easier to read than the lookup table.", 6*time.Hour))
	add("R_0", core.Draft{Path: "api/client.go", Line: 0, Side: core.SideRight}, false, true,
		say("mona", "One second is too long for the first retry.", 40*time.Hour))
	p.comments = []*comment{say("mona", "Could you add a line about this to the docs?", 30*time.Hour), say("hubot", "Done, see `docs/usage.md`.", 20*time.Hour)}
	p.reviews = []*review{
		{id: "R_0", state: "COMMENTED", author: "mona", body: "Thanks for picking this up! One thing before I read the rest.", sha: p.commits[0].sha, created: now.Add(-40 * time.Hour)},
		{id: "R_1", state: "CHANGES_REQUESTED", author: "mona", body: "Looks good overall. Two questions inline.", sha: p.commits[1].sha, created: now.Add(-5 * time.Hour)},
		{id: "R_2", state: "COMMENTED", author: Viewer, body: "First pass done.", sha: p.commits[1].sha, created: now.Add(-3 * time.Hour)},
	}
}

func (d gitDir) files(from, to string) ([]file, error) {
	out, err := d.run(nil, "-c", "core.quotePath=false", "diff", "-M", "--full-index", from, to)
	if err != nil {
		return nil, err
	}
	var files []file
	for _, chunk := range strings.Split("\n"+out, "\ndiff --git ")[1:] {
		header, patch, _ := strings.Cut(chunk, "\n@@ ")
		f := file{status: "modified"}
		if patch != "" {
			f.patch = "@@ " + patch
		}
		_, f.path, _ = strings.Cut(strings.SplitN(header, "\n", 2)[0], " b/")
		for _, l := range strings.Split(header, "\n") {
			switch {
			case strings.HasPrefix(l, "new file"):
				f.status = "added"
			case strings.HasPrefix(l, "deleted file"):
				f.status = "removed"
			case strings.HasPrefix(l, "rename from "):
				f.status, f.oldPath = "renamed", strings.TrimPrefix(l, "rename from ")
			case strings.HasPrefix(l, "index "):
				_, f.sha, _ = strings.Cut(strings.Fields(l)[1], "..")
			}
		}
		for _, l := range strings.Split(f.patch, "\n") {
			switch {
			case strings.HasPrefix(l, "+"):
				f.additions++
			case strings.HasPrefix(l, "-"):
				f.deletions++
			}
		}
		files = append(files, f)
	}
	return files, nil
}

func (h *Hub) Host() *ghauth.Host {
	return &ghauth.Host{Name: h.name, User: Viewer, API: h.server.URL, GraphQL: h.server.URL + "/graphql", Git: "file://" + filepath.ToSlash(h.dir), Static: Token}
}

func (h *Hub) Close() { h.server.Close() }

func requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+Token {
			reply(w, http.StatusUnauthorized, object{"message": "Bad credentials"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Hub) find(repo string, number int) *pull {
	i := slices.IndexFunc(h.pulls, func(p *pull) bool { return strings.EqualFold(p.repo.name, repo) && p.number == number })
	if i < 0 {
		return nil
	}
	return h.pulls[i]
}

func (h *Hub) rest(mux *http.ServeMux) {
	mux.HandleFunc("GET /enterprise/avatars/u/{login}", avatar)
	const root = "/repos/{owner}/{repo}"
	on := func(pattern string, write bool, fn func(p *pull, r *http.Request, body object) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			h.mu.Lock()
			defer h.mu.Unlock()
			number, _ := strconv.Atoi(r.PathValue("number"))
			p := h.find(r.PathValue("repo"), number)
			if p == nil && r.PathValue("number") != "" {
				reply(w, http.StatusNotFound, object{"message": "Not Found"})
				return
			}
			var body object
			_ = json.NewDecoder(r.Body).Decode(&body)
			if write {
				h.Calls = append(h.Calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/repos/kite/kite"))
			}
			v, err := fn(p, r, body)
			if err != nil {
				reply(w, http.StatusUnprocessableEntity, object{"message": "Validation Failed", "errors": []string{err.Error()}})
				return
			}
			if p != nil && write {
				p.updated = time.Now().UTC()
			}
			reply(w, http.StatusOK, v)
		})
	}
	on("GET "+root+"/pulls/{number}/files", false, func(p *pull, r *http.Request, _ object) (any, error) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		start := min((page-1)*size, len(p.files))
		out := []object{}
		for _, f := range p.files[start:min(start+size, len(p.files))] {
			o := object{"filename": f.path, "status": f.status, "sha": f.sha, "additions": f.additions, "deletions": f.deletions}
			if f.patch != "" {
				o["patch"] = f.patch
			}
			if f.oldPath != "" {
				o["previous_filename"] = f.oldPath
			}
			out = append(out, o)
		}
		return out, nil
	})
	mux.HandleFunc("GET "+root+"/compare/{range}", func(w http.ResponseWriter, r *http.Request) {
		i := slices.IndexFunc(h.repos, func(repo *repository) bool { return repo.name == r.PathValue("repo") })
		if i < 0 {
			reply(w, http.StatusNotFound, object{"message": "Not Found"})
			return
		}
		reply(w, http.StatusOK, object{"merge_base_commit": object{"sha": h.repos[i].base}})
	})
	mux.HandleFunc("POST /markdown", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(renderMarkdown(body.Text)))
	})
	on("POST "+root+"/pulls/{number}/comments", true, func(p *pull, _ *http.Request, b object) (any, error) {
		d := core.Draft{Path: text(b, "path"), Body: text(b, "body"), Line: number(b, "line"), StartLine: number(b, "start_line"), Side: core.Side(text(b, "side")), StartSide: core.Side(text(b, "start_side")), FileLevel: text(b, "subject_type") == "file"}
		return object{}, h.addThread(p, d, "")
	})
	on("POST "+root+"/pulls/{number}/comments/{id}/replies", true, func(p *pull, r *http.Request, b object) (any, error) {
		t, _ := p.comment(r.PathValue("id"))
		if t == nil {
			return nil, fmt.Errorf("the comment does not exist")
		}
		t.comments = append(t.comments, h.newComment(text(b, "body"), false))
		return object{}, nil
	})
	on("POST "+root+"/issues/{number}/comments", true, func(p *pull, _ *http.Request, b object) (any, error) {
		p.comments = append(p.comments, h.newComment(text(b, "body"), false))
		return object{}, nil
	})
	change := func(_ *pull, r *http.Request, b object) (any, error) {
		for _, p := range h.pulls {
			t, c := p.comment(r.PathValue("id"))
			if c == nil {
				continue
			}
			if r.Method == http.MethodPatch {
				c.body = text(b, "body")
				return object{}, nil
			}
			same := func(o *comment) bool { return o == c }
			p.comments = slices.DeleteFunc(p.comments, same)
			if t != nil {
				t.comments = slices.DeleteFunc(t.comments, same)
				p.threads = slices.DeleteFunc(p.threads, func(t *thread) bool { return len(t.comments) == 0 })
			}
			return object{}, nil
		}
		return nil, fmt.Errorf("the comment does not exist")
	}
	for _, kind := range []string{"pulls", "issues"} {
		on("PATCH "+root+"/"+kind+"/comments/{id}", true, change)
		on("DELETE "+root+"/"+kind+"/comments/{id}", true, change)
	}
	on("PUT "+root+"/pulls/{number}/merge", true, func(p *pull, _ *http.Request, b object) (any, error) {
		if text(b, "sha") != p.head() {
			return nil, fmt.Errorf("Head branch was modified. Review and try the merge again.")
		}
		p.state, p.merged = "MERGED", time.Now().UTC()
		return object{"merged": true}, nil
	})
	on("PATCH "+root+"/pulls/{number}", true, func(p *pull, _ *http.Request, b object) (any, error) {
		p.state = strings.ToUpper(text(b, "state"))
		return object{}, nil
	})
}

func text(b object, key string) string {
	s, _ := b[key].(string)
	return s
}

func number(b object, key string) int {
	n, _ := b[key].(float64)
	return int(n)
}

func (p *pull) comment(id string) (*thread, *comment) {
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, c := range p.comments {
		if c.id == n {
			return nil, c
		}
	}
	for _, t := range p.threads {
		for _, c := range t.comments {
			if c.id == n {
				return t, c
			}
		}
	}
	return nil, nil
}

func (h *Hub) newComment(body string, pending bool) *comment {
	h.nextID++
	return &comment{id: h.nextID, author: Viewer, body: body, created: time.Now().UTC(), pending: pending}
}

var hunkHeader = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// addThread refuses lines outside the diff, as GitHub does.
func (h *Hub) addThread(p *pull, d core.Draft, reviewID string) error {
	i := slices.IndexFunc(p.files, func(f file) bool { return f.path == d.Path })
	if i < 0 {
		return fmt.Errorf("path could not be resolved")
	}
	if strings.TrimSpace(d.Body) == "" {
		return fmt.Errorf("body cannot be blank")
	}
	if !d.FileLevel {
		if !p.files[i].contains(d.Line, d.Side) {
			return fmt.Errorf("line must be part of the diff")
		}
		if d.StartLine > 0 && !p.files[i].contains(d.StartLine, d.StartSide) {
			return fmt.Errorf("start_line must be part of the same hunk as the line")
		}
	}
	h.nextID++
	p.threads = append(p.threads, &thread{id: fmt.Sprintf("T_%d", h.nextID), draft: d, reviewID: reviewID, comments: []*comment{h.newComment(d.Body, reviewID != "")}})
	return nil
}

func (f file) contains(line int, side core.Side) bool {
	for _, m := range hunkHeader.FindAllStringSubmatch(f.patch, -1) {
		start, count := m[3], m[4]
		if side == core.SideLeft {
			start, count = m[1], m[2]
		}
		first, _ := strconv.Atoi(start)
		n := 1
		if count != "" {
			n, _ = strconv.Atoi(count)
		}
		if line >= first && line < first+n {
			return true
		}
	}
	return false
}
