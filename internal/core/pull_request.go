// Package core holds the domain types that every other package shares.
// It imports no other package of this module. The TypeScript types used by the
// web UI are generated from this package.
package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type RepoRef struct {
	Host  string `json:"host"`
	Owner string `json:"owner"`
	Repo  string `json:"repo"`
}

func (r RepoRef) Key() string { return r.Host + "/" + r.Owner + "/" + r.Repo }

type PRRef struct {
	RepoRef `tstype:",extends"`
	Number  int `json:"number"`
}

func (r PRRef) Key() string { return fmt.Sprintf("%s/%d", r.RepoRef.Key(), r.Number) }

type Actor struct {
	Login  string `json:"login"`
	Avatar string `json:"avatar"`
}

type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type PRState string

const (
	PRStateOpen   PRState = "OPEN"
	PRStateClosed PRState = "CLOSED"
	PRStateMerged PRState = "MERGED"
)

// PRSummary is what the board shows for one pull request.
type PRSummary struct {
	PRRef          `tstype:",extends"`
	Title          string     `json:"title"`
	URL            string     `json:"url"`
	Author         Actor      `json:"author"`
	State          PRState    `json:"state"`
	Draft          bool       `json:"draft"`
	Additions      int        `json:"additions"`
	Deletions      int        `json:"deletions"`
	ChangedFiles   int        `json:"changedFiles"`
	Comments       int        `json:"comments"`
	ReviewDecision string     `json:"reviewDecision"`
	CheckState     string     `json:"checkState"`
	BaseRef        string     `json:"baseRef"`
	HeadRef        string     `json:"headRef"`
	HeadSHA        string     `json:"headSha"`
	Labels         []Label    `json:"labels"`
	CreatedAt      time.Time  `json:"createdAt" tstype:"string"`
	UpdatedAt      time.Time  `json:"updatedAt" tstype:"string"`
	MergedAt       *time.Time `json:"mergedAt" tstype:"string | null"`
	// MyReview is the state of the viewer's latest review, or empty.
	MyReview string `json:"myReview"`
	// ChangedSinceMyReview is true when the head moved after the viewer's latest review.
	ChangedSinceMyReview bool `json:"changedSinceMyReview"`
	// Partial is true when the changes, checks and reviews were not requested.
	Partial bool `json:"partial"`
}

// Card is a pull request that the user placed in a column.
type Card struct {
	PRRef `tstype:",extends"`
	// AfterMerge is true when it was already merged at that time. Other cards go
	// to the column of merged pull requests once they are merged.
	AfterMerge bool `json:"afterMerge"`
}

// Column defines one column of the board. It shows the pull requests the user
// placed in it, and then what Query finds, if there is one.
type Column struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Query is a GitHub search. "@today" and "@today-15d" stand for dates.
	Query string `json:"query"`
	Cards []Card `json:"cards"`
	// Order holds the lowercase keys of the pull requests that the user put in order.
	// They come first. A key stays here while its pull request is not in the column.
	Order []string `json:"order,omitempty"`
	// Width is the narrowest width in pixels. Columns share the rest of the window in proportion
	// to it. Zero stands for the default.
	Width float64 `json:"width,omitempty"`
}

// ColumnItems is what one host has for a column.
type ColumnItems struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Placed holds the pull requests of Column.Cards.
	Placed []PRSummary `json:"placed"`
	// Found holds the first results of Column.Query, even those placed in another column.
	Found []PRSummary `json:"found"`
	// FoundTotal counts all results of Column.Query.
	FoundTotal int `json:"foundTotal"`
	// Order is a copy of Column.Order.
	Order []string `json:"order,omitempty"`
	// Problem says why the column could not be loaded, or is empty.
	Problem string `json:"problem"`
}

type Board struct {
	Host    string        `json:"host"`
	Columns []ColumnItems `json:"columns"`
}

// Shown returns the pull requests of each column, in the order the user gave them.
// What the user placed appears only there.
func (b *Board) Shown() [][]PRSummary {
	placed := map[string]bool{}
	for _, c := range b.Columns {
		for _, pr := range c.Placed {
			placed[pr.Key()] = true
		}
	}
	shown := make([][]PRSummary, len(b.Columns))
	for i, c := range b.Columns {
		shown[i] = slices.Clone(c.Placed)
		for _, pr := range c.Found {
			if !placed[pr.Key()] {
				shown[i] = append(shown[i], pr)
			}
		}
		rank := func(pr PRSummary) int {
			if at := slices.Index(c.Order, strings.ToLower(pr.Key())); at >= 0 {
				return at
			}
			return len(c.Order)
		}
		slices.SortStableFunc(shown[i], func(a, b PRSummary) int { return rank(a) - rank(b) })
	}
	return shown
}

// FollowedRepo is a repository the user watches on GitHub or added in the settings.
type FollowedRepo struct {
	RepoRef   `tstype:",extends"`
	OpenPulls int  `json:"openPulls"`
	Added     bool `json:"added"`
}

type Commit struct {
	SHA        string    `json:"sha"`
	Parent     string    `json:"parent"`
	Headline   string    `json:"headline"`
	Body       string    `json:"body"`
	Author     Actor     `json:"author"`
	Date       time.Time `json:"date" tstype:"string"`
	CheckState string    `json:"checkState"`
}

type Check struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

type Reviewer struct {
	Actor `tstype:",extends"`
	State string `json:"state"`
	Team  bool   `json:"team"`
	// CodeOwner is true when a CODEOWNERS file asked for this review.
	CodeOwner bool `json:"codeOwner"`
	// SHA is the commit that was reviewed, and At when. Both are empty while the review is awaited.
	SHA string     `json:"sha"`
	At  *time.Time `json:"at" tstype:"string | null"`
}

// MergeRules is what the base branch requires before a merge.
type MergeRules struct {
	// Approvals is the number of approvals needed, and Approved the number given by people who can write.
	Approvals        int  `json:"approvals"`
	Approved         int  `json:"approved"`
	CodeOwners       bool `json:"codeOwners"`
	LastPushApproval bool `json:"lastPushApproval"`
	Conversations    bool `json:"conversations"`
	UpToDate         bool `json:"upToDate"`
	// Checks names the checks that have to pass.
	Checks []string `json:"checks"`
	// Others names the rules for which GitHub does not tell whether they are met.
	Others []string `json:"others"`
	// CanBypass is true when the viewer may merge without meeting the rules.
	CanBypass bool `json:"canBypass"`
}

type PullRequest struct {
	PRSummary     `tstype:",extends"`
	ID            string   `json:"id"`
	Viewer        string   `json:"viewer"`
	ViewerIsOwner bool     `json:"viewerIsAuthor"`
	ViewerCanEdit bool     `json:"viewerCanEdit"`
	Body          string   `json:"body"`
	BodyHTML      string   `json:"bodyHtml"`
	BaseSHA       string   `json:"baseSha"`
	Mergeable     string   `json:"mergeable"`
	MergeState    string   `json:"mergeState"`
	MergeMethods  []string `json:"mergeMethods"`
	// Rules is nil when GitHub does not share them.
	Rules     *MergeRules `json:"rules" tstype:"MergeRules | null"`
	Reviewers []Reviewer  `json:"reviewers"`
	Checks    []Check     `json:"checks"`
	Commits   []Commit    `json:"commits"`
	// LastReviewedSHA is the head the viewer saw when they last submitted a review.
	LastReviewedSHA string `json:"lastReviewedSha"`
}
