package core

import "time"

type Side string

const (
	SideLeft  Side = "LEFT"
	SideRight Side = "RIGHT"
)

type Comment struct {
	ID        string    `json:"id"`
	RESTID    int64     `json:"restId"`
	Author    Actor     `json:"author"`
	Body      string    `json:"body"`
	BodyHTML  string    `json:"bodyHtml"`
	CreatedAt time.Time `json:"createdAt" tstype:"string"`
	URL       string    `json:"url"`
	Mine      bool      `json:"mine"`
	// Pending comments belong to a review that was started on GitHub and not submitted.
	Pending bool `json:"pending"`
}

type Thread struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	Line         int    `json:"line"`
	StartLine    int    `json:"startLine"`
	OriginalLine int    `json:"originalLine"`
	Side         Side   `json:"side"`
	StartSide    Side   `json:"startSide"`
	FileLevel    bool   `json:"fileLevel"`
	Resolved     bool   `json:"resolved"`
	Outdated     bool   `json:"outdated"`
	CanResolve   bool   `json:"canResolve"`
	DiffHunk     string `json:"diffHunk"`
	// ReviewID is the review that started the thread, or empty when GitHub names none.
	ReviewID string    `json:"reviewId"`
	Comments []Comment `json:"comments"`
}

type Review struct {
	Comment `tstype:",extends"`
	State   string `json:"state"`
	SHA     string `json:"sha"`
}

type Conversation struct {
	Threads  []Thread  `json:"threads"`
	Comments []Comment `json:"comments"`
	Reviews  []Review  `json:"reviews"`
}

// Draft is a review comment that exists only on this machine until the review is submitted.
type Draft struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"startLine"`
	Side      Side   `json:"side"`
	StartSide Side   `json:"startSide"`
	FileLevel bool   `json:"fileLevel"`
	Body      string `json:"body"`
	// Anchor is the text of the commented line. It relocates the draft after new pushes.
	Anchor string `json:"anchor"`
	// Agent names the tool that wrote the draft, or is empty when the user wrote it.
	Agent string `json:"agent"`
}

// ReviewDraft is the unsubmitted review of one pull request.
type ReviewDraft struct {
	Body string `json:"body"`
	// BodyAgent names the tool that wrote the summary, or is empty when the user wrote it.
	BodyAgent string  `json:"bodyAgent"`
	Drafts    []Draft `json:"drafts"`
}

type ReviewEvent string

const (
	ReviewEventComment        ReviewEvent = "COMMENT"
	ReviewEventApprove        ReviewEvent = "APPROVE"
	ReviewEventRequestChanges ReviewEvent = "REQUEST_CHANGES"
)

type Submission struct {
	Event  ReviewEvent `json:"event"`
	Body   string      `json:"body"`
	SHA    string      `json:"sha"`
	Drafts []Draft     `json:"drafts"`
}
