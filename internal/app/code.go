package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
)

func (a *App) workspace(ctx context.Context, ref core.PRRef) (codeintel.Workspace, error) {
	pr, err := a.knownPull(ctx, ref)
	if err != nil {
		return codeintel.Workspace{}, err
	}
	repo, err := a.repo(ref.RepoRef)
	if err != nil {
		return codeintel.Workspace{}, err
	}
	ws := codeintel.Workspace{Repo: ref.RepoRef, SHA: pr.HeadSHA, Source: repo}
	if d := a.cachedDiff(diffKey(ref, pr)); d != nil {
		for _, f := range d.Files {
			if f.Status != core.FileStatusRemoved {
				ws.Focus = append(ws.Focus, f.Path)
			}
		}
	}
	return ws, nil
}

// warm mirrors the commits and changed files of a pull request.
func (a *App) warm(ctx context.Context, ref core.PRRef) (struct{}, error) {
	return a.warms.do(ctx, ref.Key(), func(ctx context.Context) (struct{}, error) {
		// Diffing downloads all changed files in one batch.
		_, err := a.RangeDiff(ctx, ref, "", "", false)
		return struct{}{}, err
	})
}

// PrepareCode loads everything needed for navigation in the background and
// reports progress as events.
func (a *App) PrepareCode(ref core.PRRef) {
	a.tasks.start(func(ctx context.Context) {
		ws, err := a.workspace(ctx, ref)
		if err != nil {
			return
		}
		status := core.RepoStatus{Repo: ref.RepoRef.Key(), SHA: ws.SHA, State: "mirrored"}
		if !a.Code.Fallback().Ready(ws, "") {
			a.Events.RepoStatus(core.RepoStatus{Repo: status.Repo, SHA: ws.SHA, State: "fetching"})
		}
		if _, err := a.warm(ctx, ref); err != nil {
			status.State, status.Error = "failed", err.Error()
			a.Events.RepoStatus(status)
			return
		}
		a.Events.RepoStatus(status)
		a.Code.Prepare(ws)
		if a.Code.Fallback().Ready(ws, "") {
			status.State = "ready"
			a.Events.RepoStatus(status)
		}
	})
}

func (a *App) ServerStatus(ctx context.Context, ref core.PRRef) ([]core.ServerStatus, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return nil, err
	}
	return a.Servers.Status(ws), nil
}

func (a *App) Definition(ctx context.Context, ref core.PRRef, q core.CodeQuery) (core.CodeAnswer, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	return a.Code.Definition(ctx, ws, q)
}

func (a *App) References(ctx context.Context, ref core.PRRef, q core.CodeQuery) (core.CodeAnswer, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	return a.Code.References(ctx, ws, q)
}

func (a *App) Hover(ctx context.Context, ref core.PRRef, q core.CodeQuery) (core.Hover, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return core.Hover{}, err
	}
	return a.Code.Hover(ctx, ws, q)
}

func (a *App) Symbols(ctx context.Context, ref core.PRRef, query string) ([]core.Symbol, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return nil, err
	}
	return a.Searcher.Symbols(ctx, ws, query, 100)
}

func (a *App) SearchCode(ctx context.Context, ref core.PRRef, text string) (core.CodeAnswer, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	found, err := a.Searcher.SearchText(ctx, ws, text)
	return core.CodeAnswer{Provider: "index", Locations: found}, err
}

func (a *App) Paths(ctx context.Context, ref core.PRRef) ([]string, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return nil, err
	}
	tree, err := ws.Source.Tree(ctx, ws.SHA)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(tree))
	for i, e := range tree {
		out[i] = e.Path
	}
	return out, nil
}

// File returns a file at a commit, or at the head when sha is empty.
func (a *App) File(ctx context.Context, ref core.PRRef, sha, path string) (*core.FileText, error) {
	ws, err := a.workspace(ctx, ref)
	if err != nil {
		return nil, err
	}
	if sha == "" {
		sha = ws.SHA
	}
	text, err := a.text(ctx, ref.RepoRef, sha, path)
	if err != nil {
		return nil, err
	}
	return &core.FileText{Path: path, SHA: sha, Text: text, Tokens: a.Highlighter.Cached(sha+":"+path, path, text)}, nil
}

