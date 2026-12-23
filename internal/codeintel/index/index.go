// Package index is the built-in code navigation engine. It recognizes
// definitions by their syntax, so it needs no language server, no build and no
// configuration, and it answers within milliseconds.
package index

import (
	"bytes"
	"context"
	"errors"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxBlobSize    = 1 << 20
	manyFiles      = 25_000
	maxFiles       = 60_000
	maxSnapshots   = 6
	maxTextMatches = 300
	readBatch      = 400
	workers        = 8
)

type Index struct {
	notify func(core.RepoStatus)

	mu        sync.Mutex
	snapshots map[string]*snapshot
	recent    []string
	blobs     map[string]*fileSymbols
}

type place struct {
	file int
	definition
}

type snapshot struct {
	done  chan struct{}
	err   error
	files []core.TreeEntry
	syms  []*fileSymbols
	defs  map[string][]place
	names []string
}

var _ codeintel.Provider = (*Index)(nil)

// New creates an index. notify receives progress and may be called from any goroutine.
func New(notify func(core.RepoStatus)) *Index {
	return &Index{notify: notify, snapshots: map[string]*snapshot{}, blobs: map[string]*fileSymbols{}}
}

func (x *Index) Name() string { return "index" }

func (x *Index) Prepare(ws codeintel.Workspace) { x.start(ws) }

func (x *Index) Ready(ws codeintel.Workspace, _ string) bool {
	x.mu.Lock()
	snap := x.snapshots[ws.Key()]
	x.mu.Unlock()
	if snap == nil {
		return false
	}
	select {
	case <-snap.done:
		return snap.err == nil
	default:
		return false
	}
}

func (x *Index) start(ws codeintel.Workspace) *snapshot {
	key := ws.Key()
	x.mu.Lock()
	defer x.mu.Unlock()
	if snap, ok := x.snapshots[key]; ok {
		return snap
	}
	snap := &snapshot{done: make(chan struct{})}
	x.snapshots[key] = snap
	x.recent = append(x.recent, key)
	if len(x.recent) > maxSnapshots {
		delete(x.snapshots, x.recent[0])
		x.recent = x.recent[1:]
	}
	go x.build(ws, snap)
	return snap
}

func (x *Index) dropUnusedBlobs() {
	x.mu.Lock()
	defer x.mu.Unlock()
	used := map[string]*fileSymbols{}
	for _, snap := range x.snapshots {
		select {
		case <-snap.done:
			for _, f := range snap.files {
				used[f.OID] = x.blobs[f.OID]
			}
		default:
			// A build in progress still relies on the shared blobs.
			return
		}
	}
	x.blobs = used
}

func (x *Index) build(ws codeintel.Workspace, snap *snapshot) {
	status := core.RepoStatus{Repo: ws.Repo.Key(), SHA: ws.SHA}
	report := func(state string) {
		status.State = state
		x.notify(status)
	}
	report("fetching")
	err := x.load(context.Background(), ws, snap, func() { report("indexing") })
	if err != nil {
		snap.err = err
		x.mu.Lock()
		delete(x.snapshots, ws.Key())
		x.recent = slices.DeleteFunc(x.recent, func(k string) bool { return k == ws.Key() })
		x.mu.Unlock()
		status.Error = err.Error()
		close(snap.done)
		report("failed")
		return
	}
	status.Files = len(snap.files)
	for _, d := range snap.defs {
		status.Symbols += len(d)
	}
	close(snap.done)
	x.dropUnusedBlobs()
	report("ready")
}

func (x *Index) load(ctx context.Context, ws codeintel.Workspace, snap *snapshot, fetched func()) error {
	tree, err := ws.Source.Tree(ctx, ws.SHA)
	if err != nil {
		return err
	}
	snap.files = selectFiles(tree, ws.Focus)
	wanted := make(map[string]bool, len(snap.files))
	for _, f := range snap.files {
		wanted[f.OID] = true
	}
	if err := ws.Source.FetchBlobs(ctx, ws.SHA, wanted); err != nil {
		return err
	}
	fetched()
	if err := x.scanMissing(ctx, ws, snap.files); err != nil {
		return err
	}
	snap.syms = make([]*fileSymbols, len(snap.files))
	snap.defs = map[string][]place{}
	x.mu.Lock()
	for i, f := range snap.files {
		snap.syms[i] = x.blobs[f.OID]
	}
	x.mu.Unlock()
	for i, syms := range snap.syms {
		if syms == nil {
			continue
		}
		for _, d := range syms.defs {
			if _, seen := snap.defs[d.name]; !seen {
				snap.names = append(snap.names, d.name)
			}
			snap.defs[d.name] = append(snap.defs[d.name], place{i, d})
		}
	}
	return nil
}

