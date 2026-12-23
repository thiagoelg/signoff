package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/thiagoelg/signoff/internal/core"
)

func threadInput(d core.Draft) map[string]any {
	in := map[string]any{"path": d.Path, "body": d.Body}
	if d.FileLevel {
		in["subjectType"] = "FILE"
		return in
	}
	in["line"], in["side"] = d.Line, d.Side
	if d.StartLine > 0 && (d.StartLine != d.Line || d.StartSide != d.Side) {
		in["startLine"], in["startSide"] = d.StartLine, d.StartSide
	}
	return in
}

// SubmitReview publishes the review with all its drafts. It returns the IDs of
// the drafts that reached GitHub, which can be a part of them when it fails.
func (c *Client) SubmitReview(ctx context.Context, ref core.PRRef, s core.Submission) ([]string, error) {
	if c.ReadOnly {
		return nil, ErrReadOnly
	}
	prID, pending, err := c.pendingReview(ctx, ref)
	if err != nil {
		return nil, err
	}
	inline, fileLevel := []map[string]any{}, false
	all := make([]string, len(s.Drafts))
	for i, d := range s.Drafts {
		all[i] = d.ID
		if d.FileLevel {
			fileLevel = true
		} else {
			inline = append(inline, threadInput(d))
		}
	}
	input := map[string]any{"pullRequestId": prID, "threads": inline}
	if s.SHA != "" {
		input["commitOID"] = s.SHA
	}
	if pending == "" && !fileLevel {
		input["event"], input["body"] = s.Event, s.Body
		if err := c.Mutate(ctx, addReviewMutation, map[string]any{"input": input}, nil); err != nil {
			return nil, err
		}
		return all, nil
	}
	return c.submitInSteps(ctx, input, pending, s, all)
}

// submitInSteps handles what one request cannot: file-level comments, and a
// review that the user already started on github.com.
func (c *Client) submitInSteps(ctx context.Context, input map[string]any, pending string, s core.Submission, all []string) ([]string, error) {
	posted := []string{}
	created := pending == ""
	fail := func(err error) ([]string, error) {
		if !created {
			return posted, err
		}
		if undo := c.Mutate(ctx, deleteReviewMutation, map[string]any{"id": pending}, nil); undo != nil {
			return posted, fmt.Errorf("%w (an unfinished review was left on GitHub: %v)", err, undo)
		}
		return nil, err
	}
	if created {
		var res struct {
			Add struct {
				Review struct {
					ID string `json:"id"`
				} `json:"pullRequestReview"`
			} `json:"addPullRequestReview"`
		}
		if err := c.Mutate(ctx, addReviewMutation, map[string]any{"input": input}, &res); err != nil {
			return nil, err
		}
		pending = res.Add.Review.ID
	}
	for _, d := range s.Drafts {
		if created && !d.FileLevel {
			posted = append(posted, d.ID)
			continue
		}
		in := threadInput(d)
		in["pullRequestReviewId"] = pending
		if err := c.Mutate(ctx, addThreadMutation, map[string]any{"input": in}, nil); err != nil {
			return fail(err)
		}
		posted = append(posted, d.ID)
	}
	submit := map[string]any{"pullRequestReviewId": pending, "event": s.Event, "body": s.Body}
	if err := c.Mutate(ctx, submitReviewMutation, map[string]any{"input": submit}, nil); err != nil {
		return fail(err)
	}
	return all, nil
}

