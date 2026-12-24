// Package codeintel answers "where is this defined" and "who uses this" for one
// revision of a repository. It reads the source text only, so it needs no
// compiler, no build and no configuration, and it never runs code of the repository.
package codeintel

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	maxBlobSize  = 1 << 20
	manyFiles    = 25_000
	maxFiles     = 60_000
	maxManifests = 2_000
	maxSnapshots = 6
	maxLocations = 500
	readBatch    = 400
	workers      = 8
)

// Source gives access to the files of a repository.
type Source interface {
	Tree(ctx context.Context, sha string) ([]core.TreeEntry, error)
	FetchBlobs(ctx context.Context, sha string, wanted map[string]bool) error
	ReadBlobs(ctx context.Context, oids []string, maxSize int, fn func(i int, data []byte)) error
}

type Workspace struct {
	Repo   core.RepoRef
	SHA    string
	Source Source
	// Focus lists the paths under review. In a very large repository, only their languages get indexed.
	Focus []string
}

func (w Workspace) Key() string { return w.Repo.Key() + "@" + w.SHA }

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

	byPath map[string]int
	byName map[string][]int
	dirs   map[string][]int
	owners map[string]bool
	// goModules maps the folders with a go.mod file to the names of the modules.
	goModules map[string]string
	// jsPackages maps the names in package.json files to their folders.
	jsPackages map[string]string
}

// New creates an index. notify receives progress and may be called from any goroutine.
func New(notify func(core.RepoStatus)) *Index {
	return &Index{notify: notify, snapshots: map[string]*snapshot{}, blobs: map[string]*fileSymbols{}}
}

// Prepare starts to read a revision in the background.
func (x *Index) Prepare(ws Workspace) { x.start(ws) }