func selectFiles(tree []core.TreeEntry, focus []string) []core.TreeEntry {
	files := slices.DeleteFunc(slices.Clone(tree), func(f core.TreeEntry) bool {
		return languageOf(f.Path) == "" || strings.Contains(f.Path, ".min.")
	})
	if len(files) > manyFiles {
		langs := map[lang]bool{}
		for _, p := range focus {
			langs[languageOf(p)] = true
		}
		files = slices.DeleteFunc(files, func(f core.TreeEntry) bool { return !langs[languageOf(f.Path)] })
	}
	return files[:min(len(files), maxFiles)]
}

func (x *Index) scanMissing(ctx context.Context, ws codeintel.Workspace, files []core.TreeEntry) error {
	var todo []core.TreeEntry
	seen := map[string]bool{}
	x.mu.Lock()
	for _, f := range files {
		if x.blobs[f.OID] == nil && !seen[f.OID] {
			seen[f.OID] = true
			todo = append(todo, f)
		}
	}
	x.mu.Unlock()
	return readParallel(ctx, ws.Source, todo, func(f core.TreeEntry, data []byte) {
		syms := scanFile(languageOf(f.Path), data)
		x.mu.Lock()
		x.blobs[f.OID] = syms
		x.mu.Unlock()
	})
}

// readParallel calls fn from several goroutines at once.
func readParallel(ctx context.Context, src codeintel.Source, files []core.TreeEntry, fn func(core.TreeEntry, []byte)) error {
	batches := make(chan []core.TreeEntry)
	var wg sync.WaitGroup
	var once sync.Once
	var firstErr error
	for range min(workers, len(files)/readBatch+1) {
		wg.Go(func() {
			for batch := range batches {
				oids := make([]string, len(batch))
				for i, f := range batch {
					oids[i] = f.OID
				}
				if err := src.ReadBlobs(ctx, oids, maxBlobSize, func(i int, data []byte) { fn(batch[i], data) }); err != nil {
					once.Do(func() { firstErr = err })
				}
			}
		})
	}
	for batch := range slices.Chunk(files, readBatch) {
		batches <- batch
	}
	close(batches)
	wg.Wait()
	return firstErr
}

func scanFile(l lang, data []byte) *fileSymbols {
	syms := &fileSymbols{}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return syms
	}
	s := scanner{lang: l}
	words := map[uint32]struct{}{}
	no := 0
	for line := range bytes.Lines(data) {
		no++
		line = bytes.TrimRight(line, "\r\n")
		s.line(no, line)
		for i := 0; i < len(line); {
			if !isIdentByte(line[i]) {
				i++
				continue
			}
			start := i
			for i < len(line) && isIdentByte(line[i]) {
				i++
			}
			words[hashWord(line[start:i])] = struct{}{}
		}
	}
	syms.defs = slices.Clip(s.defs)
	syms.words = make([]uint32, 0, len(words))
	for w := range words {
		syms.words = append(syms.words, w)
	}
	slices.Sort(syms.words)
	return syms
}

func (x *Index) wait(ctx context.Context, ws codeintel.Workspace) (*snapshot, error) {
	snap := x.start(ws)
	select {
	case <-snap.done:
		return snap, snap.err
	case <-ctx.Done():
		return nil, errors.New("the code index is still being built")
	}
}

func (x *Index) Definition(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) ([]core.Location, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return nil, err
	}
	places := snap.rank(q)
	if len(places) > 0 && (q.Qualifier != "" || snap.files[places[0].file].Path == q.Path) {
		return x.locations(ctx, ws, snap, places)
	}
	local, err := x.localDefinition(ctx, ws, snap, q, len(places) == 0)
	if err != nil {
		return nil, err
	}
	if local != nil {
		return []core.Location{*local}, nil
	}
	return x.locations(ctx, ws, snap, places)
}

