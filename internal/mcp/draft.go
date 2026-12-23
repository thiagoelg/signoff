package mcp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thiagoelg/signoff/internal/core"
)

type commentInput struct {
	Path      string `json:"path"`
	Line      int    `json:"line,omitempty" jsonschema:"line number from get_diff; leave it out to comment on the whole file"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"first line, when the comment covers several lines that end at line"`
	Side      string `json:"side,omitempty" jsonschema:"new (default) or old; use old only for removed lines"`
	Body      string `json:"body" jsonschema:"Markdown. A suggestion block replaces the commented lines."`
}

func (c commentInput) where() string {
	if c.Line == 0 {
		return c.Path
	}
	return fmt.Sprintf("%s:%d", c.Path, c.Line)
}

type commentsInput struct {
	pullInput
	Comments []commentInput `json:"comments"`
}

type editInput struct {
	pullInput
	ID   string `json:"id" jsonschema:"ID from get_review_draft"`
	Body string `json:"body" jsonschema:"the new text; leave it empty to delete the draft"`
}

type summaryInput struct {
	pullInput
	Body string `json:"body" jsonschema:"Markdown"`
}

func (s *server) addDraftTools(m *sdk.Server) {
	addTool(m, &sdk.Tool{Name: "get_review_draft", Annotations: reads("Read the draft review"),
		Description: "Returns the unpublished review: its summary and all draft comments, yours and the user's."}, s.review)
	addTool(m, &sdk.Tool{Name: "draft_comments", Annotations: drafts("Draft comments", false),
		Description: "Adds draft comments to lines of the diff. They appear in the user's window at once, and only the user can publish them."}, s.addDrafts)
	addTool(m, &sdk.Tool{Name: "edit_draft_comment", Annotations: drafts("Edit a draft comment", true),
		Description: "Changes or deletes one of your drafts. Drafts that the user wrote or edited cannot be changed."}, s.edit)
	addTool(m, &sdk.Tool{Name: "set_review_summary", Annotations: drafts("Write the summary", true),
		Description: "Drafts the summary of the review. It never replaces a summary that the user wrote."}, s.summary)
	addTool(m, &sdk.Tool{Name: "show_pull_request", Annotations: &sdk.ToolAnnotations{Title: "Open the window"},
		Description: "Opens a pull request in a Signoff window for the user. Use it only when the user asks for it."}, s.open)
}

func (s *server) review(ctx context.Context, _ string, in pullInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	var r core.ReviewDraft
	if err := s.api.get(ctx, pullPath(ref, "/drafts"), nil, &r); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Summary by %s\n%s\n\n# Draft comments\n", owner(r.BodyAgent), orNone(r.Body))
	for _, d := range r.Drafts {
		where := d.Path
		if !d.FileLevel {
			where = fmt.Sprintf("%s:%d (%s)", d.Path, d.Line, sideName(d.Side))
		}
		fmt.Fprintf(&b, "- id %s, %s, by %s\n  %s\n", d.ID, where, owner(d.Agent), strings.ReplaceAll(d.Body, "\n", "\n  "))
	}
	if len(r.Drafts) == 0 {
		b.WriteString("none\n")
	}
	return b.String(), nil
}

func owner(agent string) string {
	if agent == "" {
		return "the user"
	}
	return agent
}

func sideName(s core.Side) string {
	if s == core.SideLeft {
		return "old"
	}
	return "new"
}

func (s *server) addDrafts(ctx context.Context, agent string, in commentsInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	if len(in.Comments) == 0 {
		return "", fmt.Errorf("comments is empty")
	}
	d, err := s.lastDiff(ctx, ref)
	if err != nil {
		return "", err
	}
	var saved, refused []string
	for _, c := range in.Comments {
		draft, err := place(d, c)
		if err == nil {
			err = s.api.send(ctx, agent, http.MethodPut, pullPath(ref, "/drafts"), draft, &draft)
		}
		if err != nil {
			refused = append(refused, fmt.Sprintf("- %s: %v", c.where(), err))
		} else {
			saved = append(saved, fmt.Sprintf("- %s has id %s", c.where(), draft.ID))
		}
	}
	if len(saved) == 0 {
		return "", fmt.Errorf("no comment was saved:\n%s", strings.Join(refused, "\n"))
	}
	text := fmt.Sprintf("Saved %d of %d comments as drafts. The user can edit and publish them in Signoff.\n%s\n", len(saved), len(in.Comments), strings.Join(saved, "\n"))
	if len(refused) > 0 {
		text += fmt.Sprintf("\nNot saved:\n%s\n", strings.Join(refused, "\n"))
	}
	return text, nil
}

func (s *server) edit(ctx context.Context, agent string, in editInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Body) == "" {
		if err := s.api.send(ctx, agent, http.MethodDelete, pullPath(ref, "/drafts/"+url.PathEscape(in.ID)), nil, nil); err != nil {
			return "", err
		}
		return "Deleted.", nil
	}
	var r core.ReviewDraft
	if err := s.api.get(ctx, pullPath(ref, "/drafts"), nil, &r); err != nil {
		return "", err
	}
	for _, d := range r.Drafts {
		if d.ID == in.ID {
			d.Body = strings.TrimSpace(in.Body)
			if err := s.api.send(ctx, agent, http.MethodPut, pullPath(ref, "/drafts"), d, nil); err != nil {
				return "", err
			}
			return "Changed.", nil
		}
	}
	return "", fmt.Errorf("there is no draft with id %q; the user may have deleted or published it", in.ID)
}

func (s *server) summary(ctx context.Context, agent string, in summaryInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	if err := s.api.send(ctx, agent, http.MethodPut, pullPath(ref, "/draft-body"), map[string]string{"body": strings.TrimSpace(in.Body)}, nil); err != nil {
		return "", err
	}
	return "Saved. The user sees it when finishing the review.", nil
}

func (s *server) open(_ context.Context, _ string, in pullInput) (string, error) {
	ref, err := in.ref()
	if err != nil {
		return "", err
	}
	if err := s.show("pr/" + ref.Key()); err != nil {
		return "", err
	}
	return "Opened.", nil
}