func (a *App) text(ctx context.Context, ref core.RepoRef, sha, path string) (string, error) {
	repo, err := a.repo(ref)
	if err != nil {
		return "", err
	}
	data, err := repo.File(ctx, sha, path)
	if err != nil {
		return "", err
	}
	if strings.IndexByte(string(data[:min(len(data), 8000)]), 0) >= 0 {
		return "", fmt.Errorf("%w: %s is a binary file", ErrInvalid, path)
	}
	return string(data), nil
}

// Tokens colors the lines of one file of a diff.
func (a *App) Tokens(ctx context.Context, ref core.PRRef, diffID, path string) (*core.DiffTokens, error) {
	d := a.diffs.get(diffID)
	if d == nil {
		return nil, fmt.Errorf("%w: the diff is no longer open", ErrInvalid)
	}
	for i := range d.Files {
		if d.Files[i].Path == path {
			return a.fileTokens(ctx, ref, d, &d.Files[i]), nil
		}
	}
	return nil, fmt.Errorf("%w: %s is not part of this diff", ErrInvalid, path)
}

func (a *App) fileTokens(ctx context.Context, ref core.PRRef, d *core.Diff, f *core.DiffFile) *core.DiffTokens {
	out := &core.DiffTokens{Old: map[int][]int{}, New: map[int][]int{}}
	from, mirrored := a.mirroredBase(ref, d)
	if mirrored {
		oldText, oldErr := "", error(nil)
		if f.Status != core.FileStatusAdded {
			oldText, oldErr = a.text(ctx, ref.RepoRef, from, f.OldPath)
		}
		newText, newErr := "", error(nil)
		if f.Status != core.FileStatusRemoved {
			newText, newErr = a.text(ctx, ref.RepoRef, d.To, f.Path)
		}
		if oldErr == nil && newErr == nil {
			out.Exact = true
			oldTokens := a.Highlighter.Cached(from+":"+f.OldPath, f.OldPath, oldText)
			newTokens := a.Highlighter.Cached(d.To+":"+f.Path, f.Path, newText)
			for _, h := range f.Hunks {
				pick(out.Old, oldTokens, h.OldStart, h.OldLines)
				pick(out.New, newTokens, h.NewStart, h.NewLines)
			}
			return out
		}
	}
	for i, h := range f.Hunks {
		var oldLines, newLines []string
		for _, l := range h.Lines {
			if l[0] != '+' {
				oldLines = append(oldLines, l[1:])
			}
			if l[0] != '-' {
				newLines = append(newLines, l[1:])
			}
		}
		key := fmt.Sprintf("%s:%s:%d:", d.ID, f.Path, i)
		place(out.Old, a.Highlighter.Cached(key+"old", f.OldPath, strings.Join(oldLines, "\n")), h.OldStart)
		place(out.New, a.Highlighter.Cached(key+"new", f.Path, strings.Join(newLines, "\n")), h.NewStart)
	}
	return out
}

// mirroredBase returns the commit of the old side if the mirror already has the diff.
func (a *App) mirroredBase(ref core.PRRef, d *core.Diff) (string, bool) {
	if strings.HasPrefix(d.ID, "range/") {
		return d.From, true
	}
	var sha string
	if !a.Store.CacheGet("mergebase/"+ref.RepoRef.Key()+"/"+d.From+"/"+d.To, &sha) {
		return "", false
	}
	return sha, a.diffs.get(fmt.Sprintf("range/%s/%s/%s/false", ref.Key(), sha, d.To)) != nil
}

func pick(out map[int][]int, tokens core.Tokens, start, count int) {
	for n := start; n < start+count && n >= 1 && n <= len(tokens); n++ {
		out[n] = tokens[n-1]
	}
}

func place(out map[int][]int, tokens core.Tokens, start int) {
	for i, t := range tokens {
		out[start+i] = t
	}
}