func (s *snapshot) rank(q core.CodeQuery) []place {
	from := languageOf(q.Path)
	type scored struct {
		place
		score int
	}
	var found []scored
	for _, p := range s.defs[q.Word] {
		file := s.files[p.file].Path
		if from != "" && languageOf(file) != from {
			continue
		}
		score := 2 * commonDirs(file, q.Path)
		if file == q.Path {
			score += 100
		} else if path.Dir(file) == path.Dir(q.Path) {
			score += 40
		}
		if q.Qualifier != "" && qualifies(file, q.Qualifier) {
			score += 60
		}
		if p.kind == "declaration" || p.kind == "extension" {
			score -= 30
		}
		if isTestPath(file) && !isTestPath(q.Path) {
			score -= 50
		}
		if strings.Contains(file, "vendor/") || strings.Contains(file, "node_modules/") || strings.Contains(file, "third_party/") {
			score -= 20
		}
		found = append(found, scored{p, score})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	out := make([]place, len(found))
	for i, f := range found {
		out[i] = f.place
	}
	return out
}

// qualifies reports whether a file plausibly defines the package, module or
// type named by the qualifier.
func qualifies(file, qualifier string) bool {
	stem := strings.TrimSuffix(path.Base(file), path.Ext(file))
	return strings.EqualFold(path.Base(path.Dir(file)), qualifier) || strings.EqualFold(stem, qualifier)
}

func isTestPath(p string) bool {
	return strings.Contains(p, "test") || strings.Contains(p, "spec") || strings.Contains(p, "mock")
}

func commonDirs(a, b string) int {
	as, bs := strings.Split(path.Dir(a), "/"), strings.Split(path.Dir(b), "/")
	n := 0
	for n < len(as) && n < len(bs) && as[n] == bs[n] {
		n++
	}
	return n
}

// localDefinition finds variables and parameters, which the index leaves out.
func (x *Index) localDefinition(ctx context.Context, ws codeintel.Workspace, snap *snapshot, q core.CodeQuery, anyMention bool) (*core.Location, error) {
	i := slices.IndexFunc(snap.files, func(f core.TreeEntry) bool { return f.Path == q.Path })
	if i < 0 {
		return nil, nil
	}
	var assigned, mentioned *core.Location
	word := []byte(q.Word)
	err := ws.Source.ReadBlobs(ctx, []string{snap.files[i].OID}, maxBlobSize, func(_ int, data []byte) {
		no := 0
		for line := range bytes.Lines(data) {
			no++
			if no > q.Line {
				break
			}
			for _, col := range occurrences(line, word) {
				if no == q.Line && utf16Column(line, col) >= q.Column {
					continue
				}
				loc := &core.Location{Path: q.Path, Line: no, Column: utf16Column(line, col), Text: preview(line), Kind: "local"}
				if binds(line, col, len(word)) {
					assigned = loc
				}
				if mentioned == nil {
					mentioned = loc
				}
			}
		}
	})
	if assigned == nil && anyMention {
		assigned = mentioned
	}
	return assigned, err
}

// binds reports whether the word at col is introduced there, as in "x := 1", "let x" or "for x in".
func binds(line []byte, col, size int) bool {
	before := bytes.TrimRight(line[:col], " \t")
	after := bytes.TrimLeft(line[col+size:], " \t")
	if bytes.HasSuffix(before, []byte(".")) {
		return false
	}
	for _, kw := range []string{"let", "const", "var", "val", "mut", "for", "as", "auto"} {
		if bytes.HasSuffix(before, []byte(kw)) && (len(before) == len(kw) || !isIdentByte(before[len(before)-len(kw)-1])) {
			return true
		}
	}
	if bytes.HasPrefix(after, []byte(":=")) || bytes.HasPrefix(after, []byte(", ")) && bytes.Contains(after, []byte(":=")) {
		return true
	}
	return len(before) == 0 && len(after) > 1 && after[0] == '=' && after[1] != '='
}

func (x *Index) locations(ctx context.Context, ws codeintel.Workspace, snap *snapshot, places []place) ([]core.Location, error) {
	places = places[:min(len(places), 50)]
	out := make([]core.Location, len(places))
	oids := make([]string, len(places))
	for i, p := range places {
		oids[i] = snap.files[p.file].OID
		out[i] = core.Location{Path: snap.files[p.file].Path, Line: p.line, Column: p.column, Kind: p.kind}
	}
	err := ws.Source.ReadBlobs(ctx, oids, maxBlobSize, func(i int, data []byte) {
		if line := lineAt(data, places[i].line); line != nil {
			out[i].Text = preview(line)
			out[i].Column = utf16Column(line, places[i].column)
		}
	})
	return out, err
}

func (x *Index) References(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) ([]core.Location, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return nil, err
	}
	hash := hashWord([]byte(q.Word))
	var files []core.TreeEntry
	for i, syms := range snap.syms {
		if syms == nil {
			continue
		}
		if _, ok := slices.BinarySearch(syms.words, hash); ok {
			files = append(files, snap.files[i])
		}
	}
	defined := map[core.Location]string{}
	for _, p := range snap.defs[q.Word] {
		defined[core.Location{Path: snap.files[p.file].Path, Line: p.line}] = p.kind
	}
	word := []byte(q.Word)
	return collect(ctx, ws.Source, files, q.Path, func(line []byte) int {
		if at := occurrences(line, word); len(at) > 0 {
			return at[0]
		}
		return -1
	}, func(loc *core.Location) {
		loc.Kind = defined[core.Location{Path: loc.Path, Line: loc.Line}]
	}, 2000)
}

