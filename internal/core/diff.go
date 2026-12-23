package core

type FileStatus string

const (
	FileStatusAdded    FileStatus = "added"
	FileStatusRemoved  FileStatus = "removed"
	FileStatusModified FileStatus = "modified"
	FileStatusRenamed  FileStatus = "renamed"
)

// Range is a half-open interval of UTF-16 code units, the unit JavaScript strings use.
type Range [2]int

type MovedTo struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side Side   `json:"side"`
}

type Hunk struct {
	OldStart int    `json:"oldStart"`
	OldLines int    `json:"oldLines"`
	NewStart int    `json:"newStart"`
	NewLines int    `json:"newLines"`
	Section  string `json:"section"`
	// Lines keep the "+", "-" or " " prefix of the patch.
	Lines []string `json:"lines"`
	// Pairs maps the index of an added line to the removed line it replaces.
	Pairs map[int]int `json:"pairs,omitempty"`
	// Words holds the changed parts of paired lines, by line index.
	Words map[int][]Range `json:"words,omitempty"`
	// Moved marks lines that only changed place, by line index.
	Moved map[int]MovedTo `json:"moved,omitempty"`
}

type DiffFile struct {
	Path    string     `json:"path"`
	OldPath string     `json:"oldPath"`
	Status  FileStatus `json:"status"`
	// Generated files start folded, because nobody wrote them by hand.
	Generated bool   `json:"generated"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	SHA       string `json:"sha"`
	Binary    bool   `json:"binary"`
	// Omitted is true when GitHub left the patch out because it is too large.
	Omitted bool   `json:"omitted"`
	Hunks   []Hunk `json:"hunks"`
}

type Diff struct {
	// ID identifies this diff in later requests.
	ID    string     `json:"id"`
	From  string     `json:"from"`
	To    string     `json:"to"`
	Files []DiffFile `json:"files"`
}

// DiffTokens holds the colors of the lines a diff shows, by line number.
type DiffTokens struct {
	Old map[int][]int `json:"old"`
	New map[int][]int `json:"new"`
	// Exact is false when only the patch was available. Strings and comments that
	// start above a hunk may then be colored wrongly.
	Exact bool `json:"exact"`
}

// Tokens holds one entry per line: alternating UTF-16 length and token class.
type Tokens [][]int

// ViewedFiles sorts the files the user marked as viewed.
type ViewedFiles struct {
	Viewed []string `json:"viewed"`
	// Changed lists files that got new changes after the user viewed them.
	Changed []string `json:"changed"`
}

// Bundle is everything needed to show a pull request.
type Bundle struct {
	Pull         *PullRequest  `json:"pull"`
	Conversation *Conversation `json:"conversation"`
	Diff         *Diff         `json:"diff"`
}
