package github

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/diff"
)

const maxWatchedPages = 5

const (
	filesPerPage = 100
	// GitHub's file list stops here, however many files the pull request has.
	MaxListedFiles = 3000
)

type gqlActor struct {
	Typename  string `json:"__typename"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

func (a *gqlActor) actor() core.Actor {
	if a == nil {
		return core.Actor{Login: "ghost"}
	}
	return core.Actor{Login: a.Login, Avatar: a.AvatarURL}
}

type gqlSummary struct {
	Number         int        `json:"number"`
	Title          string     `json:"title"`
	URL            string     `json:"url"`
	State          string     `json:"state"`
	IsDraft        bool       `json:"isDraft"`
	Additions      int        `json:"additions"`
	Deletions      int        `json:"deletions"`
	ChangedFiles   int        `json:"changedFiles"`
	ReviewDecision string     `json:"reviewDecision"`
	BaseRefName    string     `json:"baseRefName"`
	HeadRefName    string     `json:"headRefName"`
	HeadRefOid     string     `json:"headRefOid"`
	MergedAt       *time.Time `json:"mergedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	Author         *gqlActor  `json:"author"`
	Repository     struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
	Labels struct {
		Nodes []core.Label `json:"nodes"`
	} `json:"labels"`
	Comments struct {
		TotalCount int `json:"totalCount"`
	} `json:"comments"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				Rollup *gqlRollup `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	ViewerLatestReview *struct {
		State  string `json:"state"`
		Commit *struct {
			Oid string `json:"oid"`
		} `json:"commit"`
	} `json:"viewerLatestReview"`
}

type gqlRollup struct {
	State    string `json:"state"`
	Contexts struct {
		Nodes []struct {
			Typename    string `json:"__typename"`
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			DetailsURL  string `json:"detailsUrl"`
			Title       string `json:"title"`
			Context     string `json:"context"`
			State       string `json:"state"`
			TargetURL   string `json:"targetUrl"`
			Description string `json:"description"`
		} `json:"nodes"`
	} `json:"contexts"`
}

func (r *gqlRollup) state() string {
	if r == nil {
		return ""
	}
	return r.State
}

func (s *gqlSummary) summary(host string) core.PRSummary {
	out := core.PRSummary{
		PRRef: core.PRRef{RepoRef: core.RepoRef{Host: host, Owner: s.Repository.Owner.Login, Repo: s.Repository.Name}, Number: s.Number},
		Title: s.Title, URL: s.URL, Author: s.Author.actor(), State: core.PRState(s.State), Draft: s.IsDraft,
		Additions: s.Additions, Deletions: s.Deletions, ChangedFiles: s.ChangedFiles, Comments: s.Comments.TotalCount,
		ReviewDecision: s.ReviewDecision, BaseRef: s.BaseRefName, HeadRef: s.HeadRefName, HeadSHA: s.HeadRefOid,
		Labels: append([]core.Label{}, s.Labels.Nodes...), CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, MergedAt: s.MergedAt,
	}
	if n := s.Commits.Nodes; len(n) > 0 {
		out.CheckState = n[0].Commit.Rollup.state()
	}
	if r := s.ViewerLatestReview; r != nil {
		out.MyReview = r.State
		out.ChangedSinceMyReview = r.State != "PENDING" && r.Commit != nil && r.Commit.Oid != s.HeadRefOid
	}
	return out
}

// GitHub needs up to ten seconds for all fields of 50 merged pull requests, and then gives up.
var onlyOpen = regexp.MustCompile(`(^|\s)(is|state):open(\s|$)`)

// Board fills all columns at the same time. A column that fails does not affect the others.
func (c *Client) Board(ctx context.Context, columns []core.Column) (*core.Board, error) {
	board := &core.Board{Host: c.Host.Name, Columns: make([]core.ColumnItems, len(columns))}
	errs := make([]error, len(columns))
	onThisHost := func(card core.Card) bool { return card.Host == c.Host.Name }
	requests := 0
	var wg sync.WaitGroup
	for i, col := range columns {
		board.Columns[i] = core.ColumnItems{ID: col.ID, Title: col.Title, Order: col.Order, Found: []core.PRSummary{}, Placed: []core.PRSummary{}}
		if col.Query != "" || slices.ContainsFunc(col.Cards, onThisHost) {
			requests++
			wg.Go(func() { errs[i] = c.fill(ctx, &board.Columns[i], col) })
		}
	}
	wg.Wait()
	failures := slices.DeleteFunc(slices.Clone(errs), func(err error) bool { return err == nil })
	if len(failures) > 0 && len(failures) == requests {
		return nil, failures[0]
	}
	for i, err := range errs {
		if err != nil {
			board.Columns[i].Problem = err.Error()
		}
	}
	return board, nil
}

