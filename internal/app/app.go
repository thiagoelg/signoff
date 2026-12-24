// Package app holds the use cases. It depends on GitHub, git, storage and code
// navigation only through the interfaces in this file, and the HTTP and MCP
// layers depend on it.
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
)

const expireEvery = 24 * time.Hour

type GitHub interface {
	Board(ctx context.Context, columns []core.Column) (*core.Board, error)
	Avatar(ctx context.Context, address string) ([]byte, error)
	FollowedRepos(ctx context.Context, added []core.RepoRef) ([]core.FollowedRepo, error)
	PullRequest(ctx context.Context, ref core.PRRef) (*core.PullRequest, error)
	Conversation(ctx context.Context, ref core.PRRef) (*core.Conversation, error)
	Files(ctx context.Context, ref core.PRRef, count func() (int, error)) ([]core.DiffFile, error)
	MergeBase(ctx context.Context, ref core.RepoRef, base, head string) (string, error)
	Viewed(ctx context.Context, ref core.PRRef) (*core.ViewedFiles, error)
	RenderMarkdown(ctx context.Context, text, repo string) (string, error)

	SubmitReview(ctx context.Context, ref core.PRRef, s core.Submission) ([]string, error)
	CommentNow(ctx context.Context, ref core.PRRef, sha string, d core.Draft) error
	Reply(ctx context.Context, ref core.PRRef, commentID int64, body string) error
	CommentOnPR(ctx context.Context, ref core.PRRef, body string) error
	EditComment(ctx context.Context, ref core.PRRef, commentID int64, onCode bool, body string) error
	DeleteComment(ctx context.Context, ref core.PRRef, commentID int64, onCode bool) error
	ResolveThread(ctx context.Context, threadID string, resolved bool) error
	MarkViewed(ctx context.Context, prID, path string, viewed bool) error
	Merge(ctx context.Context, ref core.PRRef, method, sha string) error
	SetOpen(ctx context.Context, ref core.PRRef, open bool) error
	SetDraft(ctx context.Context, prID string, draft bool) error
}

type Repo interface {
	codeintel.Source
	Ensure(ctx context.Context, shas ...string) error
	Diff(ctx context.Context, from, to string, ignoreWhitespace bool) ([]core.DiffFile, error)
	File(ctx context.Context, sha, path string) ([]byte, error)
	// MarkUsed keeps the local copy from expiring. It returns false when the copy
	// is already gone, and then the repository has to be opened again.
	MarkUsed() bool
}

type Store interface {
	CacheGet(key string, out any) bool
	CachePut(key string, value any)
	Settings() core.Settings
	SaveSettings(core.Settings) error
	Drafts(ref core.PRRef) (core.ReviewDraft, error)
	UpdateDrafts(ref core.PRRef, change func(*core.ReviewDraft) error) (core.ReviewDraft, error)
	Viewed(ref core.PRRef) map[string]string
	SetViewed(ref core.PRRef, path, sha string, viewed bool) error
}

type Highlighter interface {
	Cached(key, file, text string) core.Tokens
}

type CodeIndex interface {
	// Prepare starts to read a revision in the background and returns quickly.
	Prepare(ws codeintel.Workspace)
	Ready(ws codeintel.Workspace) bool
	// Forget drops what was read from a local copy that no longer exists.
	Forget(ref core.RepoRef)
	Definition(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) (core.CodeAnswer, error)
	References(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) (core.CodeAnswer, error)
	Hover(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) (core.Hover, error)
	Symbols(ctx context.Context, ws codeintel.Workspace, query string, limit int) ([]core.Symbol, error)
	SearchText(ctx context.Context, ws codeintel.Workspace, text string) (core.CodeAnswer, error)
}

type Host struct {
	Info     core.HostInfo
	GitHub   GitHub
	OpenRepo func(core.RepoRef) (Repo, error)
}

type Deps struct {
	// FindHosts lists the hosts that the user is logged in to.
	FindHosts func() ([]Host, error)
	// ExpireRepos deletes the local copies of repositories that were not used for a while.
	ExpireRepos func(context.Context)
	Setup       Setup
	Store       Store
	Highlighter Highlighter
	Code        CodeIndex
	Events      *Events
	ReadOnly    bool
	Demo        bool
	Version     string
}

type App struct {
	Deps
	tasks    *tasks
	pulls    flights[*core.PullRequest]
	warms    flights[struct{}]
	pictures flights[[]byte]
	diffs    diffCache

	// OnNews hears what is new on a board, unless the user has turned that off. Set it before the first use.
	OnNews func(core.News)

	// boards is held while a new board replaces the cached one.
	boards sync.Mutex

	mu    sync.Mutex
	hosts []Host
	repos map[string]Repo
}

func New(d Deps) *App {
	t := newTasks()
	a := &App{
		Deps: d, repos: map[string]Repo{}, tasks: t,
		pulls: flights[*core.PullRequest]{tasks: t}, warms: flights[struct{}]{tasks: t}, pictures: flights[[]byte]{tasks: t},
	}
	a.tasks.start(a.expireRepos)
	return a
}

// expireRepos runs again now and then, because Signoff can stay in the tray for weeks.
func (a *App) expireRepos(ctx context.Context) {
	for {
		a.ExpireRepos(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(expireEvery):
		}
	}
}

// Close stops the work in the background and waits for it, so that nothing writes to the disk afterwards.
func (a *App) Close() { a.tasks.close() }

var ErrInvalid = errors.New("invalid request")

func (a *App) github(host string) (GitHub, error) {
	h, err := a.host(host)
	return h.GitHub, err
}

func (a *App) host(name string) (Host, error) {
	hosts := a.connected()
	at := slices.IndexFunc(hosts, func(h Host) bool { return h.Info.Name == name })
	if at < 0 {
		return Host{}, fmt.Errorf("%w: gh is not logged in to %s; run: gh auth login --hostname %s", ErrInvalid, name, name)
	}
	return hosts[at], nil
}

func (a *App) connected() []Host {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hosts
}

func (a *App) repo(ref core.RepoRef) (Repo, error) {
	host, err := a.host(ref.Host)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.repos[ref.Key()]; ok {
		if r.MarkUsed() {
			return r, nil
		}
		a.Code.Forget(ref)
	}
	r, err := host.OpenRepo(ref)
	if err != nil {
		return nil, err
	}
	a.repos[ref.Key()] = r
	return r, nil
}

func (a *App) Boot() core.Boot {
	if len(a.connected()) == 0 {
		// The user may have logged in with gh in the meantime.
		_ = a.Connect()
	}
	b := core.Boot{Hosts: []core.HostInfo{}, Settings: a.Store.Settings(), DefaultColumns: core.DefaultColumns(), ReadOnly: a.ReadOnly, Demo: a.Demo, Version: a.Version}
	b.NeedsSetup = !a.Demo && !a.Setup.State().Complete()
	for _, h := range a.connected() {
		b.Hosts = append(b.Hosts, h.Info)
	}
	return b
}

func (a *App) SaveSettings(s core.Settings) error { return a.Store.SaveSettings(s) }
