package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/demo"
	"github.com/thiagoelg/signoff/internal/ghauth"
	"github.com/thiagoelg/signoff/internal/server"
	"github.com/thiagoelg/signoff/web"
)

const token = "secret"

type client struct {
	t    *testing.T
	url  string
	hub  *demo.Hub
	pull string
	app  *app.App
	// dir holds the data and the cache.
	dir string
	// opened lists what the server showed on the desktop.
	opened []string
}

func startStack(t *testing.T, readOnly bool) *client {
	t.Helper()
	hub, err := demo.Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hub.Close)
	enterprise, err := demo.StartEnterprise(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(enterprise.Close)
	hosts, _ := json.Marshal([]*ghauth.Host{hub.Host(), enterprise.Host()})
	file := t.TempDir() + "/hosts.json"
	if err := os.WriteFile(file, hosts, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(ghauth.HostsFileEnv, file)
	dir := t.TempDir()
	b, err := build(options{readOnly: readOnly}, dir+"/data", dir+"/cache")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.close)
	c := &client{t: t, dir: dir, hub: hub, pull: "/api/pulls/" + demo.HostName + "/kite/kite/1"}
	srv := httptest.NewServer(server.New(b.app, token, web.Files(), c))
	t.Cleanup(srv.Close)
	c.url, c.app = srv.URL, b.app
	return c
}

func (c *client) OpenLink(url string) error {
	c.opened = append(c.opened, url)
	return nil
}

func (c *client) OpenWindow(route string, tab bool) error {
	c.opened = append(c.opened, fmt.Sprintf("window %s %t", route, tab))
	return nil
}

func (c *client) do(method, path string, body, out any) int {
	c.t.Helper()
	payload, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.url+path, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Signoff", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, out); err != nil {
			c.t.Fatalf("%s: %v", path, err)
		}
	}
	if res.StatusCode >= 400 {
		c.t.Logf("%s %s: %d %s", method, path, res.StatusCode, data)
	}
	return res.StatusCode
}

func (c *client) must(method, path string, body, out any) {
	c.t.Helper()
	if status := c.do(method, path, body, out); status >= 300 {
		c.t.Fatalf("%s %s: status %d", method, path, status)
	}
}

func TestReviewFlow(t *testing.T) {
	c := startStack(t, false)
	var board core.Board
	c.must("GET", "/api/board/"+demo.HostName, nil, &board)
	if len(board.Columns[0].Found) != 4 || !board.Columns[0].Found[0].ChangedSinceMyReview {
		t.Fatalf("board: %+v", board.Columns[0])
	}
	if merged := board.Columns[5]; len(merged.Found) != 2 || merged.Found[0].MergedAt == nil {
		t.Errorf("only the last days must show: %+v", merged)
	}
	var diff core.Diff
	c.must("GET", c.pull+"/diff", nil, &diff)
	if len(diff.Files) != 8 {
		t.Fatalf("got %d files", len(diff.Files))
	}

	draft := core.Draft{Path: "api/backoff.go", Line: 14, StartLine: 10, Side: core.SideRight, StartSide: core.SideRight, Body: "Please test this."}
	c.must("PUT", c.pull+"/drafts", draft, &draft)
	second := core.Draft{Path: "api/client.go", Line: 13, Side: core.SideLeft, Body: "Why lower?"}
	c.must("PUT", c.pull+"/drafts", second, &second)
	whole := core.Draft{Path: "docs/usage.md", FileLevel: true, Body: "Thanks for the docs."}
	c.must("PUT", c.pull+"/drafts", whole, &whole)
	if n := len(c.hub.Calls); n != 0 {
		t.Fatalf("drafts must stay local, but GitHub got %v", c.hub.Calls)
	}

	sub := core.Submission{Event: core.ReviewEventRequestChanges, Body: "A few questions.", SHA: diff.To, Drafts: []core.Draft{draft, second, whole}}
	c.must("POST", c.pull+"/submit", sub, nil)
	if want := []string{"AddReview", "AddThread", "SubmitReview"}; !slices.Equal(c.hub.Calls, want) {
		t.Errorf("calls: %v", c.hub.Calls)
	}
	var conv core.Conversation
	c.must("GET", c.pull+"/conversation", nil, &conv)
	if len(conv.Threads) != 6 || conv.Reviews[len(conv.Reviews)-1].State != "CHANGES_REQUESTED" {
		t.Errorf("conversation: %d threads, reviews %+v", len(conv.Threads), conv.Reviews)
	}
	if got := conv.Threads[3]; got.StartLine != 10 || got.Line != 14 || got.Comments[0].Pending || got.ReviewID != conv.Reviews[len(conv.Reviews)-1].ID {
		t.Errorf("thread: %+v", got)
	}
	var left core.ReviewDraft
	c.must("GET", c.pull+"/drafts", nil, &left)
	if len(left.Drafts) != 0 {
		t.Errorf("drafts left: %+v", left)
	}
}

