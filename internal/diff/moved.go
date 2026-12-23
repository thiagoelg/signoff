package diff

import (
	"strings"
	"unicode"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	minMovedLines = 3
	minMovedChars = 40
	// Lines repeated more often than this, such as "return nil", cannot start a match.
	maxSeedMatches = 12
)

type changedLine struct {
	file, hunk, index int
	number            int
	key               string
}

// Annotate adds file kinds, line pairs, changed words and moved blocks in place.
func Annotate(files []core.DiffFile) {
	for i := range files {
		files[i].Generated = IsGenerated(files[i].Path)
	}
	// Pairing skips moved lines, so the moved blocks have to be known first.
	markMoved(files)
	for i := range files {
		for j := range files[i].Hunks {
			annotatePairs(&files[i].Hunks[j])
		}
	}
}

func markMoved(files []core.DiffFile) {
	var removed, added []changedLine
	for f := range files {
		if files[f].Generated {
			continue
		}
		for h := range files[f].Hunks {
			hunk := &files[f].Hunks[h]
			oldNo, newNo := hunk.OldStart, hunk.NewStart
			for i, l := range hunk.Lines {
				line := changedLine{file: f, hunk: h, index: i, key: strings.TrimSpace(l[1:])}
				switch l[0] {
				case '-':
					line.number = oldNo
					removed = append(removed, line)
					oldNo++
				case '+':
					line.number = newNo
					added = append(added, line)
					newNo++
				default:
					oldNo++
					newNo++
				}
			}
		}
	}
	byKey := make(map[string][]int, len(removed))
	for i, l := range removed {
		if l.key != "" {
			byKey[l.key] = append(byKey[l.key], i)
		}
	}
	used := make([]bool, len(removed))
	for a := 0; a < len(added); {
		bestStart, bestLen := 0, 0
		seeds := byKey[added[a].key]
		if len(seeds) <= maxSeedMatches {
			for _, r := range seeds {
				if n := matchLength(removed, added, used, r, a); n > bestLen {
					bestStart, bestLen = r, n
				}
			}
		}
		if !significant(added[a : a+bestLen]) {
			a++
			continue
		}
		for i := range bestLen {
			from, to := removed[bestStart+i], added[a+i]
			used[bestStart+i] = true
			setMoved(files, from, to, core.SideRight)
			setMoved(files, to, from, core.SideLeft)
		}
		a += bestLen
	}
}

func matchLength(removed, added []changedLine, used []bool, r, a int) int {
	n := 0
	for r+n < len(removed) && a+n < len(added) && !used[r+n] && removed[r+n].key == added[a+n].key {
		if n > 0 && (!follows(removed[r+n-1], removed[r+n]) || !follows(added[a+n-1], added[a+n])) {
			break
		}
		n++
	}
	return n
}

func follows(a, b changedLine) bool {
	return a.file == b.file && a.hunk == b.hunk && b.number == a.number+1
}

func significant(lines []changedLine) bool {
	if len(lines) < minMovedLines {
		return false
	}
	chars := 0
	for _, l := range lines {
		for _, r := range l.key {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				chars++
			}
		}
	}
	return chars >= minMovedChars
}

func setMoved(files []core.DiffFile, at, target changedLine, side core.Side) {
	h := &files[at.file].Hunks[at.hunk]
	if h.Moved == nil {
		h.Moved = map[int]core.MovedTo{}
	}
	h.Moved[at.index] = core.MovedTo{Path: files[target.file].Path, Line: target.number, Side: side}
}
