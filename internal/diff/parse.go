// Package diff turns unified diffs into structured hunks and adds the review
// aids: word-level changes, line pairing, moved blocks and file kinds.
package diff

import (
	"strconv"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
)

// ParsePatch reads the hunks of a single file, the format of GitHub's "patch" field.
func ParsePatch(patch string) []core.Hunk {
	hunks := []core.Hunk{}
	var cur *core.Hunk
	oldLeft, newLeft := 0, 0
	for len(patch) > 0 {
		var line string
		line, patch, _ = strings.Cut(patch, "\n")
		if oldLeft <= 0 && newLeft <= 0 {
			if h, ok := parseHunkHeader(line); ok {
				hunks = append(hunks, h)
				cur = &hunks[len(hunks)-1]
				cur.Lines = make([]string, 0, h.OldLines+h.NewLines)
				oldLeft, newLeft = h.OldLines, h.NewLines
			}
			continue
		}
		if line == "" {
			line = " "
		}
		switch line[0] {
		case '+':
			newLeft--
		case '-':
			oldLeft--
		case ' ':
			oldLeft--
			newLeft--
		default:
			continue
		}
		cur.Lines = append(cur.Lines, line)
	}
	return hunks
}

func parseHunkHeader(line string) (core.Hunk, bool) {
	var h core.Hunk
	rest, ok := strings.CutPrefix(line, "@@ -")
	if !ok {
		return h, false
	}
	ranges, section, ok := strings.Cut(rest, " @@")
	if !ok {
		return h, false
	}
	oldRange, newRange, ok := strings.Cut(ranges, " +")
	if !ok {
		return h, false
	}
	h.OldStart, h.OldLines = parseRange(oldRange)
	h.NewStart, h.NewLines = parseRange(newRange)
	h.Section = strings.TrimSpace(section)
	return h, true
}

func parseRange(s string) (start, count int) {
	a, b, hasCount := strings.Cut(s, ",")
	start, _ = strconv.Atoi(a)
	if !hasCount {
		return start, 1
	}
	count, _ = strconv.Atoi(b)
	return start, count
}

// ParseGit reads the output of `git diff --full-index` for any number of files.
// Paths must use the default a/ and b/ prefixes.
func ParseGit(out string) []core.DiffFile {
	files := []core.DiffFile{}
	const marker = "diff --git "
	out = strings.TrimPrefix(out, marker)
	if out == "" {
		return files
	}
	for _, chunk := range strings.Split(out, "\n"+marker) {
		files = append(files, parseGitFile(chunk))
	}
	return files
}

func parseGitFile(chunk string) core.DiffFile {
	header, patch := chunk, ""
	if i := strings.Index(chunk, "\n@@ -"); i >= 0 {
		header, patch = chunk[:i], chunk[i+1:]
	}
	f := core.DiffFile{Status: core.FileStatusModified}
	lines := strings.Split(header, "\n")
	f.OldPath, f.Path = splitGitHeader(lines[0])
	for _, l := range lines[1:] {
		key, value, _ := strings.Cut(l, " ")
		switch key {
		case "new":
			f.Status = core.FileStatusAdded
		case "deleted":
			f.Status = core.FileStatusRemoved
		case "rename":
			f.Status = core.FileStatusRenamed
			if from, ok := strings.CutPrefix(value, "from "); ok {
				f.OldPath = unquote(from)
			} else if to, ok := strings.CutPrefix(value, "to "); ok {
				f.Path = unquote(to)
			}
		case "index":
			_, after, _ := strings.Cut(value, "..")
			f.SHA, _, _ = strings.Cut(after, " ")
		case "---":
			if p := unquote(value); p != "/dev/null" {
				f.OldPath = strings.TrimPrefix(p, "a/")
			}
		case "+++":
			if p := unquote(value); p != "/dev/null" {
				f.Path = strings.TrimPrefix(p, "b/")
			}
		case "Binary":
			f.Binary = true
		}
	}
	f.Hunks = ParsePatch(patch)
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			switch l[0] {
			case '+':
				f.Additions++
			case '-':
				f.Deletions++
			}
		}
	}
	return f
}

func splitGitHeader(s string) (oldPath, newPath string) {
	if strings.HasPrefix(s, `"`) {
		if a, b, ok := strings.Cut(s, `" "`); ok {
			return strings.TrimPrefix(unquote(a+`"`), "a/"), strings.TrimPrefix(unquote(`"`+b), "b/")
		}
	}
	// Without a rename both halves name the same path, so the middle is the separator.
	if mid := len(s) / 2; len(s)%2 == 1 && s[mid] == ' ' && strings.TrimPrefix(s[:mid], "a/") == strings.TrimPrefix(s[mid+1:], "b/") {
		return strings.TrimPrefix(s[:mid], "a/"), strings.TrimPrefix(s[mid+1:], "b/")
	}
	a, b, _ := strings.Cut(s, " b/")
	return strings.TrimPrefix(a, "a/"), b
}

// unquote undoes git's C-style quoting, which also marks paths with a trailing tab.
func unquote(s string) string {
	s = strings.TrimSuffix(s, "\t")
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}
	s = s[1 : len(s)-1]
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch c := s[i]; {
		case c >= '0' && c <= '7' && i+2 < len(s):
			n, _ := strconv.ParseUint(s[i:i+3], 8, 8)
			b.WriteByte(byte(n))
			i += 2
		case c == 'n':
			b.WriteByte('\n')
		case c == 't':
			b.WriteByte('\t')
		case c == 'r':
			b.WriteByte('\r')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