func TestRejectedReviewKeepsDrafts(t *testing.T) {
	c := startStack(t, false)
	bad := core.Draft{Path: "api/client.go", Line: 9999, Side: core.SideRight, Body: "x"}
	c.must("PUT", c.pull+"/drafts", bad, &bad)
	if status := c.do("POST", c.pull+"/submit", core.Submission{Event: core.ReviewEventComment, Drafts: []core.Draft{bad}}, nil); status < 400 {
		t.Fatalf("status %d", status)
	}
	var left core.ReviewDraft
	c.must("GET", c.pull+"/drafts", nil, &left)
	if len(left.Drafts) != 1 {
		t.Error("the draft was lost")
	}
	if c.do("POST", c.pull+"/submit", core.Submission{Event: core.ReviewEventApprove}, nil) >= 300 {
		t.Error("the failed review must not block the next one")
	}
}

func TestReadOnlySendsNothing(t *testing.T) {
	c := startStack(t, true)
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/submit", core.Submission{Event: core.ReviewEventApprove}},
		{"POST", "/comment-now", map[string]any{"draft": core.Draft{Path: "api/client.go", Line: 13, Side: core.SideRight, Body: "x"}}},
		{"POST", "/comments", map[string]any{"body": "x"}},
		{"POST", "/reply", map[string]any{"id": 1002, "body": "x"}},
		{"PATCH", "/comments", map[string]any{"id": 1002, "onCode": true, "body": "x"}},
		{"DELETE", "/comments", map[string]any{"id": 1002, "onCode": true}},
		{"PUT", "/resolve", map[string]any{"id": "T_1", "resolved": true}},
		{"POST", "/merge", map[string]any{"method": "squash"}},
		{"PUT", "/state", map[string]any{"open": false}},
		{"PUT", "/state", map[string]any{"id": "PR_1", "draft": true}},
	} {
		if status := c.do(call.method, c.pull+call.path, call.body, nil); status != http.StatusForbidden {
			t.Errorf("%s %s: status %d", call.method, call.path, status)
		}
	}
	c.must("PUT", c.pull+"/viewed", map[string]any{"id": "PR_1", "path": "docs/usage.md", "viewed": true}, nil)
	if len(c.hub.Calls) != 0 {
		t.Errorf("GitHub received %v", c.hub.Calls)
	}
}

func TestCodeNavigation(t *testing.T) {
	c := startStack(t, false)
	c.must("GET", c.pull+"/diff", nil, nil)
	c.must("POST", c.pull+"/prepare", nil, nil)
	var def core.CodeAnswer
	c.must("GET", c.pull+"/definition?path=api/client.go&line=70&column=13&word=backoff", nil, &def)
	if len(def.Locations) != 1 || def.Locations[0].Path != "api/backoff.go" {
		t.Errorf("definition: %+v", def)
	}
	var refs core.CodeAnswer
	c.must("GET", c.pull+"/references?path=api/client.go&line=70&column=13&word=isTemporary", nil, &refs)
	if len(refs.Locations) != 2 {
		t.Errorf("references: %+v", refs)
	}
	var tokens core.DiffTokens
	var diff core.Diff
	c.must("GET", c.pull+"/diff", nil, &diff)
	c.must("GET", c.pull+"/tokens?path=api/client.go&diff="+diff.ID, nil, &tokens)
	if !tokens.Exact || len(tokens.New[70]) == 0 {
		t.Errorf("tokens: exact %t, %d lines", tokens.Exact, len(tokens.New))
	}
	var since core.Diff
	c.must("GET", fmt.Sprintf("%s/range?from=%s", c.pull, lastReviewed(c)), nil, &since)
	for _, f := range since.Files {
		if strings.HasPrefix(f.Path, "api/") {
			t.Errorf("%s did not change since the last review", f.Path)
		}
	}
}

func lastReviewed(c *client) string {
	var pr core.PullRequest
	c.must("GET", c.pull, nil, &pr)
	return pr.LastReviewedSHA
}

