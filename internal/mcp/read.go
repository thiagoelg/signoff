package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf16"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxDiffText  = 120_000
	maxFileLines = 1_500
	maxLocations = 200
)

type listInput struct {
	Host   string `json:"host,omitempty" jsonschema:"only this host, such as github.com"`
	Search string `json:"search,omitempty" jsonschema:"a GitHub search, such as 'repo:cli/cli is:open'; without it you get the user's board"`
}

type diffInput struct {
	pullInput
	Paths            []string `json:"paths,omitempty" jsonschema:"only these files"`
	SinceLastReview  bool     `json:"since_last_review,omitempty" jsonschema:"only what changed after the user's latest review"`
	IncludeGenerated bool     `json:"include_generated,omitempty" jsonschema:"also show lock files and other generated files"`
}

type fileInput struct {
	pullInput
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	Version   string `json:"version,omitempty" jsonschema:"new (default) or old: after or before the pull request"`
}

type searchInput struct {
	pullInput
	Query string `json:"query" jsonschema:"a name, or any text when kind is text"`
	Kind  string `json:"kind,omitempty" jsonschema:"definition, usages or text (default)"`
	Path  string `json:"path,omitempty" jsonschema:"file where the name appears; makes definition and usages exact"`
	Line  int    `json:"line,omitempty" jsonschema:"line in that file where the name appears"`
}

func (s *server) addReadTools(m *sdk.Server) {
	addTool(m, &sdk.Tool{Name: "list_pull_requests", Annotations: reads("List pull requests"),
		Description: "Lists the pull requests that wait for the user, the user's own, and others they take part in. Can also search GitHub."}, s.list)
	addTool(m, &sdk.Tool{Name: "get_pull_request", Annotations: reads("Read a pull request"),
		Description: "Returns the description, the state of checks and reviewers, the changed files and the open threads."}, s.pull)
	addTool(m, &sdk.Tool{Name: "get_diff", Annotations: reads("Read the diff"),
		Description: "Returns the diff. Every line starts with its old and its new line number, which draft_comments needs."}, s.diff)
	addTool(m, &sdk.Tool{Name: "read_file", Annotations: reads("Read a file"),
		Description: "Returns any file of the repository as it is in the pull request, with line numbers."}, s.file)
	addTool(m, &sdk.Tool{Name: "search_code", Annotations: reads("Search the code"),
		Description: "Finds definitions, usages or text in the whole repository as it is in the pull request."}, s.search)
}

func (s *server) list(ctx context.Context, _ string, in listInput) (string, error) {
	var boot core.Boot
	if err := s.api.get(ctx, "/api/boot", nil, &boot); err != nil {
		return "", err
	}
	if boot.NeedsSetup {
		return "", errors.New("Signoff is not set up yet. Ask the user to open Signoff, which leads them through it")
	}
	var b strings.Builder
	for _, h := range boot.Hosts {
		if in.Host != "" && h.Name != in.Host {
			continue
		}
		board := core.Board{}
		var err error
		if in.Search != "" {
			column := core.ColumnItems{Title: "Found"}
			err = s.api.get(ctx, "/api/search/"+url.PathEscape(h.Name), url.Values{"q": {in.Search}}, &column.Found)
			board.Columns = []core.ColumnItems{column}
		} else {
			err = s.api.get(ctx, "/api/board/"+url.PathEscape(h.Name), nil, &board)
		}
		if err != nil {
			fmt.Fprintf(&b, "# %s could not be read: %v\n", h.Name, err)
			continue
		}
		for i, items := range board.Shown() {
			fmt.Fprintf(&b, "# %s on %s\n", board.Columns[i].Title, h.Name)
			for _, pr := range items {
				fmt.Fprintf(&b, "- %s\n  %s, by %s%s\n", pr.URL, pr.Title, pr.Author.Login, notes(pr))
			}
			if problem := board.Columns[i].Problem; problem != "" {
				fmt.Fprintf(&b, "could not be loaded: %s\n", problem)
			} else if len(items) == 0 {
				b.WriteString("none\n")
			}
		}
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("gh is not logged in to any matching host; the user can run: gh auth login")
	}
	return b.String(), nil
}

