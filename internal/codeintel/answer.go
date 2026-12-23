package codeintel

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/thiagoelg/signoff/internal/core"
)

// maxGuesses is how many candidates a use may have to count for each of them.
const maxGuesses = 3

// answer finds the definitions for a query. Without a line, as for removed
// code, only the name counts.
func (r *resolver) answer(q core.CodeQuery) []target {
	file, ok := r.snap.byPath[q.Path]
	if !ok || q.Line == 0 {
		return r.byName(q)
	}
	src := r.open(file)
	if q.Line > len(src.raw) {
		return r.byName(q)
	}
	line := src.raw[q.Line-1]
	at := spot{q.Line - 1, byteColumn(line, q.Column)}
	if !bytes.HasPrefix(line[at.col:], []byte(q.Word)) {
		return r.byName(q)
	}
	if d := r.snap.defAt(file, at); d != nil && !d.embedded {
		return []target{{file, at, d.kind}}
	}
	found, _ := r.find(use{file, src, q.Word, at}, &budget{maxSteps})
	return found
}

func (r *resolver) byName(q core.CodeQuery) []target {
	from := languageOf(q.Path)
	places := slices.DeleteFunc(slices.Clone(r.snap.defs[q.Word]), func(p place) bool {
		return from != "" && languageOf(r.snap.files[p.file].Path) != from
	})
	return r.targets(rank(r.snap, places, q.Path, q.Qualifier))
}

func (r *resolver) locations(found []target) []core.Location {
	found = found[:min(len(found), 50)]
	out := make([]core.Location, len(found))
	for i, t := range found {
		src := r.open(t.file)
		line := src.raw[min(t.line, len(src.raw)-1)]
		out[i] = core.Location{Path: src.path, Line: t.line + 1, Column: utf16Column(line, t.col), Text: preview(line), Kind: t.kind}
	}
	return out
}

func (r *resolver) references(q core.CodeQuery) (core.CodeAnswer, error) {
	wanted := r.answer(q)
	if len(wanted) == 0 {
		return core.CodeAnswer{Locations: []core.Location{}}, nil
	}
	goals := wanted
	if q.Line > 0 {
		goals = wanted[:1]
	}
	files := []int{goals[0].file}
	if goals[0].kind != "local" && goals[0].kind != "import" {
		files = r.filesWith(q.Word)
	}
	entries := make([]core.TreeEntry, len(files))
	for i, f := range files {
		entries[i] = r.snap.files[f]
	}
	// The search may stop early, and the file on the screen must be part of it.
	slices.SortStableFunc(entries, func(a, b core.TreeEntry) int {
		return cmp.Compare(btoi(b.Path == q.Path), btoi(a.Path == q.Path))
	})
	return collect(r.ctx, r.ws.Source, entries, q.Path, func(f core.TreeEntry, data []byte) []core.Location {
		file := r.snap.byPath[f.Path]
		r.mu.Lock()
		src := r.texts[file]
		r.mu.Unlock()
		if src == nil {
			src = r.add(file, bytes.Clone(data))
		}
		return r.usesIn(file, src, q.Word, goals)
	})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *resolver) filesWith(word string) []int {
	hash := hashWord([]byte(word))
	var files []int
	for i, syms := range r.snap.syms {
		if syms == nil {
			continue
		}
		if _, ok := slices.BinarySearch(syms.words, hash); ok {
			files = append(files, i)
		}
	}
	return files
}

// usesIn returns the lines of a file on which the word means one of the goals.
func (r *resolver) usesIn(file int, src *source, word string, goals []target) []core.Location {
	var out []core.Location
	for no, line := range src.code {
		if r.ctx.Err() != nil || len(out) > maxLocations {
			break
		}
		for _, col := range occurrences(line, []byte(word)) {
			at := spot{no, col}
			kind := ""
			if i := slices.IndexFunc(goals, func(g target) bool { return g.file == file && g.spot == at }); i >= 0 {
				kind = goals[i].kind
			} else if !r.means(use{file, src, word, at}, goals) {
				continue
			}
			out = append(out, core.Location{Path: src.path, Line: no + 1, Column: utf16Column(src.raw[no], col), Text: preview(src.raw[no]), Kind: kind})
			break
		}
	}
	return out
}

func (r *resolver) means(u use, goals []target) bool {
	if d := r.snap.defAt(u.file, u.spot); d != nil && !d.embedded {
		return false
	}
	found, sure := r.find(u, &budget{maxSteps})
	if !sure && len(found) > maxGuesses {
		found = found[:1]
	}
	return slices.ContainsFunc(found, func(t target) bool {
		return slices.ContainsFunc(goals, func(g target) bool { return t.file == g.file && t.spot == g.spot })
	})
}