func TestGuard(t *testing.T) {
	c := startStack(t, false)
	for name, tc := range map[string]struct {
		prepare func(*http.Request)
		want    int
	}{
		"no token":            {func(r *http.Request) { r.Header.Del("Authorization") }, 403},
		"wrong token":         {func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, 403},
		"foreign host":        {func(r *http.Request) { r.Host = "evil.example" }, 403},
		"write from any site": {func(r *http.Request) { r.Method = "POST" }, 403},
		"valid":               {func(*http.Request) {}, 200},
	} {
		req, _ := http.NewRequest("GET", c.url+"/api/boot", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		tc.prepare(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.want {
			t.Errorf("%s: status %d", name, res.StatusCode)
		}
	}
}

func TestBoard(t *testing.T) {
	c := startStack(t, false)
	var boot core.Boot
	c.must("GET", "/api/boot", nil, &boot)
	ref := func(repo string, number int) core.PRRef {
		return core.PRRef{RepoRef: core.RepoRef{Host: demo.HostName, Owner: "kite", Repo: repo}, Number: number}
	}
	settings := boot.Settings
	settings.FollowedRepos = []string{ref("website", 0).RepoRef.Key(), ref("missing", 0).RepoRef.Key()}
	settings.Columns = []core.Column{
		{ID: "a", Title: "To review", Query: "is:open review-requested:@me"},
		{ID: "b", Title: "Tracked", Cards: []core.Card{{PRRef: ref("Website", 42)}, {PRRef: ref("kite", 1)}, {PRRef: ref("kite", 999)}}},
	}
	settings.BoardFilter, settings.BoardScope = "docs", "github.com/kite"
	c.must("PUT", "/api/settings", settings, nil)
	c.must("GET", "/api/boot", nil, &boot)
	if boot.Settings.BoardFilter != "docs" || boot.Settings.BoardScope != "github.com/kite" {
		t.Errorf("the filters were not kept: %+v", boot.Settings)
	}

	var board core.Board
	c.must("GET", "/api/board/"+demo.HostName, nil, &board)
	shown := board.Shown()
	if len(shown[0]) != 3 || slices.ContainsFunc(shown[0], func(pr core.PRSummary) bool { return pr.Repo == "kite" && pr.Number == 1 }) {
		t.Errorf("a placed pull request must leave the search column: %+v", shown[0])
	}
	if len(shown[1]) != 2 || shown[1][0].Title != "Translate the install guide to Portuguese" {
		t.Errorf("placed: %+v", shown[1])
	}

	var repos []core.FollowedRepo
	c.must("GET", "/api/repos/"+demo.HostName, nil, &repos)
	if len(repos) != 5 || repos[0].Repo != "website" || !repos[0].Added || repos[0].OpenPulls != 2 {
		t.Errorf("followed repositories: %+v", repos)
	}
}

func TestOpenLink(t *testing.T) {
	c := startStack(t, false)
	page := "https://github.com/kite/kite/pull/1"
	c.must("POST", "/api/open", map[string]string{"url": page}, nil)
	for _, bad := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "/usr/bin/true", "--help"} {
		if status := c.do("POST", "/api/open", map[string]string{"url": bad}, nil); status != http.StatusBadRequest {
			t.Errorf("%q: status %d", bad, status)
		}
	}
	if !slices.Equal(c.opened, []string{page}) {
		t.Errorf("opened %q", c.opened)
	}
}

func TestSignIn(t *testing.T) {
	c := startStack(t, false)
	var signIn, second core.SignIn
	c.must("POST", "/api/code", nil, &signIn)
	c.must("POST", "/api/code", nil, &second)
	jar, _ := cookiejar.New(nil)
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	browser, other := &http.Client{Jar: jar, CheckRedirect: stay}, &http.Client{CheckRedirect: stay}
	for _, tc := range []struct {
		name   string
		client *http.Client
		query  string
		want   int
	}{
		{"first use of the code", browser, "?code=" + signIn.Code, 303},
		{"the page after signing in", browser, "", 200},
		{"the same browser opens the link again", browser, "?code=" + signIn.Code, 303},
		{"another browser uses the same code", other, "?code=" + signIn.Code, 403},
		{"a signed-in browser uses a new code", browser, "?code=" + second.Code, 303},
		{"another browser uses that code", other, "?code=" + second.Code, 403},
		{"the token is no code", other, "?code=" + token, 403},
		{"the token in the address", other, "?token=" + token, 403},
	} {
		res, err := tc.client.Get(c.url + "/" + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, res.StatusCode, tc.want)
		}
	}
}