func (c *Client) pendingReview(ctx context.Context, ref core.PRRef) (prID, reviewID string, err error) {
	var res struct {
		Repository *struct {
			PullRequest *struct {
				ID      string `json:"id"`
				Reviews struct {
					Nodes []struct {
						ID string `json:"id"`
					} `json:"nodes"`
				} `json:"reviews"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := c.Query(ctx, pendingReviewQuery, refVars(ref), &res); err != nil {
		return "", "", err
	}
	if res.Repository == nil || res.Repository.PullRequest == nil {
		return "", "", notFound(ref)
	}
	pr := res.Repository.PullRequest
	if len(pr.Reviews.Nodes) > 0 {
		reviewID = pr.Reviews.Nodes[0].ID
	}
	return pr.ID, reviewID, nil
}

// CommentNow publishes one line comment without a review.
func (c *Client) CommentNow(ctx context.Context, ref core.PRRef, sha string, d core.Draft) error {
	in := map[string]any{"path": d.Path, "body": d.Body, "commit_id": sha}
	if d.FileLevel {
		in["subject_type"] = "file"
	} else {
		in["line"], in["side"] = d.Line, d.Side
		if d.StartLine > 0 && (d.StartLine != d.Line || d.StartSide != d.Side) {
			in["start_line"], in["start_side"] = d.StartLine, d.StartSide
		}
	}
	return c.Write(ctx, http.MethodPost, pullPath(ref)+"/comments", in, nil)
}

func (c *Client) Reply(ctx context.Context, ref core.PRRef, commentID int64, body string) error {
	return c.Write(ctx, http.MethodPost, fmt.Sprintf("%s/comments/%d/replies", pullPath(ref), commentID), map[string]string{"body": body}, nil)
}

func (c *Client) CommentOnPR(ctx context.Context, ref core.PRRef, body string) error {
	return c.Write(ctx, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", repoPath(ref.RepoRef), ref.Number), map[string]string{"body": body}, nil)
}

func repoPath(ref core.RepoRef) string {
	return "/repos/" + url.PathEscape(ref.Owner) + "/" + url.PathEscape(ref.Repo)
}

// commentPath covers the two kinds of comments: on a line of code and on the conversation.
func commentPath(ref core.PRRef, commentID int64, onCode bool) string {
	kind := "issues"
	if onCode {
		kind = "pulls"
	}
	return fmt.Sprintf("%s/%s/comments/%d", repoPath(ref.RepoRef), kind, commentID)
}

func (c *Client) EditComment(ctx context.Context, ref core.PRRef, commentID int64, onCode bool, body string) error {
	return c.Write(ctx, http.MethodPatch, commentPath(ref, commentID, onCode), map[string]string{"body": body}, nil)
}

func (c *Client) DeleteComment(ctx context.Context, ref core.PRRef, commentID int64, onCode bool) error {
	return c.Write(ctx, http.MethodDelete, commentPath(ref, commentID, onCode), nil, nil)
}

func (c *Client) ResolveThread(ctx context.Context, threadID string, resolved bool) error {
	mutation := unresolveMutation
	if resolved {
		mutation = resolveMutation
	}
	return c.Mutate(ctx, mutation, map[string]any{"id": threadID}, nil)
}

func (c *Client) MarkViewed(ctx context.Context, prID, path string, viewed bool) error {
	mutation := unmarkViewedMutation
	if viewed {
		mutation = markViewedMutation
	}
	return c.Mutate(ctx, mutation, map[string]any{"id": prID, "path": path}, nil)
}

// Merge passes the head the user looked at, so GitHub refuses if it moved.
func (c *Client) Merge(ctx context.Context, ref core.PRRef, method, sha string) error {
	return c.Write(ctx, http.MethodPut, pullPath(ref)+"/merge", map[string]string{"merge_method": method, "sha": sha}, nil)
}

func (c *Client) SetOpen(ctx context.Context, ref core.PRRef, open bool) error {
	state := "closed"
	if open {
		state = "open"
	}
	return c.Write(ctx, http.MethodPatch, pullPath(ref), map[string]string{"state": state}, nil)
}

func (c *Client) SetDraft(ctx context.Context, prID string, draft bool) error {
	mutation := readyMutation
	if draft {
		mutation = draftMutation
	}
	return c.Mutate(ctx, mutation, map[string]any{"id": prID}, nil)
}