// SearchText finds a literal string in all indexed files, ignoring case unless
// the text contains an uppercase letter.
func (x *Index) SearchText(ctx context.Context, ws codeintel.Workspace, text string) ([]core.Location, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return nil, err
	}
	needle := []byte(text)
	exact := strings.ToLower(text) != text
	return collect(ctx, ws.Source, snap.files, "", func(line []byte) int {
		if exact {
			return bytes.Index(line, needle)
		}
		return bytes.Index(bytes.ToLower(line), needle)
	}, func(*core.Location) {}, maxTextMatches)
}

func collect(ctx context.Context, src codeintel.Source, files []core.TreeEntry, near string, match func([]byte) int, finish func(*core.Location), limit int) ([]core.Location, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	out := []core.Location{}
	err := readParallel(ctx, src, files, func(f core.TreeEntry, data []byte) {
		no := 0
		var found []core.Location
		for line := range bytes.Lines(data) {
			no++
			if col := match(line); col >= 0 {
				loc := core.Location{Path: f.Path, Line: no, Column: utf16Column(line, col), Text: preview(line)}
				finish(&loc)
				found = append(found, loc)
			}
		}
		if len(found) == 0 {
			return
		}
		mu.Lock()
		out = append(out, found...)
		if len(out) > limit {
			cancel()
		}
		mu.Unlock()
	})
	if err != nil && len(out) <= limit {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Path == near) != (b.Path == near) {
			return a.Path == near
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return out[:min(len(out), limit)], nil
}

func (x *Index) Hover(ctx context.Context, ws codeintel.Workspace, q core.CodeQuery) (core.Hover, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return core.Hover{}, err
	}
	places := snap.rank(q)
	if len(places) == 0 {
		return core.Hover{}, nil
	}
	var hover core.Hover
	target := places[0]
	file := snap.files[target.file]
	err = ws.Source.ReadBlobs(ctx, []string{file.OID}, maxBlobSize, func(_ int, data []byte) {
		lines := strings.Split(string(data), "\n")
		at := target.line - 1
		first := at
		for first > 0 && isComment(languageOf(file.Path), []byte(strings.TrimSpace(lines[first-1])+" ")) {
			first--
		}
		hover.Docs = strings.TrimSpace(strings.Join(lines[first:at], "\n"))
		hover.Signature = strings.TrimRight(strings.TrimSpace(lines[at]), " {")
	})
	return hover, err
}

// Symbols finds definitions by fuzzy name, best match first.
func (x *Index) Symbols(ctx context.Context, ws codeintel.Workspace, query string, limit int) ([]core.Symbol, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return nil, err
	}
	type scored struct {
		name  string
		score int
	}
	var hits []scored
	for _, name := range snap.names {
		if s := fuzzyScore(query, name); s > 0 {
			hits = append(hits, scored{name, s})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].name < hits[j].name
	})
	out := []core.Symbol{}
	for _, h := range hits {
		for _, p := range snap.defs[h.name] {
			if len(out) == limit {
				return out, nil
			}
			out = append(out, core.Symbol{Name: h.name, Location: core.Location{Path: snap.files[p.file].Path, Line: p.line, Column: p.column, Kind: p.kind}})
		}
	}
	return out, nil
}

func fuzzyScore(query, name string) int {
	q, n := strings.ToLower(query), strings.ToLower(name)
	switch {
	case q == n:
		return 1000
	case strings.HasPrefix(n, q):
		return 800 - len(n)
	case strings.Contains(n, q):
		return 500 - len(n)
	}
	i := 0
	for j := 0; j < len(n) && i < len(q); j++ {
		if n[j] == q[i] {
			i++
		}
	}
	if i < len(q) {
		return 0
	}
	return max(1, 200-len(n))
}

func occurrences(line, word []byte) []int {
	var out []int
	for from := 0; ; {
		i := bytes.Index(line[from:], word)
		if i < 0 {
			return out
		}
		at, end := from+i, from+i+len(word)
		if (at == 0 || !isIdentByte(line[at-1])) && (end == len(line) || !isIdentByte(line[end])) {
			out = append(out, at)
		}
		from = end
	}
}

func lineAt(data []byte, no int) []byte {
	i := 0
	for line := range bytes.Lines(data) {
		i++
		if i == no {
			return line
		}
	}
	return nil
}

func preview(line []byte) string {
	text := strings.TrimSpace(strings.ToValidUTF8(string(line), "?"))
	if len(text) > 240 {
		cut := 240
		for !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + "…"
	}
	return text
}

func utf16Column(line []byte, col int) int {
	return len(utf16.Encode([]rune(string(line[:min(col, len(line))]))))
}
