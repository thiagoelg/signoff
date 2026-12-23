package core

// TreeEntry is one file of a commit.
type TreeEntry struct {
	Path string `json:"path"`
	OID  string `json:"oid"`
}

// Location is a place in a file. Line is 1-based and Column is a 0-based UTF-16 offset.
type Location struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Text is the trimmed source line, for previews.
	Text string `json:"text"`
	Kind string `json:"kind"`
}

// CodeQuery asks about the identifier at a position in one revision of a repository.
// Line is 0 when the text is not part of that revision, as for removed lines.
type CodeQuery struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Word   string `json:"word"`
	// Qualifier is the identifier before the dot, as "http" in "http.Get".
	Qualifier string `json:"qualifier"`
}

type CodeAnswer struct {
	// Provider names the engine that answered: a language server or the built-in index.
	Provider  string     `json:"provider"`
	Locations []Location `json:"locations"`
	Truncated bool       `json:"truncated"`
}

type Hover struct {
	Provider string `json:"provider"`
	// Signature is plain source text.
	Signature string `json:"signature"`
	Docs      string `json:"docs"`
}

type Symbol struct {
	Location `tstype:",extends"`
	Name     string `json:"name"`
}

type FileText struct {
	Path   string `json:"path"`
	SHA    string `json:"sha"`
	Text   string `json:"text"`
	Tokens Tokens `json:"tokens"`
}

type ServerStatus struct {
	Name      string   `json:"name"`
	Languages []string `json:"languages"`
	// State is one of "missing", "untrusted", "available", "starting", "ready" or "failed".
	State   string `json:"state"`
	Install string `json:"install"`
	Error   string `json:"error"`
}

type RepoStatus struct {
	Repo string `json:"repo"`
	SHA  string `json:"sha"`
	// State is one of "fetching", "mirrored", "indexing", "ready" or "failed".
	State   string `json:"state"`
	Files   int    `json:"files"`
	Symbols int    `json:"symbols"`
	Error   string `json:"error"`
}

// Event is pushed to the web UI over server-sent events.
type Event struct {
	Type EventType   `json:"type"`
	Repo *RepoStatus `json:"repo,omitempty"`
	// PR is the key of the pull request whose drafts changed.
	PR string `json:"pr,omitempty"`
}

type EventType string

const (
	EventTypeRepo   EventType = "repo"
	EventTypeDrafts EventType = "drafts"
)