func TestOpenWindow(t *testing.T) {
	c := startStack(t, false)
	ask := core.WindowRequest{Route: "pr/github.com/kite/kite/1"}
	c.must("POST", "/api/window", ask, nil)
	if !slices.Equal(c.opened, []string{"window pr/github.com/kite/kite/1 false"}) {
		t.Errorf("opened %q", c.opened)
	}
}

// fakeGH puts a program called gh in the PATH, which logs in once the file "confirm" exists.
func fakeGH(t *testing.T) (config string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake gh is a shell script")
	}
	config = t.TempDir()
	t.Setenv("GH_CONFIG_DIR", config)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv(ghauth.HostsFileEnv, "")
	script := `#!/bin/sh
[ "$1 $2" = "auth login" ] || exit 1
echo "! First copy your one-time code: AB12-CD34" >&2
echo "Open this URL to continue in your web browser: https://$4/login/device" >&2
while [ ! -e "$GH_CONFIG_DIR/confirm" ]; do sleep 0.02; done
printf '%s:\n    user: mona\n' "$4" > "$GH_CONFIG_DIR/hosts.yml"
`
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/gh", []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return config
}

func TestFirstStart(t *testing.T) {
	config := fakeGH(t)
	dir := t.TempDir()
	b, err := build(options{}, dir+"/data", dir+"/cache")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.close)
	c := &client{t: t, app: b.app}
	srv := httptest.NewServer(server.New(b.app, token, web.Files(), c))
	t.Cleanup(srv.Close)
	c.url = srv.URL
	boot := func() (out core.Boot) {
		c.must("GET", "/api/boot", nil, &out)
		return out
	}
	until := func(what string, reached func(core.Setup) bool) core.Setup {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			var now core.Setup
			c.must("GET", "/api/setup", nil, &now)
			if reached(now) {
				return now
			}
			if time.Now().After(end) {
				t.Fatalf("%s: %+v", what, now)
			}
		}
	}
	if b := boot(); !b.NeedsSetup || len(b.Hosts) != 0 {
		t.Fatalf("a start without a login: %+v", b)
	}
	for _, bad := range []string{"", "github", "--help", "a b.com", "-x.com"} {
		if status := c.do("POST", "/api/setup/login", core.LoginRequest{Host: bad}, nil); status != http.StatusBadRequest {
			t.Errorf("%q: status %d", bad, status)
		}
	}
	hasCode := func(s core.Setup) bool { return s.Login != nil && s.Login.Code != "" }
	c.must("POST", "/api/setup/login", core.LoginRequest{Host: "github.com"}, nil)
	until("a code", hasCode)
	c.must("DELETE", "/api/setup/login", nil, nil)
	until("a cancelled login", func(s core.Setup) bool { return s.Login == nil && len(s.Accounts) == 0 })

	c.must("POST", "/api/setup/login", core.LoginRequest{Host: " https://GitHub.Example.com/login "}, nil)
	login := until("a code", hasCode).Login
	if login.Host != "github.example.com" || login.Code != "AB12-CD34" || login.Page != "https://github.example.com/login/device" {
		t.Errorf("login: %+v", login)
	}
	if err := os.WriteFile(config+"/confirm", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	until("an account", func(s core.Setup) bool { return s.Login == nil && len(s.Accounts) == 1 })
	c.must("POST", "/api/setup/finish", nil, nil)
	if b := boot(); b.NeedsSetup || len(b.Hosts) != 1 || b.Hosts[0] != (core.HostInfo{Name: "github.example.com", User: "mona"}) {
		t.Errorf("after the setup: %+v", b)
	}
}

func TestSetupIsSkipped(t *testing.T) {
	c := startStack(t, false)
	var boot core.Boot
	c.must("GET", "/api/boot", nil, &boot)
	if boot.NeedsSetup {
		t.Error("the setup shows up although there are logins")
	}
}

