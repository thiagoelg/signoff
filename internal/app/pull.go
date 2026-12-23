package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/diff"
)

func diffKey(ref core.PRRef, pr *core.PullRequest) string {
	// The base commit moves all the time without changing the diff; the base branch does not.
	return fmt.Sprintf("diff5/%s/%s/%s", ref.Key(), pr.HeadSHA, pr.BaseRef)
}

// Cached returns what is on disk, without any network access.
func (a *App) Cached(ref core.PRRef) *core.Bundle {
	var b core.Bundle
	if !a.Store.CacheGet("pull/"+ref.Key(), &b.Pull) || b.Pull == nil {
		return nil
	}
	if !a.Store.CacheGet("conversation/"+ref.Key(), &b.Conversation) {
		b.Conversation = nil
	}
	b.Diff = a.cachedDiff(diffKey(ref, b.Pull))
	return &b
}

func (a *App) cachedDiff(key string) *core.Diff {
	if d := a.diffs.get(key); d != nil {
		return d
	}
	var d *core.Diff
	if !a.Store.CacheGet(key, &d) || d == nil {
		return nil
	}
	a.diffs.put(d)
	return d
}

func (a *App) Pull(ctx context.Context, ref core.PRRef) (*core.PullRequest, error) {
	gh, err := a.github(ref.Host)
	if err != nil {
		return nil, err
	}
	return a.pulls.do(ctx, ref.Key(), func(ctx context.Context) (*core.PullRequest, error) {
		pr, err := gh.PullRequest(ctx, ref)
		if err == nil {
			a.Store.CachePut("pull/"+ref.Key(), pr)
		}
		return pr, err
	})
}

// knownPull avoids a request when any version of the pull request will do.
func (a *App) knownPull(ctx context.Context, ref core.PRRef) (*core.PullRequest, error) {
	var pr *core.PullRequest
	if a.Store.CacheGet("pull/"+ref.Key(), &pr) && pr != nil {
		return pr, nil
	}
	return a.Pull(ctx, ref)
}

func (a *App) Conversation(ctx context.Context, ref core.PRRef) (*core.Conversation, error) {
	gh, err := a.github(ref.Host)
	if err != nil {
		return nil, err
	}
	c, err := gh.Conversation(ctx, ref)
	if err == nil {
		a.Store.CachePut("conversation/"+ref.Key(), c)
	}
	return c, err
}

// Diff returns the whole change, exactly as GitHub shows it. Review comments
// need this version, because GitHub accepts only lines that appear in it.
func (a *App) Diff(ctx context.Context, ref core.PRRef) (*core.Diff, error) {
	gh, err := a.github(ref.Host)
	if err != nil {
		return nil, err
	}
	type result struct {
		files []core.DiffFile
		err   error
	}
	pullCtx, stop := context.WithCancel(ctx)
	defer stop()
	var pr *core.PullRequest
	files := make(chan result, 1)
	known := make(chan struct{})
	var pullErr error
	go func() {
		f, err := gh.Files(pullCtx, ref, func() (int, error) {
			<-known
			if pullErr != nil {
				return 0, pullErr
			}
			return pr.ChangedFiles, nil
		})
		files <- result{f, err}
	}()
	pr, pullErr = a.Pull(ctx, ref)
	close(known)
	if pullErr != nil {
		return nil, pullErr
	}
	key := diffKey(ref, pr)
	if d := a.cachedDiff(key); d != nil {
		return d, nil
	}
	res := <-files
	if res.err != nil {
		return nil, res.err
	}
	diff.Annotate(res.files)
	d := &core.Diff{ID: key, From: pr.BaseSHA, To: pr.HeadSHA, Files: res.files}
	a.diffs.put(d)
	a.Store.CachePut(key, d)
	return d, nil
}