func notes(pr core.PRSummary) string {
	var out string
	if !pr.Partial {
		out = fmt.Sprintf(", +%d -%d in %d files", pr.Additions, pr.Deletions, pr.ChangedFiles)
	}
	if pr.State != core.PRStateOpen {
		out += ", " + strings.ToLower(string(pr.State))
	}
	if pr.Draft {
		out += ", draft"
	}
	if pr.ReviewDecision != "" {
		out += ", " + strings.ToLower(pr.ReviewDecision)
	}
	if pr.ChangedSinceMyReview {
		out += ", changed since the user's review"
	}
	return out
}

func (s *server) loadDiff(ctx context.Context, ref core.PRRef) (*core.Diff, error) {
	d := &core.Diff{}
	if err := s.api.get(ctx, pullPath(ref, "/diff"), nil, d); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read[ref.Key()] = d
	return d, nil
}

func (s *server) lastDiff(ctx context.Context, ref core.PRRef) (*core.Diff, error) {
	s.mu.Lock()
	d := s.read[ref.Key()]
	s.mu.Unlock()
	if d != nil {
		return d, nil
	}
	return s.loadDiff(ctx, ref)
}

func (s *server) pull(ctx context.Context, _ string, in pullInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	var pr core.PullRequest
	if err := s.api.get(ctx, pullPath(ref, ""), nil, &pr); err != nil {
		return "", err
	}
	d, err := s.loadDiff(ctx, ref)
	if err != nil {
		return "", err
	}
	var talk core.Conversation
	if err := s.api.get(ctx, pullPath(ref, "/conversation"), nil, &talk); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n%s\nBy %s, %s into %s, %s%s\n\n", pr.Title, pr.URL, pr.Author.Login, pr.HeadRef, pr.BaseRef, strings.ToLower(string(pr.State)), notes(pr.PRSummary))
	fmt.Fprintf(&b, "## Description\n%s\n\n## Files\n", orNone(pr.Body))
	for i := range d.Files {
		fmt.Fprintf(&b, "- %s\n", fileTitle(&d.Files[i]))
	}
	b.WriteString("\n## Commits\n")
	for _, c := range pr.Commits {
		fmt.Fprintf(&b, "- %.10s %s\n", c.SHA, c.Headline)
	}
	b.WriteString("\n## Checks that did not pass\n")
	failed := slices.DeleteFunc(slices.Clone(pr.Checks), func(c core.Check) bool {
		return slices.Contains([]string{"SUCCESS", "NEUTRAL", "SKIPPED"}, c.State)
	})
	for _, c := range failed {
		fmt.Fprintf(&b, "- %s: %s %s\n", c.Name, strings.ToLower(c.State), c.Description)
	}
	if len(failed) == 0 {
		b.WriteString("none\n")
	}
	b.WriteString("\n## Conversation\n")
	for _, r := range talk.Reviews {
		if r.Body != "" {
			fmt.Fprintf(&b, "%s (%s): %s\n", r.Author.Login, strings.ToLower(r.State), r.Body)
		}
	}
	for _, c := range talk.Comments {
		fmt.Fprintf(&b, "%s: %s\n", c.Author.Login, c.Body)
	}
	b.WriteString("\n## Threads on the code\n")
	for _, t := range talk.Threads {
		state := "open"
		if t.Resolved {
			state = "resolved"
		}
		if t.Outdated {
			state += ", outdated"
		}
		line := t.Line
		if line == 0 {
			line = t.OriginalLine
		}
		fmt.Fprintf(&b, "%s:%d (%s)\n", t.Path, line, state)
		for _, c := range t.Comments {
			fmt.Fprintf(&b, "  %s: %s\n", c.Author.Login, strings.ReplaceAll(c.Body, "\n", "\n    "))
		}
	}
	return b.String(), nil
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "none"
	}
	return s
}