var relativeDate = regexp.MustCompile(`@today(?:-(\d+)d)?`)

// withDates replaces relative dates, which the search API does not understand.
func withDates(query string, now time.Time) string {
	return relativeDate.ReplaceAllStringFunc(query, func(match string) string {
		days, _ := strconv.Atoi(relativeDate.FindStringSubmatch(match)[1])
		return now.UTC().AddDate(0, 0, -days).Format(time.DateOnly)
	})
}

func (c *Client) fill(ctx context.Context, items *core.ColumnItems, col core.Column) error {
	var params, body strings.Builder
	vars := map[string]any{}
	partial := !onlyOpen.MatchString(col.Query)
	if col.Query != "" {
		fields := "...Summary"
		if partial {
			fields = "... on PullRequest {" + basicFields + "}"
		}
		params.WriteString("$q: String!, ")
		body.WriteString("found: search(type: ISSUE, first: 50, query: $q) { issueCount nodes { " + fields + " } }\n")
		vars["q"] = "is:pr " + withDates(col.Query, time.Now())
	}
	usesSummary := col.Query != "" && !partial
	for i, ref := range col.Cards {
		if ref.Host == c.Host.Name {
			fmt.Fprintf(&params, "$o%d: String!, $r%d: String!, $n%d: Int!, ", i, i, i)
			fmt.Fprintf(&body, "c%d: repository(owner: $o%d, name: $r%d) { pullRequest(number: $n%d) { ...Summary } }\n", i, i, i, i)
			vars[fmt.Sprintf("o%d", i)], vars[fmt.Sprintf("r%d", i)], vars[fmt.Sprintf("n%d", i)] = ref.Owner, ref.Repo, ref.Number
			usesSummary = true
		}
	}
	query := "query Board(" + strings.TrimSuffix(params.String(), ", ") + ") {\n" + body.String() + "}"
	if usesSummary {
		query += summaryFields
	}
	var raw map[string]struct {
		IssueCount  int           `json:"issueCount"`
		Nodes       []*gqlSummary `json:"nodes"`
		PullRequest *gqlSummary   `json:"pullRequest"`
	}
	if err := c.Query(ctx, query, vars, &raw); err != nil {
		return err
	}
	items.FoundTotal = raw["found"].IssueCount
	for _, n := range raw["found"].Nodes {
		if n != nil && n.Number > 0 {
			pr := n.summary(c.Host.Name)
			pr.Partial = partial
			items.Found = append(items.Found, pr)
		}
	}
	for i := range col.Cards {
		if n := raw[fmt.Sprintf("c%d", i)].PullRequest; n != nil {
			items.Placed = append(items.Placed, n.summary(c.Host.Name))
		}
	}
	return nil
}

type gqlRepo struct {
	Name  string `json:"name"`
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	IsArchived   bool `json:"isArchived"`
	PullRequests struct {
		TotalCount int `json:"totalCount"`
	} `json:"pullRequests"`
}

func (r *gqlRepo) followed(host string, added bool) core.FollowedRepo {
	return core.FollowedRepo{RepoRef: core.RepoRef{Host: host, Owner: r.Owner.Login, Repo: r.Name}, OpenPulls: r.PullRequests.TotalCount, Added: added}
}

