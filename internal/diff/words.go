package diff

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxPairCells  = 900
	maxWordTokens = 400
	minSimilarity = 0.45
	// Marking the changed words helps only when most of the line stayed.
	minMarkedSimilarity = 0.6
)

type word struct {
	text  string
	units int
}

func isWordRune(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func utf16Len(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}

func splitWords(s string) []word {
	words := make([]word, 0, len(s)/4+1)
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		end, units := size, utf16Len(r)
		class := runeClass(r)
		for class != 0 && end < len(s) {
			next, n := utf8.DecodeRuneInString(s[end:])
			if runeClass(next) != class {
				break
			}
			end += n
			units += utf16Len(next)
		}
		words = append(words, word{s[:end], units})
		s = s[end:]
	}
	return words
}

func runeClass(r rune) int {
	switch {
	case isWordRune(r):
		return 1
	case r == ' ' || r == '\t':
		return 2
	}
	return 0
}

// similarity is the share of non-blank text two lines have in common, ignoring order.
func similarity(a, b []word) float64 {
	counts := make(map[string]int, len(a))
	total, common := 0, 0
	for _, w := range a {
		if runeClass(rune(w.text[0])) != 2 {
			counts[w.text]++
			total += w.units
		}
	}
	for _, w := range b {
		if runeClass(rune(w.text[0])) != 2 {
			total += w.units
			if counts[w.text] > 0 {
				counts[w.text]--
				common += 2 * w.units
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(common) / float64(total)
}

// annotatePairs aligns the removed and added lines of every replaced block and
// records which words changed.
func annotatePairs(h *core.Hunk) {
	for i := 0; i < len(h.Lines); {
		if h.Lines[i][0] != '-' {
			i++
			continue
		}
		delStart := i
		for i < len(h.Lines) && h.Lines[i][0] == '-' {
			i++
		}
		addStart := i
		for i < len(h.Lines) && h.Lines[i][0] == '+' {
			i++
		}
		if addStart < i {
			pairBlock(h, delStart, addStart, i)
		}
	}
}

func pairBlock(h *core.Hunk, delStart, addStart, end int) {
	dels, adds := addStart-delStart, end-addStart
	// Moved lines get no words, which makes them similar to nothing.
	oldWords := make([][]word, dels)
	for i := range oldWords {
		if _, moved := h.Moved[delStart+i]; !moved {
			oldWords[i] = splitWords(h.Lines[delStart+i][1:])
		}
	}
	newWords := make([][]word, adds)
	for i := range newWords {
		if _, moved := h.Moved[addStart+i]; !moved {
			newWords[i] = splitWords(h.Lines[addStart+i][1:])
		}
	}
	for _, p := range align(oldWords, newWords) {
		if h.Pairs == nil {
			h.Pairs = map[int]int{}
			h.Words = map[int][]core.Range{}
		}
		d, a := delStart+p[0], addStart+p[1]
		h.Pairs[a] = d
		if similarity(oldWords[p[0]], newWords[p[1]]) < minMarkedSimilarity {
			continue
		}
		oldRanges, newRanges := changedWords(oldWords[p[0]], newWords[p[1]])
		if len(oldRanges) > 0 {
			h.Words[d] = oldRanges
		}
		if len(newRanges) > 0 {
			h.Words[a] = newRanges
		}
	}
}

// align finds the order-preserving pairing with the highest total similarity.
func align(old, new [][]word) [][2]int {
	n, m := len(old), len(new)
	if n*m > maxPairCells {
		if n != m {
			return nil
		}
		pairs := [][2]int{}
		for i := range old {
			if similarity(old[i], new[i]) >= minSimilarity {
				pairs = append(pairs, [2]int{i, i})
			}
		}
		return pairs
	}
	score := make([][]float64, n+1)
	for i := range score {
		score[i] = make([]float64, m+1)
	}
	sim := make([][]float64, n)
	for i := n - 1; i >= 0; i-- {
		sim[i] = make([]float64, m)
		for j := m - 1; j >= 0; j-- {
			sim[i][j] = similarity(old[i], new[j])
			best := max(score[i+1][j], score[i][j+1])
			if sim[i][j] >= minSimilarity {
				best = max(best, score[i+1][j+1]+sim[i][j])
			}
			score[i][j] = best
		}
	}
	pairs := [][2]int{}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case sim[i][j] >= minSimilarity && score[i][j] == score[i+1][j+1]+sim[i][j]:
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		case score[i][j] == score[i+1][j]:
			i++
		default:
			j++
		}
	}
	return pairs
}

func changedWords(old, new []word) (oldRanges, newRanges []core.Range) {
	oldIndent, newIndent := indent(old), indent(new)
	if !slices.EqualFunc(old[len(oldIndent):], new[len(newIndent):], sameText) {
		// A new indentation is noise when the text changed as well.
		oldRanges, newRanges = changedText(old[len(oldIndent):], new[len(newIndent):])
		return shift(oldRanges, unitsOf(oldIndent)), shift(newRanges, unitsOf(newIndent))
	}
	return changedText(old, new)
}

func sameText(a, b word) bool { return a.text == b.text }

func indent(words []word) []word {
	if len(words) > 0 && runeClass(rune(words[0].text[0])) == 2 {
		return words[:1]
	}
	return nil
}

func shift(ranges []core.Range, by int) []core.Range {
	for i := range ranges {
		ranges[i][0] += by
		ranges[i][1] += by
	}
	return ranges
}

func changedText(old, new []word) (oldRanges, newRanges []core.Range) {
	start := 0
	for start < len(old) && start < len(new) && old[start].text == new[start].text {
		start++
	}
	endOld, endNew := len(old), len(new)
	for endOld > start && endNew > start && old[endOld-1].text == new[endNew-1].text {
		endOld--
		endNew--
	}
	a, b := old[start:endOld], new[start:endNew]
	keepA, keepB := make([]bool, len(a)), make([]bool, len(b))
	if len(a) > 0 && len(b) > 0 && len(a) <= maxWordTokens && len(b) <= maxWordTokens {
		markCommon(a, b, keepA, keepB)
	}
	offset := unitsOf(old[:start])
	return toRanges(a, keepA, offset), toRanges(b, keepB, offset)
}

func markCommon(a, b []word, keepA, keepB []bool) {
	width := len(b) + 1
	lcs := make([]uint16, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i].text == b[j].text {
				lcs[i*width+j] = lcs[(i+1)*width+j+1] + 1
			} else {
				lcs[i*width+j] = max(lcs[(i+1)*width+j], lcs[i*width+j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i].text == b[j].text:
			keepA[i], keepB[j] = true, true
			i++
			j++
		case lcs[(i+1)*width+j] >= lcs[i*width+j+1]:
			i++
		default:
			j++
		}
	}
}

func unitsOf(words []word) int {
	n := 0
	for _, w := range words {
		n += w.units
	}
	return n
}

// toRanges merges changed words and closes the blank gaps between them, because
// one wide mark reads better than several narrow ones.
func toRanges(words []word, keep []bool, offset int) []core.Range {
	var out []core.Range
	for i, w := range words {
		start := offset
		offset += w.units
		if keep[i] {
			blank := runeClass(rune(w.text[0])) == 2
			if !blank || i == 0 || i == len(words)-1 || keep[i-1] || keep[i+1] {
				continue
			}
		}
		if n := len(out); n > 0 && out[n-1][1] == start {
			out[n-1][1] = offset
		} else {
			out = append(out, core.Range{start, offset})
		}
	}
	return out
}
