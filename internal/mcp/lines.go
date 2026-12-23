package mcp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
)

// diffLine is one line of a diff with its numbers. A number is 0 on the side where the line does not exist.
type diffLine struct {
	old, new int
	hunk     int
	sign     byte
	text     string
}

func linesOf(f *core.DiffFile) []diffLine {
	var out []diffLine
	for i, h := range f.Hunks {
		oldNo, newNo := h.OldStart, h.NewStart
		for _, l := range h.Lines {
			d := diffLine{hunk: i, sign: l[0], text: l[1:]}
			if l[0] != '+' {
				d.old = oldNo
				oldNo++
			}
			if l[0] != '-' {
				d.new = newNo
				newNo++
			}
			out = append(out, d)
		}
	}
	return out
}

func (d diffLine) number(side core.Side) int {
	if side == core.SideLeft {
		return d.old
	}
	return d.new
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

func fileTitle(f *core.DiffFile) string {
	title := f.Path
	if f.Status == core.FileStatusRenamed {
		title = f.OldPath + " -> " + f.Path
	}
	generated := ""
	if f.Generated {
		generated = ", generated"
	}
	return fmt.Sprintf("%s (%s%s, +%d -%d)", title, f.Status, generated, f.Additions, f.Deletions)
}

// formatFile prints the old and the new line number before every line, because
// that is what draft comments refer to.
func formatFile(f *core.DiffFile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== %s\n", fileTitle(f))
	switch {
	case f.Binary:
		b.WriteString("Binary file.\n")
	case f.Omitted:
		b.WriteString("GitHub leaves this diff out because of its size. Use read_file.\n")
	}
	last := -1
	for _, l := range linesOf(f) {
		if l.hunk != last {
			last = l.hunk
			fmt.Fprintf(&b, "@@ %s\n", f.Hunks[last].Section)
		}
		fmt.Fprintf(&b, "%5s %5s %c%s\n", number(l.old), number(l.new), l.sign, l.text)
	}
	return b.String()
}

// place turns a comment into a draft, or explains why GitHub would refuse it.
func place(d *core.Diff, c commentInput) (core.Draft, error) {
	draft := core.Draft{Path: c.Path, Body: strings.TrimSpace(c.Body), Side: core.SideRight, StartSide: core.SideRight}
	if c.Side == "old" {
		draft.Side, draft.StartSide = core.SideLeft, core.SideLeft
	}
	if draft.Body == "" {
		return draft, fmt.Errorf("the body is empty")
	}
	i := slices.IndexFunc(d.Files, func(f core.DiffFile) bool { return f.Path == c.Path })
	if i < 0 {
		return draft, fmt.Errorf("%s is not part of this pull request", c.Path)
	}
	if c.Line == 0 {
		draft.FileLevel = true
		return draft, nil
	}
	lines := linesOf(&d.Files[i])
	find := func(n int) int {
		return slices.IndexFunc(lines, func(l diffLine) bool { return l.number(draft.Side) == n })
	}
	end := find(c.Line)
	if end < 0 {
		return draft, fmt.Errorf("line %d of %s is not in the diff; lines that can get a comment on this side: %s", c.Line, c.Path, ranges(lines, draft.Side))
	}
	draft.Line, draft.Anchor = c.Line, lines[end].text
	if c.StartLine != 0 && c.StartLine != c.Line {
		start := find(c.StartLine)
		if start < 0 || start > end || lines[start].hunk != lines[end].hunk {
			return draft, fmt.Errorf("start_line %d has to be above line %d in the same block of the diff", c.StartLine, c.Line)
		}
		draft.StartLine = c.StartLine
	}
	return draft, nil
}

func ranges(lines []diffLine, side core.Side) string {
	var out []string
	from, to := 0, 0
	flush := func() {
		if from > 0 {
			out = append(out, fmt.Sprintf("%d-%d", from, to))
		}
	}
	for _, l := range lines {
		n := l.number(side)
		if n == 0 {
			continue
		}
		if n != to+1 || from == 0 {
			flush()
			from = n
		}
		to = n
	}
	flush()
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}