// FollowedRepos lists the repositories the user watches, latest push first,
// after the added ones. It leaves out what is archived or cannot be found.
func (c *Client) FollowedRepos(ctx context.Context, added []core.RepoRef) ([]core.FollowedRepo, error) {
	const fields = `{ name owner { login } isArchived pullRequests(states: OPEN) { totalCount } }`
	repos := []core.FollowedRepo{}
	seen := map[string]bool{}
	add := func(r *gqlRepo, isAdded bool) {
		if r == nil || r.IsArchived {
			return
		}
		repo := r.followed(c.Host.Name, isAdded)
		if key := strings.ToLower(repo.Key()); !seen[key] {
			seen[key] = true
			repos = append(repos, repo)
		}
	}
	if len(added) > 0 {
		var params, body strings.Builder
		vars := map[string]any{}
		for i, ref := range added {
			fmt.Fprintf(&params, "$o%d: String!, $r%d: String!, ", i, i)
			fmt.Fprintf(&body, "a%d: repository(owner: $o%d, name: $r%d) %s\n", i, i, i, fields)
			vars[fmt.Sprintf("o%d", i)], vars[fmt.Sprintf("r%d", i)] = ref.Owner, ref.Repo
		}
		var raw map[string]*gqlRepo
		if err := c.Query(ctx, "query AddedRepos("+strings.TrimSuffix(params.String(), ", ")+") {\n"+body.String()+"}", vars, &raw); err != nil {
			return nil, err
		}
		for i := range added {
			add(raw[fmt.Sprintf("a%d", i)], true)
		}
	}
	var after any
	for range maxWatchedPages {
		var res struct {
			Viewer struct {
				Watching struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []*gqlRepo `json:"nodes"`
				} `json:"watching"`
			} `json:"viewer"`
		}
		query := "query Watching($after: String) { viewer { watching(first: 100, after: $after, orderBy: {field: PUSHED_AT, direction: DESC}) { pageInfo { hasNextPage endCursor } nodes " + fields + " } } }"
		if err := c.Query(ctx, query, map[string]any{"after": after}, &res); err != nil {
			return nil, err
		}
		for _, r := range res.Viewer.Watching.Nodes {
			add(r, false)
		}
		if !res.Viewer.Watching.PageInfo.HasNextPage {
			break
		}
		after = res.Viewer.Watching.PageInfo.EndCursor
	}
	return repos, nil
}

func refVars(ref core.PRRef) map[string]any {
	return map[string]any{"owner": ref.Owner, "repo": ref.Repo, "number": ref.Number}
}

func notFound(ref core.PRRef) error {
	return &APIError{Status: 404, Message: fmt.Sprintf("%s/%s#%d was not found on %s, or this login cannot see it", ref.Owner, ref.Repo, ref.Number, ref.Host)}
}

