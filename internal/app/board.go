package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	prefetchPulls   = 24
	prefetchMirrors = 6
	prefetchWorkers = 4
	prefetchTimeout = 3 * time.Minute
	firstRefresh    = 30 * time.Second
	refreshEvery    = 5 * time.Minute
)

func (a *App) CachedBoard(host string) *core.Board {
	var board core.Board
	if !a.Store.CacheGet("board/"+host, &board) {
		return nil
	}
	return &board
}

func (a *App) Board(ctx context.Context, host string) (*core.Board, error) {
	gh, err := a.github(host)
	if err != nil {
		return nil, err
	}
	board, err := gh.Board(ctx, a.Store.Settings().Columns)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(board.Columns, func(c core.ColumnItems) bool { return c.Problem != "" }) {
		a.keep(board)
		a.Events.Publish(core.Event{Type: core.EventTypeBoard})
	}
	a.tasks.start(func(ctx context.Context) { a.prefetch(ctx, board) })
	return board, nil
}

// keep replaces the cached board and tells what is new since then.
func (a *App) keep(board *core.Board) {
	a.boards.Lock()
	old := a.CachedBoard(board.Host)
	a.Store.CachePut("board/"+board.Host, board)
	a.boards.Unlock()
	if old == nil || a.OnNews == nil || !a.Store.Settings().Notifications {
		return
	}
	at := slices.IndexFunc(a.Hosts, func(h Host) bool { return h.Info.Name == board.Host })
	if news := board.NewsSince(old, a.Hosts[at].Info.User); len(news.Asked)+len(news.Pushed) > 0 {
		a.tasks.start(func(context.Context) { a.OnNews(news) })
	}
}

// KeepBoardsFresh loads all boards now and then, for as long as ctx lasts.
func (a *App) KeepBoardsFresh(ctx context.Context) {
	wait := time.After(firstRefresh)
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait:
		}
		for _, h := range a.Hosts {
			// The next round tries again, for example after the computer was offline.
			_, _ = a.Board(ctx, h.Info.Name)
		}
		wait = time.After(refreshEvery)
	}
}

// ToReview counts the pull requests that wait for a review. It is false when the
// user has deleted that column, or when no board has loaded yet.
func (a *App) ToReview() (int, bool) {
	count, known := 0, false
	for _, h := range a.Hosts {
		board := a.CachedBoard(h.Info.Name)
		if board == nil {
			continue
		}
		at := slices.IndexFunc(board.Columns, func(c core.ColumnItems) bool { return c.ID == core.ToReviewColumn })
		if at >= 0 {
			count += len(board.Shown()[at])
			known = true
		}
	}
	return count, known
}

func (a *App) Search(ctx context.Context, host, query string) ([]core.PRSummary, error) {
	gh, err := a.github(host)
	if err != nil {
		return nil, err
	}
	board, err := gh.Board(ctx, []core.Column{{Query: query}})
	if err != nil {
		return nil, err
	}
	return board.Columns[0].Found, nil
}

func (a *App) FollowedRepos(ctx context.Context, host string) ([]core.FollowedRepo, error) {
	gh, err := a.github(host)
	if err != nil {
		return nil, err
	}
	added := []core.RepoRef{}
	for _, key := range a.Store.Settings().FollowedRepos {
		if parts := strings.Split(key, "/"); len(parts) == 3 && parts[0] == host {
			added = append(added, core.RepoRef{Host: host, Owner: parts[1], Repo: parts[2]})
		}
	}
	return gh.FollowedRepos(ctx, added)
}

// prefetch downloads the pull requests the user will probably open next.
func (a *App) prefetch(ctx context.Context, board *core.Board) {
	ctx, cancel := context.WithTimeout(ctx, prefetchTimeout)
	defer cancel()
	jobs := make(chan core.PRSummary)
	var wg sync.WaitGroup
	for range prefetchWorkers {
		wg.Go(func() {
			for pr := range jobs {
				a.prefetchPull(ctx, pr)
			}
		})
	}
	seen := map[string]bool{}
	shown := board.Shown()
	for _, items := range shown {
		for _, pr := range items {
			if pr.State == core.PRStateOpen && len(seen) < prefetchPulls && !seen[pr.Key()] {
				seen[pr.Key()] = true
				jobs <- pr
			}
		}
	}
	close(jobs)
	wg.Wait()
	if len(shown) == 0 {
		return
	}
	first := shown[0]
	for _, pr := range first[:min(len(first), prefetchMirrors)] {
		if ctx.Err() != nil {
			return
		}
		_, _ = a.warm(ctx, pr.PRRef)
	}
}

// prefetchPull skips pull requests that did not change since the last time.
func (a *App) prefetchPull(ctx context.Context, pr core.PRSummary) {
	if b := a.Cached(pr.PRRef); b != nil && b.Diff != nil && b.Conversation != nil && b.Pull.UpdatedAt.Equal(pr.UpdatedAt) && b.Pull.HeadSHA == pr.HeadSHA {
		return
	}
	var wg sync.WaitGroup
	wg.Go(func() { _, _ = a.Diff(ctx, pr.PRRef) })
	wg.Go(func() { _, _ = a.Conversation(ctx, pr.PRRef) })
	wg.Wait()
}