func TestNews(t *testing.T) {
	c := startStack(t, false)
	heard := make(chan core.News, 1)
	c.app.OnNews = func(n core.News) { heard <- n }
	load := func() *core.Board {
		var board core.Board
		c.must("GET", "/api/board/"+demo.HostName, nil, &board)
		return &board
	}
	forget := func() core.PRSummary {
		board := load()
		first := board.Columns[0].Found[0]
		board.Columns[0].Found = board.Columns[0].Found[1:]
		c.app.Store.CachePut("board/"+demo.HostName, board)
		return first
	}
	want := forget()
	load()
	select {
	case news := <-heard:
		if len(news.Asked) != 1 || news.Asked[0].Key() != want.Key() || len(news.Pushed) != 0 {
			t.Errorf("news: %+v", news)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody heard about the new pull request")
	}
	settings := c.app.Store.Settings()
	settings.Notifications = false
	if err := c.app.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	forget()
	load()
	select {
	case news := <-heard:
		t.Errorf("notifications are off: %+v", news)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestNotes(t *testing.T) {
	pull := func(number int, review string) core.PRSummary {
		ref := core.PRRef{RepoRef: core.RepoRef{Host: "github.com", Owner: "kite", Repo: "kite"}, Number: number}
		return core.PRSummary{PRRef: ref, Title: "Title", URL: fmt.Sprintf("https://github.com/kite/kite/pull/%d", number), Author: core.Actor{Login: "ana"}, MyReview: review}
	}
	var opened []string
	news := core.News{
		Asked:  []core.PRSummary{pull(1, ""), pull(2, "APPROVED")},
		Pushed: []core.PRSummary{pull(3, "APPROVED"), pull(4, "APPROVED"), pull(5, "APPROVED"), pull(6, "APPROVED")},
	}
	var titles []string
	for _, note := range notesOf(news, func(route string) { opened = append(opened, route) }) {
		titles = append(titles, note.Title)
		note.Open()
	}
	if want := []string{"Review requested", "Review requested again", "4 pull requests have new commits since your review"}; !slices.Equal(titles, want) {
		t.Errorf("titles: %q", titles)
	}
	if want := []string{"pr/github.com/kite/kite/1", "pr/github.com/kite/kite/2", ""}; !slices.Equal(opened, want) {
		t.Errorf("opened: %q", opened)
	}
}

func TestToReview(t *testing.T) {
	c := startStack(t, false)
	if _, known := c.app.ToReview(); known {
		t.Error("nothing has loaded yet")
	}
	var board core.Board
	c.must("GET", "/api/board/"+demo.HostName, nil, &board)
	if count, known := c.app.ToReview(); !known || count != len(board.Shown()[0]) || count == 0 {
		t.Errorf("to review: %d %v", count, known)
	}
}

func TestAvatarsOfEnterprise(t *testing.T) {
	c := startStack(t, true)
	var board core.Board
	c.must("GET", "/api/board/"+demo.EnterpriseHostName, nil, &board)
	author := board.Columns[0].Found[0].Author
	req, _ := http.NewRequest("GET", c.url+"/api/avatar/"+demo.EnterpriseHostName+"?url="+url.QueryEscape(author.Avatar), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("avatar %s: %s %s", author.Avatar, res.Status, res.Header.Get("Content-Type"))
	}
}

func TestUnusedMirrorsExpire(t *testing.T) {
	c := startStack(t, false)
	draft := core.Draft{Path: "api/client.go", Line: 13, Side: core.SideRight, Body: "Keep me."}
	c.must("PUT", c.pull+"/drafts", draft, &draft)
	search := func() {
		t.Helper()
		var found core.CodeAnswer
		c.must("GET", c.pull+"/search?q=isTemporary", nil, &found)
		if len(found.Locations) == 0 {
			t.Error("the search found nothing")
		}
	}
	search()
	mirror := filepath.Join(c.dir, "cache", "mirrors", demo.HostName, "kite", "kite")
	c.app.ExpireRepos(t.Context())
	if _, err := os.Stat(mirror); err != nil {
		t.Fatalf("the mirror in use: %v", err)
	}
	old := time.Now().Add(-mirrorMaxAge - time.Hour)
	if err := os.Chtimes(filepath.Join(mirror, "signoff-used"), old, old); err != nil {
		t.Fatal(err)
	}
	c.app.ExpireRepos(t.Context())
	if _, err := os.Stat(mirror); !os.IsNotExist(err) {
		t.Fatalf("the unused mirror is still there: %v", err)
	}
	var left core.ReviewDraft
	c.must("GET", c.pull+"/drafts", nil, &left)
	if len(left.Drafts) != 1 || left.Drafts[0].Body != draft.Body {
		t.Errorf("drafts: %+v", left)
	}
	search()
}
