package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
)

func (a *App) Drafts(ref core.PRRef) (core.ReviewDraft, error) { return a.Store.Drafts(ref) }

func (a *App) updateDrafts(ref core.PRRef, change func(*core.ReviewDraft) error) (core.ReviewDraft, error) {
	d, err := a.Store.UpdateDrafts(ref, change)
	if err == nil {
		a.Events.Publish(core.Event{Type: core.EventTypeDrafts, PR: ref.Key()})
	}
	return d, err
}

func validateDraft(d core.Draft) error {
	switch {
	case strings.TrimSpace(d.Body) == "":
		return fmt.Errorf("%w: the comment is empty", ErrInvalid)
	case d.Path == "":
		return fmt.Errorf("%w: the comment has no file", ErrInvalid)
	case d.FileLevel:
		return nil
	case d.Line < 1 || d.StartLine < 0:
		return fmt.Errorf("%w: the comment has no line", ErrInvalid)
	case d.Side != core.SideLeft && d.Side != core.SideRight:
		return fmt.Errorf("%w: side must be LEFT or RIGHT", ErrInvalid)
	}
	return nil
}

// ErrNotYours stops agents from changing what the user wrote or took over.
var ErrNotYours = fmt.Errorf("%w: the user wrote or edited this, so an agent cannot change it", ErrInvalid)

func mayChange(agent, owner string) bool { return agent == "" || owner != "" }

// SaveDraft adds a draft, or replaces the one with the same ID. The agent is empty
// when the user saves, and a draft that the user edits belongs to the user from then on.
func (a *App) SaveDraft(ref core.PRRef, agent string, d core.Draft) (core.Draft, error) {
	if err := validateDraft(d); err != nil {
		return d, err
	}
	d.Agent = agent
	if d.ID == "" {
		d.ID = rand.Text()
	}
	_, err := a.updateDrafts(ref, func(r *core.ReviewDraft) error {
		i := slices.IndexFunc(r.Drafts, func(o core.Draft) bool { return o.ID == d.ID })
		if i < 0 {
			r.Drafts = append(r.Drafts, d)
			return nil
		}
		if !mayChange(agent, r.Drafts[i].Agent) {
			return ErrNotYours
		}
		r.Drafts[i] = d
		return nil
	})
	return d, err
}

func (a *App) DeleteDraft(ref core.PRRef, agent, id string) error {
	_, err := a.updateDrafts(ref, func(r *core.ReviewDraft) error {
		i := slices.IndexFunc(r.Drafts, func(d core.Draft) bool { return d.ID == id })
		if i < 0 {
			return nil
		}
		if !mayChange(agent, r.Drafts[i].Agent) {
			return ErrNotYours
		}
		r.Drafts = slices.Delete(r.Drafts, i, i+1)
		return nil
	})
	return err
}

func (a *App) SetReviewBody(ref core.PRRef, agent, body string) error {
	_, err := a.updateDrafts(ref, func(r *core.ReviewDraft) error {
		if r.Body != "" && !mayChange(agent, r.BodyAgent) {
			return ErrNotYours
		}
		r.Body, r.BodyAgent = body, agent
		return nil
	})
	return err
}

// Submit publishes the review and removes the drafts that reached GitHub.
func (a *App) Submit(ctx context.Context, ref core.PRRef, s core.Submission) error {
	gh, err := a.github(ref.Host)
	if err != nil {
		return err
	}
	if s.Event == core.ReviewEventRequestChanges && strings.TrimSpace(s.Body) == "" && len(s.Drafts) == 0 {
		return fmt.Errorf("%w: say what has to change, in the summary or in a comment", ErrInvalid)
	}
	if s.Event == core.ReviewEventComment && strings.TrimSpace(s.Body) == "" && len(s.Drafts) == 0 {
		return fmt.Errorf("%w: there is nothing to submit", ErrInvalid)
	}
	posted, err := gh.SubmitReview(ctx, ref, s)
	if len(posted) == 0 && err != nil {
		return err
	}
	_, saveErr := a.updateDrafts(ref, func(r *core.ReviewDraft) error {
		r.Drafts = slices.DeleteFunc(r.Drafts, func(d core.Draft) bool { return slices.Contains(posted, d.ID) })
		if err == nil {
			r.Body, r.BodyAgent = "", ""
		}
		return nil
	})
	if err != nil {
		return err
	}
	return saveErr
}

// Action changes something on GitHub right away.
type Action func(ctx context.Context, gh GitHub) error

func (a *App) Do(ctx context.Context, ref core.PRRef, act Action) error {
	gh, err := a.github(ref.Host)
	if err != nil {
		return err
	}
	return act(ctx, gh)
}

func (a *App) Markdown(ctx context.Context, ref core.RepoRef, text string) (string, error) {
	gh, err := a.github(ref.Host)
	if err != nil {
		return "", err
	}
	return gh.RenderMarkdown(ctx, text, ref.Owner+"/"+ref.Repo)
}