func (x *Index) Ready(ws Workspace) bool {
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

// Forget drops the revisions of a repository. The next question reads them again.
func (x *Index) Forget(ref core.RepoRef) {
	x.mu.Lock()
	defer x.mu.Unlock()
	prefix := Workspace{Repo: ref}.Key()
	x.recent = slices.DeleteFunc(x.recent, func(key string) bool {
		if !strings.HasPrefix(key, prefix) {
			return false
		}
		delete(x.snapshots, key)
		return true
	})
}

func (x *Index) start(ws Workspace) *snapshot {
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

func (x *Index) build(ws Workspace, snap *snapshot) {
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

func (x *Index) load(ctx context.Context, ws Workspace, snap *snapshot, fetched func()) error {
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
	snap.byPath, snap.byName = make(map[string]int, len(snap.files)), map[string][]int{}
	snap.dirs, snap.owners = map[string][]int{}, map[string]bool{}
	for i, f := range snap.files {
		snap.byPath[f.Path] = i
		base, dir := path.Base(f.Path), path.Dir(f.Path)
		snap.byName[base] = append(snap.byName[base], i)
		snap.dirs[dir] = append(snap.dirs[dir], i)
	}
	if err := snap.readManifests(ctx, ws, tree); err != nil {
		return err
	}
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
			if d.owner != "" {
				snap.owners[d.owner] = true
			}
			snap.defs[d.name] = append(snap.defs[d.name], place{i, d})
		}
	}
	return nil
}

// readManifests finds out which packages the repository itself contains.
func (s *snapshot) readManifests(ctx context.Context, ws Workspace, tree []core.TreeEntry) error {
	s.goModules, s.jsPackages = map[string]string{}, map[string]string{}
	files := slices.DeleteFunc(slices.Clone(tree), func(f core.TreeEntry) bool {
		name := path.Base(f.Path)
		return name != "go.mod" && name != "package.json" || strings.Contains(f.Path, "node_modules/")
	})
	if len(files) == 0 {
		return nil
	}
	files = files[:min(len(files), maxManifests)]
	oids := make([]string, len(files))
	wanted := map[string]bool{}
	for i, f := range files {
		oids[i] = f.OID
		wanted[f.OID] = true
	}
	if err := ws.Source.FetchBlobs(ctx, ws.SHA, wanted); err != nil {
		return err
	}
	return ws.Source.ReadBlobs(ctx, oids, maxBlobSize, func(i int, data []byte) {
		dir := path.Dir(files[i].Path)
		if path.Base(files[i].Path) == "package.json" {
			var manifest struct{ Name string }
			if json.Unmarshal(data, &manifest) == nil && manifest.Name != "" {
				s.jsPackages[manifest.Name] = dir
			}
			return
		}
		for line := range bytes.Lines(data) {
			if name, ok := bytes.CutPrefix(line, []byte("module ")); ok {
				s.goModules[dir] = strings.Trim(string(bytes.TrimSpace(name)), `"`)
				return
			}
		}
	})
}

func (s *snapshot) defsOf(file int) []definition {
	if s.syms[file] == nil {
		return nil
	}
	return s.syms[file].defs
}

// defAt returns the definition that a file has at a place, or nil.
func (s *snapshot) defAt(file int, at spot) *definition {
	defs := s.defsOf(file)
	i := sort.Search(len(defs), func(i int) bool { return defs[i].line > at.line })
	for ; i < len(defs) && defs[i].line == at.line+1; i++ {
		if defs[i].column == at.col {
			return &defs[i]
		}
	}
	return nil
}

func (s *snapshot) isOwner(name string) bool { return s.owners[name] }

// ownerAt returns the type whose code a line is part of.
func (s *snapshot) ownerAt(file, line int) string {
	name := ""
	for _, d := range s.defsOf(file) {
		if d.line > line {
			break
		}
		if d.kind == "class" || d.kind == "struct" || d.kind == "interface" || d.kind == "trait" || d.kind == "enum" || d.kind == "object" || d.kind == "record" {
			name = d.name
		} else if d.owner != "" {
			name = d.owner
		}
	}
	return name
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

func (x *Index) scanMissing(ctx context.Context, ws Workspace, files []core.TreeEntry) error {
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
func readParallel(ctx context.Context, src Source, files []core.TreeEntry, fn func(core.TreeEntry, []byte)) error {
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
	for line := range bytes.Lines(blanked(l, data)) {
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

func (x *Index) wait(ctx context.Context, ws Workspace) (*snapshot, error) {
	snap := x.start(ws)
	select {
	case <-snap.done:
		return snap, snap.err
	case <-ctx.Done():
		return nil, errors.New("the code index is still being built")
	}
}

func (x *Index) Definition(ctx context.Context, ws Workspace, q core.CodeQuery) (core.CodeAnswer, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	r := newResolver(ctx, ws, snap)
	return core.CodeAnswer{Locations: r.locations(r.answer(q))}, nil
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

// References finds the places whose definition is the same as that of the name in question.
func (x *Index) References(ctx context.Context, ws Workspace, q core.CodeQuery) (core.CodeAnswer, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	return newResolver(ctx, ws, snap).references(q)
}

// SearchText finds a literal string in all indexed files, ignoring case unless
// the text contains an uppercase letter.
func (x *Index) SearchText(ctx context.Context, ws Workspace, text string) (core.CodeAnswer, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return core.CodeAnswer{}, err
	}
	needle := []byte(text)
	exact := strings.ToLower(text) != text
	return collect(ctx, ws.Source, snap.files, "", func(f core.TreeEntry, data []byte) []core.Location {
		var found []core.Location
		no := 0
		for line := range bytes.Lines(data) {
			no++
			in := line
			if !exact {
				in = bytes.ToLower(line)
			}
			if col := bytes.Index(in, needle); col >= 0 {
				found = append(found, core.Location{Path: f.Path, Line: no, Column: utf16Column(line, col), Text: preview(line)})
			}
		}
		return found
	})
}

// collect gathers places from many files until there are more than anyone reads. The file at `near` comes first.
func collect(ctx context.Context, src Source, files []core.TreeEntry, near string, search func(core.TreeEntry, []byte) []core.Location) (core.CodeAnswer, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	out := []core.Location{}
	err := readParallel(ctx, src, files, func(f core.TreeEntry, data []byte) {
		if ctx.Err() != nil {
			return
		}
		found := search(f, data)
		mu.Lock()
		defer mu.Unlock()
		out = append(out, found...)
		if len(out) > maxLocations {
			cancel()
		}
	})
	if err != nil && len(out) <= maxLocations {
		return core.CodeAnswer{}, err
	}
	slices.SortFunc(out, func(a, b core.Location) int {
		if (a.Path == near) != (b.Path == near) {
			if a.Path == near {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return core.CodeAnswer{Locations: out[:min(len(out), maxLocations)], Truncated: len(out) > maxLocations}, nil
}

func (x *Index) Hover(ctx context.Context, ws Workspace, q core.CodeQuery) (core.Hover, error) {
	snap, err := x.wait(ctx, ws)
	if err != nil {
		return core.Hover{}, err
	}
	r := newResolver(ctx, ws, snap)
	found := r.answer(q)
	if len(found) == 0 || found[0].kind == "module" {
		return core.Hover{}, nil
	}
	src, at := r.open(found[0].file), found[0].line
	first := at
	for first > 0 && isComment(src.lang, append(bytes.TrimSpace(src.raw[first-1]), ' ')) {
		first--
	}
	return core.Hover{
		Docs:      string(bytes.TrimSpace(bytes.Join(src.raw[first:at], []byte("\n")))),
		Signature: strings.TrimRight(string(bytes.TrimSpace(src.raw[at])), " {"),
	}, nil
}

// Symbols finds definitions by fuzzy name, best match first.
// Symbols finds definitions by a part of their name. It leaves out fields, because they would bury the rest.
func (x *Index) Symbols(ctx context.Context, ws Workspace, query string, limit int) ([]core.Symbol, error) {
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
			if p.kind == "field" {
				continue
			}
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
