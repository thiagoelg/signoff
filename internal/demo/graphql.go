package demo

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

var operation = regexp.MustCompile(`^\s*(?:query|mutation)\s+(\w+)`)

func (h *Hub) graphql(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string `json:"query"`
		Variables object `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, object{"message": err.Error()})
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	name := ""
	if m := operation.FindStringSubmatch(req.Query); m != nil {
		name = m[1]
	}
	if strings.HasPrefix(strings.TrimSpace(req.Query), "mutation") {
		h.Calls = append(h.Calls, name)
	}
	data, err := h.resolve(name, req.Variables)
	if err != nil {
		reply(w, http.StatusOK, object{"data": nil, "errors": []object{{"message": err.Error()}}})
		return
	}
	reply(w, http.StatusOK, object{"data": data})
}

func (h *Hub) resolve(name string, vars object) (any, error) {
	if name == "Board" {
		return h.board(vars), nil
	}
	if name == "Watching" {
		return object{"viewer": object{"watching": page(h.watched())}}, nil
	}
	if name == "AddedRepos" {
		out := object{}
		for i := 0; vars[fmt.Sprintf("o%d", i)] != nil; i++ {
			for _, r := range h.repos {
				if strings.EqualFold(text(vars, fmt.Sprintf("o%d", i)), h.owner) && strings.EqualFold(text(vars, fmt.Sprintf("r%d", i)), r.name) {
					out[fmt.Sprintf("a%d", i)] = h.repository(r)
				}
			}
		}
		return out, nil
	}
	if p := h.find(text(vars, "repo"), number(vars, "number")); p != nil {
		switch name {
		case "Pull":
			return object{"viewer": h.actor(Viewer), "repository": object{"mergeCommitAllowed": true, "squashMergeAllowed": true, "rebaseMergeAllowed": false, "pullRequest": h.pull(p)}}, nil
		case "MergeRules":
			return inRepo(p.mergeRules()), nil
		case "Conversation":
			return inRepo(h.conversation(p)), nil
		case "Viewed":
			nodes := []object{}
			for _, f := range p.files {
				state := "UNVIEWED"
				if p.viewed[f.path] {
					state = "VIEWED"
				}
				nodes = append(nodes, object{"path": f.path, "viewerViewedState": state})
			}
			return inRepo(object{"files": page(nodes)}), nil
		case "PendingReview":
			nodes := []object{}
			for _, r := range p.reviews {
				if r.state == "PENDING" {
					nodes = append(nodes, object{"id": r.id})
				}
			}
			return inRepo(object{"id": nodeID(p), "reviews": object{"nodes": nodes}}), nil
		}
	}
	return h.mutate(name, vars)
}

func inRepo(p object) object {
	return object{"repository": object{"pullRequest": p}}
}

func page(nodes []object) object {
	return object{"pageInfo": object{"hasNextPage": false, "endCursor": ""}, "nodes": nodes}
}

func nodeID(p *pull) string { return fmt.Sprintf("PR_%d", p.number) }

func (h *Hub) actor(login string) object {
	if h.name == EnterpriseHostName {
		return object{"__typename": "User", "login": login, "avatarUrl": "https://avatars." + h.name + "/u/" + login + "?s=48"}
	}
	color := map[string]string{"hubot": "7c5cff", "mona": "e2557a", "ana": "d9822b", "ravi": "2f7fd1", "yuki": "b0479f"}[login]
	if color == "" {
		color = "2aa27a"
	}
	svg := fmt.Sprintf("data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48'%%3E%%3Crect width='48' height='48' fill='%%23%s'/%%3E%%3Ctext x='24' y='33' font-size='26' font-family='sans-serif' fill='white' text-anchor='middle'%%3E%s%%3C/text%%3E%%3C/svg%%3E", color, strings.ToUpper(login[:1]))
	return object{"__typename": "User", "login": login, "avatarUrl": svg}
}

func (h *Hub) watched() []object {
	nodes := []object{}
	for _, r := range h.repos {
		if r.name != notWatched {
			nodes = append(nodes, h.repository(r))
		}
	}
	return nodes
}

func (h *Hub) repository(r *repository) object {
	open := 0
	for _, p := range h.pulls {
		if p.repo == r && p.state == "OPEN" {
			open++
		}
	}
	return object{"name": r.name, "owner": object{"login": r.owner}, "isArchived": false, "pullRequests": object{"totalCount": open}}
}

func (h *Hub) board(vars object) object {
	out := object{}
	for key, value := range vars {
		if id, ok := strings.CutPrefix(key, "n"); ok {
			if p := h.find(text(vars, "r"+id), number(vars, key)); p != nil && strings.EqualFold(text(vars, "o"+id), h.owner) {
				out["c"+id] = object{"pullRequest": h.summary(p)}
			}
		}
		if key == "q" {
			nodes := []object{}
			for _, p := range h.pulls {
				if p.matches(value.(string)) {
					nodes = append(nodes, h.summary(p))
				}
			}
			slices.SortStableFunc(nodes, func(a, b object) int { return b["updatedAt"].(time.Time).Compare(a["updatedAt"].(time.Time)) })
			out["found"] = object{"issueCount": len(nodes), "nodes": nodes}
		}
	}
	return out
}

func (p *pull) mergedAt() any {
	if p.merged.IsZero() {
		return nil
	}
	return p.merged
}

func (p *pull) approved() bool {
	return slices.ContainsFunc(p.reviews, func(r *review) bool { return r.state == "APPROVED" })
}

func (p *pull) reviewedByViewer() bool {
	return slices.ContainsFunc(p.reviews, func(r *review) bool { return r.author == Viewer && r.state != "PENDING" })
}

func (p *pull) matches(query string) bool {
	facts := map[string]bool{
		"is:open": p.state == "OPEN", "is:closed": p.state != "OPEN", "is:merged": p.state == "MERGED",
		"review-requested:@me": slices.Contains(p.requested, Viewer), "author:@me": p.author == Viewer,
		"reviewed-by:@me": p.reviewedByViewer(), "involves:@me": p.author == Viewer || p.reviewedByViewer(), "review:approved": p.approved(),
	}
	fields := strings.Fields(query)
	inRepo := func(term string) bool { return strings.HasPrefix(term, "repo:") }
	if slices.ContainsFunc(fields, inRepo) && !slices.Contains(fields, "repo:"+p.repo.owner+"/"+p.repo.name) {
		return false
	}
	for _, term := range fields {
		if date, ok := strings.CutPrefix(term, "merged:>="); ok && p.merged.Format(time.DateOnly) < date {
			return false
		}
		negated := strings.HasPrefix(term, "-")
		value, known := facts[strings.TrimPrefix(term, "-")]
		if known && value == negated {
			return false
		}
		if !strings.Contains(term, ":") && !strings.Contains(strings.ToLower(p.title), strings.ToLower(term)) {
			return false
		}
	}
	return true
}

func (p *pull) rollup() any {
	if len(p.checks) == 0 {
		return nil
	}
	state := "SUCCESS"
	for _, c := range p.checks {
		if c["conclusion"] == "FAILURE" {
			state = "FAILURE"
		}
	}
	return object{"state": state, "contexts": object{"nodes": p.checks}}
}

func (h *Hub) summary(p *pull) object {
	add, del := 0, 0
	for _, f := range p.files {
		add, del = add+f.additions, del+f.deletions
	}
	var decision, latest any
	for _, r := range p.reviews {
		if r.state == "APPROVED" || r.state == "CHANGES_REQUESTED" {
			decision = r.state
		}
		if r.author == Viewer {
			latest = object{"state": r.state, "commit": object{"oid": r.sha}}
		}
	}
	return object{
		"number": p.number, "title": p.title, "url": fmt.Sprintf("https://%s/%s/%s/pull/%d", h.name, p.repo.owner, p.repo.name, p.number), "state": p.state, "isDraft": p.draft,
		"additions": add, "deletions": del, "changedFiles": len(p.files), "reviewDecision": decision, "baseRefName": "main", "headRefName": p.branch, "headRefOid": p.head(),
		"createdAt": p.commits[0].date, "updatedAt": p.updated, "mergedAt": p.mergedAt(), "author": h.actor(p.author), "repository": object{"name": p.repo.name, "owner": object{"login": p.repo.owner}},
		"labels": object{"nodes": p.labels}, "comments": object{"totalCount": len(p.comments)},
		"commits": object{"nodes": []object{{"commit": object{"statusCheckRollup": p.rollup()}}}}, "viewerLatestReview": latest,
	}
}

func (h *Hub) pull(p *pull) object {
	o := h.summary(p)
	history := []object{}
	for _, c := range p.commits {
		headline, body, _ := strings.Cut(c.message, "\n\n")
		history = append(history, object{"commit": object{"oid": c.sha, "messageHeadline": headline, "messageBody": body, "committedDate": c.date,
			"author": object{"name": c.author, "user": h.actor(c.author)}, "parents": object{"nodes": []object{{"oid": c.parent}}}}})
	}
	requests, latest := []object{}, []object{}
	for _, r := range p.requested {
		requests = append(requests, object{"requestedReviewer": h.actor(r), "asCodeOwner": r == "ravi"})
	}
	for i, r := range p.reviews {
		if !slices.ContainsFunc(p.reviews[i+1:], func(later *review) bool { return later.author == r.author }) {
			latest = append(latest, object{"state": r.state, "author": h.actor(r.author), "submittedAt": r.created, "commit": object{"oid": r.sha}})
		}
	}
	for k, v := range (object{
		"id": nodeID(p), "body": p.body, "bodyHTML": renderMarkdown(p.body), "baseRefOid": p.repo.base, "mergeable": "MERGEABLE", "mergeStateStatus": p.mergeState(),
		"viewerDidAuthor": p.author == Viewer, "viewerCanUpdate": true, "reviewRequests": object{"nodes": requests}, "latestReviews": object{"nodes": latest},
		"history": object{"nodes": history}, "checks": object{"nodes": []object{{"commit": object{"statusCheckRollup": p.rollup()}}}},
	}) {
		o[k] = v
	}
	return o
}

func (p *pull) approvals() int {
	latest := map[string]string{}
	for _, r := range p.reviews {
		if r.state == "APPROVED" || r.state == "CHANGES_REQUESTED" {
			latest[r.author] = r.state
		}
	}
	n := 0
	for _, state := range latest {
		if state == "APPROVED" {
			n++
		}
	}
	return n
}

func (p *pull) mergeState() string {
	passed := func(name string) bool {
		return slices.ContainsFunc(p.checks, func(c object) bool { return c["name"] == name && c["conclusion"] == "SUCCESS" })
	}
	r := p.repo.rules
	open := slices.ContainsFunc(p.threads, func(t *thread) bool { return !t.resolved })
	if p.approvals() < r.approvals || r.conversations && open || slices.ContainsFunc(r.checks, func(c string) bool { return !passed(c) }) {
		return "BLOCKED"
	}
	return "CLEAN"
}

func (p *pull) mergeRules() object {
	r := p.repo.rules
	reviews, checks := []object{}, []object{}
	for range p.approvals() {
		reviews = append(reviews, object{"state": "APPROVED"})
	}
	for _, c := range r.checks {
		checks = append(checks, object{"context": c})
	}
	active := object{"enforcement": "ACTIVE"}
	return object{"viewerCanMergeAsAdmin": r.canBypass, "latestOpinionatedReviews": object{"nodes": reviews}, "baseRef": object{"rules": object{"nodes": []object{
		{"type": "PULL_REQUEST", "repositoryRuleset": active, "parameters": object{"requiredApprovingReviewCount": r.approvals, "requiredReviewThreadResolution": r.conversations, "allowedMergeMethods": []string{"MERGE", "SQUASH"}}},
		{"type": "REQUIRED_STATUS_CHECKS", "repositoryRuleset": active, "parameters": object{"requiredStatusChecks": checks}},
	}}}}
}

func (h *Hub) conversation(p *pull) object {
	node := func(c *comment) object {
		state := "SUBMITTED"
		if c.pending {
			state = "PENDING"
		}
		return object{"id": fmt.Sprintf("C_%d", c.id), "databaseId": c.id, "body": c.body, "bodyHTML": renderMarkdown(c.body), "createdAt": c.created, "url": "https://" + h.name, "viewerDidAuthor": c.author == Viewer, "author": h.actor(c.author), "state": state}
	}
	threads, comments, reviews := []object{}, []object{}, []object{}
	for _, t := range p.threads {
		nodes := []object{}
		for _, c := range t.comments {
			n := node(c)
			n["diffHunk"] = t.hunk
			if t.reviewID != "" {
				n["pullRequestReview"] = object{"id": t.reviewID}
			}
			nodes = append(nodes, n)
		}
		o := object{"id": t.id, "path": t.draft.Path, "originalLine": max(t.draft.Line, 1), "diffSide": t.draft.Side, "subjectType": "LINE", "isResolved": t.resolved, "isOutdated": t.outdated, "viewerCanResolve": true, "comments": object{"nodes": nodes}}
		if t.draft.FileLevel {
			o["subjectType"], o["diffSide"] = "FILE", core.SideRight
		} else if !t.outdated {
			o["line"] = t.draft.Line
			if t.draft.StartLine > 0 {
				o["startLine"], o["startDiffSide"] = t.draft.StartLine, t.draft.StartSide
			}
		}
		threads = append(threads, o)
	}
	for _, c := range p.comments {
		comments = append(comments, node(c))
	}
	for i, r := range p.reviews {
		reviews = append(reviews, object{"id": r.id, "databaseId": i + 1, "body": r.body, "bodyHTML": renderMarkdown(r.body), "createdAt": r.created, "url": "https://" + h.name, "viewerDidAuthor": r.author == Viewer, "author": h.actor(r.author), "state": r.state, "commit": object{"oid": r.sha}})
	}
	return object{"reviewThreads": page(threads), "comments": page(comments), "reviews": page(reviews)}
}

func draftOf(in object) core.Draft {
	return core.Draft{Path: text(in, "path"), Body: text(in, "body"), Line: number(in, "line"), StartLine: number(in, "startLine"), Side: core.Side(text(in, "side")), StartSide: core.Side(text(in, "startSide")), FileLevel: text(in, "subjectType") == "FILE"}
}

func (h *Hub) mutate(name string, vars object) (any, error) {
	in, _ := vars["input"].(object)
	switch name {
	case "AddReview":
		return h.addReview(in)
	case "AddThread":
		p, r := h.review(text(in, "pullRequestReviewId"))
		if r == nil {
			return nil, fmt.Errorf("could not resolve the review")
		}
		return object{"addPullRequestReviewThread": object{}}, h.addThread(p, draftOf(in), r.id)
	case "SubmitReview":
		p, r := h.review(text(in, "pullRequestReviewId"))
		if r == nil {
			return nil, fmt.Errorf("could not resolve the review")
		}
		return object{"submitPullRequestReview": object{}}, p.submit(r, text(in, "event"), text(in, "body"))
	case "DeleteReview":
		p, r := h.review(text(vars, "id"))
		if r == nil {
			return nil, fmt.Errorf("could not resolve the review")
		}
		p.discard(r)
		return object{}, nil
	case "Resolve", "Unresolve":
		for _, p := range h.pulls {
			for _, t := range p.threads {
				if t.id == text(vars, "id") {
					t.resolved = name == "Resolve"
					return object{}, nil
				}
			}
		}
		return nil, fmt.Errorf("could not resolve the thread")
	}
	p := h.byNode(text(vars, "id"))
	if p == nil {
		return nil, fmt.Errorf("could not resolve %s", name)
	}
	switch name {
	case "MarkViewed":
		p.viewed[text(vars, "path")] = true
	case "UnmarkViewed":
		delete(p.viewed, text(vars, "path"))
	case "Ready":
		p.draft = false
	case "ToDraft":
		p.draft = true
	default:
		return nil, fmt.Errorf("unknown operation %q", name)
	}
	return object{}, nil
}

func (h *Hub) review(id string) (*pull, *review) {
	for _, p := range h.pulls {
		for _, r := range p.reviews {
			if r.id == id {
				return p, r
			}
		}
	}
	return nil, nil
}

func (h *Hub) byNode(id string) *pull {
	i := slices.IndexFunc(h.pulls, func(p *pull) bool { return nodeID(p) == id })
	if i < 0 {
		return nil
	}
	return h.pulls[i]
}

func (h *Hub) addReview(in object) (any, error) {
	p := h.byNode(text(in, "pullRequestId"))
	if p == nil {
		return nil, fmt.Errorf("could not resolve the pull request")
	}
	if slices.ContainsFunc(p.reviews, func(r *review) bool { return r.state == "PENDING" }) {
		return nil, fmt.Errorf("User can only have one pending review per pull request")
	}
	h.nextID++
	r := &review{id: fmt.Sprintf("R_%d", h.nextID), state: "PENDING", author: Viewer, sha: text(in, "commitOID"), created: time.Now().UTC()}
	p.reviews = append(p.reviews, r)
	threads, _ := in["threads"].([]any)
	for _, t := range threads {
		o, _ := t.(object)
		if err := h.addThread(p, draftOf(o), r.id); err != nil {
			p.discard(r)
			return nil, err
		}
	}
	if event := text(in, "event"); event != "" {
		if err := p.submit(r, event, text(in, "body")); err != nil {
			p.discard(r)
			return nil, err
		}
	}
	return object{"addPullRequestReview": object{"pullRequestReview": object{"id": r.id}}}, nil
}

func (p *pull) discard(r *review) {
	p.reviews = slices.DeleteFunc(p.reviews, func(o *review) bool { return o == r })
	p.threads = slices.DeleteFunc(p.threads, func(t *thread) bool { return t.reviewID == r.id })
}

func (p *pull) submit(r *review, event, body string) error {
	if p.author == Viewer && event != "COMMENT" {
		return fmt.Errorf("Can not approve or request changes on your own pull request")
	}
	r.state = map[string]string{"APPROVE": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED", "COMMENT": "COMMENTED"}[event]
	r.body = body
	for _, t := range p.threads {
		if t.reviewID == r.id {
			for _, c := range t.comments {
				c.pending = false
			}
		}
	}
	p.requested = slices.DeleteFunc(p.requested, func(l string) bool { return l == Viewer })
	p.updated = time.Now().UTC()
	return nil
}

var (
	codeBlock  = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	bold       = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	listItem   = regexp.MustCompile(`(?m)^- (.*)$`)
)

// renderMarkdown covers only what the demo texts use.
func renderMarkdown(src string) string {
	s := html.EscapeString(src)
	s = codeBlock.ReplaceAllString(s, "<pre><code>$1</code></pre>")
	s = inlineCode.ReplaceAllString(s, "<code>$1</code>")
	s = bold.ReplaceAllString(s, "<strong>$1</strong>")
	s = listItem.ReplaceAllString(s, "<li>$1</li>")
	parts := strings.Split(s, "\n\n")
	for i, p := range parts {
		if strings.Contains(p, "<li>") {
			parts[i] = "<ul>" + p + "</ul>"
		} else if p != "" && !strings.Contains(p, "<pre>") {
			parts[i] = "<p>" + p + "</p>"
		}
	}
	return strings.Join(parts, "\n")
}
