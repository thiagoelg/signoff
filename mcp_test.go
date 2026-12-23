package main

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/launch"
	"github.com/thiagoelg/signoff/internal/mcp"
)

const demoPull = "demo.local/kite/kite#1"

type agent struct {
	t       *testing.T
	session *sdk.ClientSession
}

func startAgent(t *testing.T, c *client) agent {
	t.Helper()
	connect := func(context.Context) (*launch.Instance, error) {
		return &launch.Instance{URL: c.url, Token: token}, nil
	}
	serverSide, clientSide := sdk.NewInMemoryTransports()
	server := mcp.New("test", connect, func(string) error { return nil })
	if _, err := server.Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "reviewbot"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return agent{t, session}
}

func (a agent) call(tool string, args map[string]any) (text string, failed bool) {
	a.t.Helper()
	args["pull_request"] = demoPull
	res, err := a.session.CallTool(a.t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		a.t.Fatalf("%s: %v", tool, err)
	}
	return res.Content[0].(*sdk.TextContent).Text, res.IsError
}

func (a agent) expect(tool string, args map[string]any, want ...string) string {
	a.t.Helper()
	text, failed := a.call(tool, args)
	if failed {
		a.t.Fatalf("%s failed: %s", tool, text)
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			a.t.Errorf("%s: no %q in:\n%.1500s", tool, w, text)
		}
	}
	return text
}

func TestAgentReadsPullRequest(t *testing.T) {
	a := startAgent(t, startStack(t, false))
	a.expect("get_pull_request", map[string]any{}, "Retry requests when the service is overloaded", "api/client.go (modified, +27", "web/package-lock.json (modified, generated", "lint: failure", "api/client.go:70 (open)")
	diff := a.expect("get_diff", map[string]any{}, "         70 +\t\ttime.Sleep(backoff(attempt))", "Generated files left out: web/package-lock.json")
	if strings.Contains(diff, "=== web/package-lock.json") {
		t.Error("the lock file should be left out")
	}
	since := a.expect("get_diff", map[string]any{"since_last_review": true}, "=== web/src/format.ts")
	if strings.Contains(since, "=== api/client.go") {
		t.Error("api/client.go did not change since the last review")
	}
	a.expect("read_file", map[string]any{"path": "api/client.go", "start_line": 70, "end_line": 70}, "   70 \t\ttime.Sleep(backoff(attempt))")
	a.expect("search_code", map[string]any{"query": "isTemporary", "kind": "definition", "path": "api/client.go", "line": 81}, "api/backoff.go:17:")
	a.expect("search_code", map[string]any{"query": "MaxAttempts"}, "api/client.go:16:")
}

func TestAgentDraftsAndUserKeepsControl(t *testing.T) {
	c := startStack(t, false)
	a := startAgent(t, c)
	before := len(c.hub.Calls)
	text := a.expect("draft_comments", map[string]any{"comments": []map[string]any{
		{"path": "api/client.go", "line": 70, "start_line": 69, "body": "Stop when the caller gives up."},
		{"path": "api/client.go", "line": 30, "body": "Outside of the diff."},
	}}, "Saved 1 of 2 comments", "line 30 of api/client.go is not in the diff")
	id := regexp.MustCompile(`has id (\S+)`).FindStringSubmatch(text)[1]
	a.expect("set_review_summary", map[string]any{"body": "Solid work."})

	var review core.ReviewDraft
	c.must("GET", c.pull+"/drafts", nil, &review)
	if len(review.Drafts) != 1 || review.Drafts[0].Agent != "reviewbot" || review.Drafts[0].StartLine != 69 || review.Drafts[0].Anchor != "\t\ttime.Sleep(backoff(attempt))" || review.BodyAgent != "reviewbot" {
		t.Fatalf("review: %+v", review)
	}
	a.expect("edit_draft_comment", map[string]any{"id": id, "body": "Pass a context."})

	mine := review.Drafts[0]
	mine.Body = "My own words."
	c.must("PUT", c.pull+"/drafts", mine, nil)
	c.must("PUT", c.pull+"/draft-body", map[string]string{"body": "My summary."}, nil)
	for tool, args := range map[string]map[string]any{
		"edit_draft_comment": {"id": id, "body": "Overwritten."},
		"set_review_summary": {"body": "Overwritten."},
	} {
		if text, failed := a.call(tool, args); !failed {
			t.Errorf("%s changed what the user wrote: %s", tool, text)
		}
	}
	a.expect("get_review_draft", map[string]any{}, "by the user", "My own words.", "My summary.")
	if calls := c.hub.Calls; len(calls) != before {
		t.Errorf("an agent reached GitHub: %v", calls[before:])
	}
}

func TestAgentCannotPublish(t *testing.T) {
	c := startStack(t, false)
	for _, r := range [][2]string{
		{"POST", "/submit"}, {"POST", "/comment-now"}, {"POST", "/comments"}, {"PATCH", "/comments"}, {"DELETE", "/comments"},
		{"POST", "/reply"}, {"PUT", "/resolve"}, {"PUT", "/viewed"}, {"POST", "/merge"}, {"PUT", "/state"},
	} {
		req, _ := http.NewRequest(r[0], c.url+c.pull+r[1], strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(core.ClientHeader, "1")
		req.Header.Set(core.AgentHeader, "reviewbot")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s: status %d", r[0], r[1], res.StatusCode)
		}
	}
	if calls := c.hub.Calls; len(calls) > 0 {
		t.Errorf("an agent reached GitHub: %v", calls)
	}
}
