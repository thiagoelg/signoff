package core

type Settings struct {
	Theme      string   `json:"theme" tstype:"'system' | 'light' | 'dark'"`
	Layout     string   `json:"layout" tstype:"'split' | 'unified'"`
	FontSize   int      `json:"fontSize"`
	FontFamily string   `json:"fontFamily"`
	TabSize    int      `json:"tabSize"`
	TreeWidth  int      `json:"treeWidth"`
	PanelWidth int      `json:"panelWidth"`
	Columns    []Column `json:"columns"`
	// FollowedRepos adds repositories, by key, to those the user watches on GitHub.
	FollowedRepos []string `json:"followedRepos"`
	BoardFilter   string   `json:"boardFilter"`
	// BoardScope limits the board to an organization ("host/owner") or a repository ("host/owner/name").
	BoardScope string `json:"boardScope"`
	// Notifications tells whether the desktop shows what is new on the board.
	Notifications bool `json:"notifications"`
}

func DefaultSettings() Settings {
	return Settings{
		Theme: "system", Layout: "split", FontSize: 14, TabSize: 4, TreeWidth: 280, PanelWidth: 520,
		Columns:       DefaultColumns(),
		FollowedRepos: []string{},
		Notifications: true,
	}
}

// ToReviewColumn is the ID of the column for reviews that others asked the user for.
const ToReviewColumn = "to-review"

func DefaultColumns() []Column {
	return []Column{
		{ID: ToReviewColumn, Title: "To review", Query: "is:open review-requested:@me archived:false sort:updated-desc", Cards: []Card{}},
		{ID: "reviewed", Title: "Reviewed", Query: "is:open reviewed-by:@me -author:@me -review-requested:@me archived:false sort:updated-desc", Cards: []Card{}},
		{ID: "tracked", Title: "Tracked", Cards: []Card{}},
		{ID: "mine", Title: "My PRs", Query: "is:open author:@me -review:approved archived:false sort:updated-desc", Cards: []Card{}},
		{ID: "ready", Title: "Ready to merge", Query: "is:open author:@me review:approved archived:false sort:updated-desc", Cards: []Card{}},
		{ID: "merged", Title: "Merged", Query: "is:merged merged:>=@today-7d involves:@me sort:updated-desc", Cards: []Card{}},
	}
}

type HostInfo struct {
	Name string `json:"name"`
	User string `json:"user"`
}

type Boot struct {
	Hosts    []HostInfo `json:"hosts"`
	Settings Settings   `json:"settings"`
	// DefaultColumns lets the user bring back columns they deleted.
	DefaultColumns []Column `json:"defaultColumns"`
	ReadOnly       bool     `json:"readOnly"`
	Demo           bool     `json:"demo"`
	Version        string   `json:"version"`
	// NeedsSetup tells whether a tool or a login is missing.
	NeedsSetup bool `json:"needsSetup"`
}