func (s *server) diff(ctx context.Context, _ string, in diffInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	d, err := s.loadDiff(ctx, ref)
	if err != nil {
		return "", err
	}
	if in.SinceLastReview {
		var pr core.PullRequest
		if err := s.api.get(ctx, pullPath(ref, ""), nil, &pr); err != nil {
			return "", err
		}
		if pr.LastReviewedSHA == "" {
			return "", fmt.Errorf("the user has not reviewed this pull request yet; call get_diff without since_last_review")
		}
		changed := core.Diff{}
		if err := s.api.get(ctx, pullPath(ref, "/range"), url.Values{"from": {pr.LastReviewedSHA}, "to": {pr.HeadSHA}}, &changed); err != nil {
			return "", err
		}
		d = &changed
	}
	var b strings.Builder
	var generated, tooMuch []string
	for i := range d.Files {
		f := &d.Files[i]
		asked := slices.Contains(in.Paths, f.Path)
		if len(in.Paths) > 0 && !asked {
			continue
		}
		if f.Generated && !asked && !in.IncludeGenerated {
			generated = append(generated, f.Path)
			continue
		}
		text := formatFile(f)
		if b.Len() > 0 && b.Len()+len(text) > maxDiffText {
			tooMuch = append(tooMuch, f.Path)
			continue
		}
		b.WriteString(text)
	}
	if len(generated) > 0 {
		fmt.Fprintf(&b, "\nGenerated files left out: %s\n", strings.Join(generated, ", "))
	}
	if len(tooMuch) > 0 {
		fmt.Fprintf(&b, "\nThe diff is too long for one answer. Ask for these files with paths: %s\n", strings.Join(tooMuch, ", "))
	}
	if b.Len() == 0 {
		return "No changes match.", nil
	}
	return b.String(), nil
}

func (s *server) loadFile(ctx context.Context, ref core.PRRef, path, sha string) ([]string, error) {
	var f core.FileText
	if err := s.api.get(ctx, pullPath(ref, "/file"), url.Values{"path": {path}, "sha": {sha}}, &f); err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(f.Text, "\n"), "\n"), nil
}

func (s *server) file(ctx context.Context, _ string, in fileInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	d, err := s.lastDiff(ctx, ref)
	if err != nil {
		return "", err
	}
	sha := d.To
	if in.Version == "old" {
		sha = d.From
	}
	lines, err := s.loadFile(ctx, ref, in.Path, sha)
	if err != nil {
		return "", err
	}
	from := max(1, in.StartLine)
	to := len(lines)
	if in.EndLine > 0 {
		to = min(to, in.EndLine)
	}
	if from > to {
		return "", fmt.Errorf("%s has %d lines", in.Path, len(lines))
	}
	cut := min(to, from+maxFileLines-1)
	var b strings.Builder
	for i := from; i <= cut; i++ {
		fmt.Fprintf(&b, "%5d %s\n", i, lines[i-1])
	}
	if cut < to {
		fmt.Fprintf(&b, "The file goes on until line %d. Use start_line to read more.\n", to)
	}
	return b.String(), nil
}

func (s *server) search(ctx context.Context, _ string, in searchInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	route, query := "/search", url.Values{"q": {in.Query}}
	if in.Kind == "definition" || in.Kind == "usages" {
		route = map[string]string{"definition": "/definition", "usages": "/references"}[in.Kind]
		query = url.Values{"word": {in.Query}, "path": {in.Path}}
		if in.Path != "" && in.Line > 0 {
			if lines, err := s.loadFile(ctx, ref, in.Path, ""); err == nil && in.Line <= len(lines) {
				if at := strings.Index(lines[in.Line-1], in.Query); at >= 0 {
					query.Set("line", fmt.Sprint(in.Line))
					query.Set("column", fmt.Sprint(len(utf16.Encode([]rune(lines[in.Line-1][:at])))))
				}
			}
		}
	}
	var answer core.CodeAnswer
	if err := s.api.get(ctx, pullPath(ref, route), query, &answer); err != nil {
		return "", err
	}
	if len(answer.Locations) == 0 {
		return "Nothing found.", nil
	}
	var b strings.Builder
	for i, l := range answer.Locations {
		if i == maxLocations {
			answer.Truncated = true
			break
		}
		fmt.Fprintf(&b, "%s:%d: %s\n", l.Path, l.Line, l.Text)
	}
	if answer.Truncated {
		b.WriteString("There are more results. Use a more specific query.\n")
	}
	return b.String(), nil
}
