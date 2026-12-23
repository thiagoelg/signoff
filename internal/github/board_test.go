package github

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/ghauth"
)

func boardClient(t *testing.T, answer func(query string) (status int, body string)) *Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		status, body := answer(string(data))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return NewClient(&ghauth.Host{Name: "github.com", GraphQL: server.URL, Static: "token"}, true)
}

func TestBoardKeepsTheColumnsThatLoad(t *testing.T) {
	c := boardClient(t, func(query string) (int, string) {
		if strings.Contains(query, "is:merged") {
			if strings.Contains(query, "statusCheckRollup") {
				t.Error("the search for merged pull requests asks for slow fields")
			}
			return http.StatusBadGateway, `{"message": "too slow"}`
		}
		return http.StatusOK, `{"data": {"found": {"issueCount": 7, "nodes": [{"number": 1}, {}]}}}`
	})
	board, err := c.Board(t.Context(), []core.Column{{ID: "a", Query: "is:open"}, {ID: "b", Query: "is:merged"}, {ID: "c"}})
	if err != nil {
		t.Fatal(err)
	}
	if a := board.Columns[0]; a.FoundTotal != 7 || len(a.Found) != 1 || a.Found[0].Partial || a.Problem != "" {
		t.Errorf("open: %+v", a)
	}
	if b := board.Columns[1]; !strings.Contains(b.Problem, "too slow") {
		t.Errorf("merged: %+v", b)
	}
}

func TestBoardFailsWhenNothingLoads(t *testing.T) {
	c := boardClient(t, func(string) (int, string) { return http.StatusBadGateway, `{"message": "down"}` })
	if _, err := c.Board(t.Context(), []core.Column{{ID: "a", Query: "is:open"}, {ID: "b"}}); err == nil {
		t.Error("a host that is down must be an error")
	}
}

func TestWithDates(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	got := withDates("merged:>=@today-15d created:<@today is:open", now)
	if want := "merged:>=2026-02-23 created:<2026-03-10 is:open"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
