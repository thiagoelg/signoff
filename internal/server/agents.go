package server

import (
	"context"
	"net/http"
	"regexp"

	"github.com/thiagoelg/signoff/internal/core"
)

// Everything else that changes something is reserved for the user.
var agentWrites = regexp.MustCompile(`^/api/pulls/[^/]+/[^/]+/[^/]+/[0-9]+/(prepare|draft-body|drafts|drafts/[^/]+)$`)

type agentKey struct{}

// agentOf names the agent that sent the request. It is empty for the user.
func agentOf(ctx context.Context) string {
	name, _ := ctx.Value(agentKey{}).(string)
	return name
}

// limitAgents lets agents read and draft, so that only the user can publish.
func limitAgents(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Header.Get(core.AgentHeader)
		if name == "" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && !agentWrites.MatchString(r.URL.EscapedPath()) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "agents can only write drafts; the user publishes them"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), agentKey{}, name)))
	})
}