func (c *Client) PullRequest(ctx context.Context, ref core.PRRef) (*core.PullRequest, error) {
	var res struct {
		Viewer     gqlActor `json:"viewer"`
		Repository *struct {
			MergeCommitAllowed bool `json:"mergeCommitAllowed"`
			SquashMergeAllowed bool `json:"squashMergeAllowed"`
			RebaseMergeAllowed bool `json:"rebaseMergeAllowed"`
			PullRequest        *struct {
				gqlSummary
				ID               string `json:"id"`
				Body             string `json:"body"`
				BodyHTML         string `json:"bodyHTML"`
				BaseRefOid       string `json:"baseRefOid"`
				Mergeable        string `json:"mergeable"`
				MergeStateStatus string `json:"mergeStateStatus"`
				ViewerDidAuthor  bool   `json:"viewerDidAuthor"`
				ViewerCanUpdate  bool   `json:"viewerCanUpdate"`
				ReviewRequests   struct {
					Nodes []struct {
						Reviewer  *gqlActor `json:"requestedReviewer"`
						CodeOwner bool      `json:"asCodeOwner"`
					} `json:"nodes"`
				} `json:"reviewRequests"`
				LatestReviews struct {
					Nodes []struct {
						State  string     `json:"state"`
						Author *gqlActor  `json:"author"`
						At     *time.Time `json:"submittedAt"`
						Commit *struct {
							Oid string `json:"oid"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"latestReviews"`
				History struct {
					Nodes []struct {
						Commit gqlCommit `json:"commit"`
					} `json:"nodes"`
				} `json:"history"`
				Checks struct {
					Nodes []struct {
						Commit struct {
							Rollup *gqlRollup `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"checks"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	var rules *core.MergeRules
	allowed := func(string) bool { return true }
	var wg sync.WaitGroup
	wg.Go(func() {
		// Older versions of GitHub Enterprise do not know all of these fields.
		if r, a, err := c.mergeRules(ctx, ref); err == nil {
			rules, allowed = r, a
		}
	})
	err := c.Query(ctx, pullQuery, refVars(ref), &res)
	wg.Wait()
	if err != nil {
		return nil, err
	}
	if res.Repository == nil || res.Repository.PullRequest == nil {
		return nil, notFound(ref)
	}
	p := res.Repository.PullRequest
	pr := &core.PullRequest{
		PRSummary: p.summary(ref.Host), ID: p.ID, Viewer: res.Viewer.Login, ViewerIsOwner: p.ViewerDidAuthor, ViewerCanEdit: p.ViewerCanUpdate,
		Body: p.Body, BodyHTML: p.BodyHTML, BaseSHA: p.BaseRefOid, Mergeable: p.Mergeable, MergeState: p.MergeStateStatus,
		MergeMethods: []string{}, Rules: rules, Reviewers: []core.Reviewer{}, Checks: []core.Check{}, Commits: []core.Commit{},
	}
	for _, m := range []struct {
		name    string
		allowed bool
	}{{"squash", res.Repository.SquashMergeAllowed}, {"merge", res.Repository.MergeCommitAllowed}, {"rebase", res.Repository.RebaseMergeAllowed}} {
		if m.allowed && allowed(m.name) {
			pr.MergeMethods = append(pr.MergeMethods, m.name)
		}
	}
	requested := map[string]bool{}
	for _, n := range p.ReviewRequests.Nodes {
		if n.Reviewer == nil {
			continue
		}
		r := core.Reviewer{Actor: n.Reviewer.actor(), State: "REQUESTED", Team: n.Reviewer.Typename == "Team", CodeOwner: n.CodeOwner}
		if r.Team {
			r.Login = n.Reviewer.Name
		}
		requested[r.Login] = true
		pr.Reviewers = append(pr.Reviewers, r)
	}
	for _, n := range p.LatestReviews.Nodes {
		if a := n.Author.actor(); !requested[a.Login] && n.State != "PENDING" {
			r := core.Reviewer{Actor: a, State: n.State, At: n.At}
			if n.Commit != nil {
				r.SHA = n.Commit.Oid
			}
			pr.Reviewers = append(pr.Reviewers, r)
		}
	}
	for _, n := range p.History.Nodes {
		pr.Commits = append(pr.Commits, n.Commit.commit())
	}
	for _, n := range p.Checks.Nodes {
		pr.Checks = append(pr.Checks, n.Commit.Rollup.checks()...)
	}
	if r := p.ViewerLatestReview; r != nil && r.Commit != nil && r.State != "PENDING" {
		pr.LastReviewedSHA = r.Commit.Oid
	}
	return pr, nil
}

type gqlCommit struct {
	Oid             string    `json:"oid"`
	MessageHeadline string    `json:"messageHeadline"`
	MessageBody     string    `json:"messageBody"`
	CommittedDate   time.Time `json:"committedDate"`
	Author          struct {
		Name      string    `json:"name"`
		AvatarURL string    `json:"avatarUrl"`
		User      *gqlActor `json:"user"`
	} `json:"author"`
	Parents struct {
		Nodes []struct {
			Oid string `json:"oid"`
		} `json:"nodes"`
	} `json:"parents"`
	Rollup *gqlRollup `json:"statusCheckRollup"`
}

func (c gqlCommit) commit() core.Commit {
	out := core.Commit{SHA: c.Oid, Headline: c.MessageHeadline, Body: c.MessageBody, Date: c.CommittedDate, CheckState: c.Rollup.state(),
		Author: core.Actor{Login: c.Author.Name, Avatar: c.Author.AvatarURL}}
	if c.Author.User != nil {
		out.Author.Login = c.Author.User.Login
	}
	if len(c.Parents.Nodes) > 0 {
		out.Parent = c.Parents.Nodes[0].Oid
	}
	return out
}

func (r *gqlRollup) checks() []core.Check {
	if r == nil {
		return nil
	}
	var out []core.Check
	for _, n := range r.Contexts.Nodes {
		if n.Typename == "StatusContext" {
			out = append(out, core.Check{Name: n.Context, State: n.State, URL: n.TargetURL, Description: n.Description})
			continue
		}
		state := n.Conclusion
		if state == "" {
			state = "PENDING"
		}
		out = append(out, core.Check{Name: n.Name, State: state, URL: n.DetailsURL, Description: n.Title})
	}
	return out
}

type gqlComment struct {
	ID              string    `json:"id"`
	DatabaseID      int64     `json:"databaseId"`
	Body            string    `json:"body"`
	BodyHTML        string    `json:"bodyHTML"`
	CreatedAt       time.Time `json:"createdAt"`
	URL             string    `json:"url"`
	ViewerDidAuthor bool      `json:"viewerDidAuthor"`
	Author          *gqlActor `json:"author"`
	State           string    `json:"state"`
	DiffHunk        string    `json:"diffHunk"`
	Review          *struct {
		ID string `json:"id"`
	} `json:"pullRequestReview"`
	Commit *struct {
		Oid string `json:"oid"`
	} `json:"commit"`
}

func (c gqlComment) comment() core.Comment {
	return core.Comment{ID: c.ID, RESTID: c.DatabaseID, Author: c.Author.actor(), Body: c.Body, BodyHTML: c.BodyHTML, CreatedAt: c.CreatedAt, URL: c.URL, Mine: c.ViewerDidAuthor, Pending: c.State == "PENDING"}
}

type gqlPage struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type gqlThread struct {
	ID               string    `json:"id"`
	Path             string    `json:"path"`
	Line             int       `json:"line"`
	StartLine        int       `json:"startLine"`
	OriginalLine     int       `json:"originalLine"`
	DiffSide         core.Side `json:"diffSide"`
	StartDiffSide    core.Side `json:"startDiffSide"`
	SubjectType      string    `json:"subjectType"`
	IsResolved       bool      `json:"isResolved"`
	IsOutdated       bool      `json:"isOutdated"`
	ViewerCanResolve bool      `json:"viewerCanResolve"`
	Comments         struct {
		Nodes []gqlComment `json:"nodes"`
	} `json:"comments"`
}

func (t gqlThread) thread() core.Thread {
	out := core.Thread{ID: t.ID, Path: t.Path, Line: t.Line, StartLine: t.StartLine, OriginalLine: t.OriginalLine, Side: t.DiffSide, StartSide: t.StartDiffSide,
		FileLevel: t.SubjectType == "FILE", Resolved: t.IsResolved, Outdated: t.IsOutdated, CanResolve: t.ViewerCanResolve || t.IsResolved, Comments: []core.Comment{}}
	for _, c := range t.Comments.Nodes {
		out.Comments = append(out.Comments, c.comment())
	}
	if len(t.Comments.Nodes) > 0 {
		first := t.Comments.Nodes[0]
		out.DiffHunk = first.DiffHunk
		if first.Review != nil {
			out.ReviewID = first.Review.ID
		}
	}
	return out
}

func (c *Client) Conversation(ctx context.Context, ref core.PRRef) (*core.Conversation, error) {
	out := &core.Conversation{Threads: []core.Thread{}, Comments: []core.Comment{}, Reviews: []core.Review{}}
	vars := refVars(ref)
	vars["withThreads"], vars["withComments"], vars["withReviews"] = true, true, true
	for vars["withThreads"] == true || vars["withComments"] == true || vars["withReviews"] == true {
		var res struct {
			Repository *struct {
				PullRequest *struct {
					Threads struct {
						Page  gqlPage     `json:"pageInfo"`
						Nodes []gqlThread `json:"nodes"`
					} `json:"reviewThreads"`
					Comments struct {
						Page  gqlPage      `json:"pageInfo"`
						Nodes []gqlComment `json:"nodes"`
					} `json:"comments"`
					Reviews struct {
						Page  gqlPage      `json:"pageInfo"`
						Nodes []gqlComment `json:"nodes"`
					} `json:"reviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.Query(ctx, conversationQuery, vars, &res); err != nil {
			return nil, err
		}
		if res.Repository == nil || res.Repository.PullRequest == nil {
			return nil, notFound(ref)
		}
		pr := res.Repository.PullRequest
		for _, t := range pr.Threads.Nodes {
			out.Threads = append(out.Threads, t.thread())
		}
		for _, n := range pr.Comments.Nodes {
			out.Comments = append(out.Comments, n.comment())
		}
		for _, n := range pr.Reviews.Nodes {
			r := core.Review{Comment: n.comment(), State: n.State}
			if n.Commit != nil {
				r.SHA = n.Commit.Oid
			}
			out.Reviews = append(out.Reviews, r)
		}
		vars["withThreads"], vars["threads"] = pr.Threads.Page.HasNextPage, pr.Threads.Page.EndCursor
		vars["withComments"], vars["comments"] = pr.Comments.Page.HasNextPage, pr.Comments.Page.EndCursor
		vars["withReviews"], vars["reviews"] = pr.Reviews.Page.HasNextPage, pr.Reviews.Page.EndCursor
	}
	return out, nil
}

func pullPath(ref core.PRRef) string {
	return fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), ref.Number)
}

// Files downloads the changed files with their patches. The first page starts
// before count, which may wait for another request, tells how many pages follow.
func (c *Client) Files(ctx context.Context, ref core.PRRef, count func() (int, error)) ([]core.DiffFile, error) {
	type file struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		Additions        int    `json:"additions"`
		Deletions        int    `json:"deletions"`
		SHA              string `json:"sha"`
		Patch            string `json:"patch"`
	}
	const maxPages = MaxListedFiles / filesPerPage
	pages := make([][]file, maxPages)
	errs := make([]error, maxPages)
	var wg sync.WaitGroup
	load := func(i int) {
		wg.Go(func() {
			errs[i] = c.Get(ctx, fmt.Sprintf("%s/files?per_page=%d&page=%d", pullPath(ref), filesPerPage, i+1), &pages[i])
		})
	}
	load(0)
	total, err := count()
	for i := 1; i < maxPages && i*filesPerPage < total; i++ {
		load(i)
	}
	wg.Wait()
	if err != nil {
		return nil, err
	}
	out := []core.DiffFile{}
	for i, page := range pages {
		if errs[i] != nil {
			return nil, errs[i]
		}
		for _, f := range page {
			df := core.DiffFile{Path: f.Filename, OldPath: f.PreviousFilename, Status: core.FileStatus(f.Status), Additions: f.Additions, Deletions: f.Deletions, SHA: f.SHA, Hunks: diff.ParsePatch(f.Patch)}
			if df.OldPath == "" {
				df.OldPath = f.Filename
			}
			switch df.Status {
			case core.FileStatusAdded, core.FileStatusRemoved, core.FileStatusRenamed:
			default:
				df.Status = core.FileStatusModified
			}
			if f.Patch == "" {
				df.Omitted = f.Additions+f.Deletions > 0
				df.Binary = !df.Omitted && df.Status == core.FileStatusModified
			}
			out = append(out, df)
		}
	}
	return out, nil
}

func (c *Client) MergeBase(ctx context.Context, ref core.RepoRef, base, head string) (string, error) {
	var res struct {
		MergeBase struct {
			SHA string `json:"sha"`
		} `json:"merge_base_commit"`
	}
	// The second page carries no file list, which keeps the response small.
	path := fmt.Sprintf("/repos/%s/%s/compare/%s...%s?per_page=1&page=2", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), base, head)
	if err := c.Get(ctx, path, &res); err != nil {
		return "", err
	}
	return res.MergeBase.SHA, nil
}

func (c *Client) Viewed(ctx context.Context, ref core.PRRef) (*core.ViewedFiles, error) {
	out := &core.ViewedFiles{Viewed: []string{}, Changed: []string{}}
	vars := refVars(ref)
	for {
		var res struct {
			Repository *struct {
				PullRequest *struct {
					Files *struct {
						Page  gqlPage `json:"pageInfo"`
						Nodes []struct {
							Path  string `json:"path"`
							State string `json:"viewerViewedState"`
						} `json:"nodes"`
					} `json:"files"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.Query(ctx, viewedQuery, vars, &res); err != nil {
			return nil, err
		}
		if res.Repository == nil || res.Repository.PullRequest == nil || res.Repository.PullRequest.Files == nil {
			return out, nil
		}
		files := res.Repository.PullRequest.Files
		for _, n := range files.Nodes {
			switch n.State {
			case "VIEWED":
				out.Viewed = append(out.Viewed, n.Path)
			case "DISMISSED":
				out.Changed = append(out.Changed, n.Path)
			}
		}
		if !files.Page.HasNextPage {
			return out, nil
		}
		vars["after"] = files.Page.EndCursor
	}
}