// RangeDiff compares two commits, limited to the files of the pull request so
// that merges from the base branch stay out of the way. An empty from means the
// merge base and an empty to means the head.
func (a *App) RangeDiff(ctx context.Context, ref core.PRRef, from, to string, ignoreWhitespace bool) (*core.Diff, error) {
	pr, err := a.knownPull(ctx, ref)
	if err != nil {
		return nil, err
	}
	repo, err := a.repo(ref.RepoRef)
	if err != nil {
		return nil, err
	}
	if from == "" {
		if from, err = a.mergeBase(ctx, ref, pr); err != nil {
			return nil, err
		}
	}
	if to == "" {
		to = pr.HeadSHA
	}
	id := fmt.Sprintf("range/%s/%s/%s/%t", ref.Key(), from, to, ignoreWhitespace)
	if d := a.diffs.get(id); d != nil {
		return d, nil
	}
	files, err := repo.Diff(ctx, from, to, ignoreWhitespace)
	if err != nil {
		return nil, err
	}
	if whole := a.cachedDiff(diffKey(ref, pr)); whole != nil {
		inPull := map[string]bool{}
		for _, f := range whole.Files {
			inPull[f.Path], inPull[f.OldPath] = true, true
		}
		files = slices.DeleteFunc(files, func(f core.DiffFile) bool { return !inPull[f.Path] && !inPull[f.OldPath] })
	}
	diff.Annotate(files)
	d := &core.Diff{ID: id, From: from, To: to, Files: files}
	a.diffs.put(d)
	return d, nil
}

// OmittedFile computes the diff of a file that GitHub considered too large.
func (a *App) OmittedFile(ctx context.Context, ref core.PRRef, path string) (*core.DiffFile, error) {
	whole, err := a.RangeDiff(ctx, ref, "", "", false)
	if err != nil {
		return nil, err
	}
	for i := range whole.Files {
		if whole.Files[i].Path == path {
			return &whole.Files[i], nil
		}
	}
	return nil, fmt.Errorf("%w: %s is not part of this pull request", ErrInvalid, path)
}

func (a *App) mergeBase(ctx context.Context, ref core.PRRef, pr *core.PullRequest) (string, error) {
	key := "mergebase/" + ref.RepoRef.Key() + "/" + pr.BaseSHA + "/" + pr.HeadSHA
	var sha string
	if a.Store.CacheGet(key, &sha) && sha != "" {
		return sha, nil
	}
	gh, err := a.github(ref.Host)
	if err != nil {
		return "", err
	}
	if sha, err = gh.MergeBase(ctx, ref.RepoRef, pr.BaseSHA, pr.HeadSHA); err != nil {
		return "", err
	}
	a.Store.CachePut(key, sha)
	return sha, nil
}

// Viewed combines the marks on GitHub with the local ones, which exist when
// GitHub could not be reached or in read-only mode.
func (a *App) Viewed(ctx context.Context, ref core.PRRef, d *core.Diff) *core.ViewedFiles {
	viewed, changed := map[string]bool{}, map[string]bool{}
	local := a.Store.Viewed(ref)
	for _, f := range d.Files {
		if sha, ok := local[f.Path]; ok {
			viewed[f.Path] = sha == f.SHA
			changed[f.Path] = sha != f.SHA
		}
	}
	if gh, err := a.github(ref.Host); err == nil {
		if remote, err := gh.Viewed(ctx, ref); err == nil {
			for _, p := range remote.Viewed {
				viewed[p] = true
			}
			for _, p := range remote.Changed {
				changed[p] = true
			}
		}
	}
	out := &core.ViewedFiles{Viewed: []string{}, Changed: []string{}}
	for _, f := range d.Files {
		if viewed[f.Path] {
			out.Viewed = append(out.Viewed, f.Path)
		} else if changed[f.Path] {
			out.Changed = append(out.Changed, f.Path)
		}
	}
	return out
}

// SetViewed stores the mark locally first, so it survives when GitHub cannot be reached.
func (a *App) SetViewed(ctx context.Context, ref core.PRRef, prID, path, sha string, viewed bool) error {
	if err := a.Store.SetViewed(ref, path, sha, viewed); err != nil || a.ReadOnly {
		return err
	}
	gh, err := a.github(ref.Host)
	if err != nil {
		return err
	}
	return gh.MarkViewed(ctx, prID, path, viewed)
}
