package codeintel

import (
	"bytes"
	"context"
	"iter"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
)

// maxSteps limits how many declarations the resolver follows to learn the type of a value.
const maxSteps = 60

type budget struct{ steps int }

func (b *budget) spend() bool {
	b.steps--
	return b.steps >= 0
}

// target is where a name is introduced: a definition of the index or a local name.
type target struct {
	file int
	spot
	kind string
}

// resolver answers questions about one snapshot and keeps the files it has read.
type resolver struct {
	ctx  context.Context
	ws   Workspace
	snap *snapshot

	mu    sync.Mutex
	texts map[int]*source
}

type source struct {
	*text
	imports *imports
}

func newResolver(ctx context.Context, ws Workspace, snap *snapshot) *resolver {
	return &resolver{ctx: ctx, ws: ws, snap: snap, texts: map[int]*source{}}
}

func (r *resolver) add(file int, data []byte) *source {
	t := readText(r.snap.files[file].Path, data)
	src := &source{t, t.imports()}
	r.mu.Lock()
	r.texts[file] = src
	r.mu.Unlock()
	return src
}

func (r *resolver) open(file int) *source {
	r.mu.Lock()
	src := r.texts[file]
	r.mu.Unlock()
	if src != nil {
		return src
	}
	var data []byte
	_ = r.ws.Source.ReadBlobs(r.ctx, []string{r.snap.files[file].OID}, maxBlobSize, func(_ int, d []byte) { data = bytes.Clone(d) })
	return r.add(file, data)
}

// use is one place where a name occurs.
type use struct {
	file int
	src  *source
	word string
	spot
}

func memberKind(kind string) bool { return kind == "field" || kind == "method" }

// receiver returns the place of the name before the dot. member is false if
// there is no dot, and the place is missing if the dot follows an expression.
func (u use) receiver() (at *use, member bool) {
	line := u.src.code[u.line]
	before := bytes.TrimRight(line[:min(u.col, len(line))], " \t")
	switch {
	case bytes.HasSuffix(before, []byte("...")), bytes.HasSuffix(before, []byte("..")):
		return nil, false
	case bytes.HasSuffix(before, []byte("?.")), bytes.HasSuffix(before, []byte("->")) && (u.src.lang == langC || u.src.lang == langPHP), bytes.HasSuffix(before, []byte("::")):
		before = before[:len(before)-2]
	case bytes.HasSuffix(before, []byte("!.")):
		before = before[:len(before)-2]
	case bytes.HasSuffix(before, []byte(".")):
		before = before[:len(before)-1]
	default:
		return nil, false
	}
	line, no := before, u.line
	if len(bytes.TrimSpace(line)) == 0 {
		for no--; no >= 0 && u.src.indent[no] == blankLine; no-- {
		}
		if no < 0 {
			return nil, true
		}
		line = bytes.TrimRight(u.src.code[no], " \t\r")
	}
	end := len(line)
	if end > 0 && (line[end-1] == ')' || line[end-1] == ']') {
		end = openingBracket(line)
	}
	start := end
	for start > 0 && isIdentByte(line[start-1]) {
		start--
	}
	if start == end {
		return nil, true
	}
	return &use{u.file, u.src, string(line[start:end]), spot{no, start}}, true
}

// openingBracket finds the bracket that the last byte of the line closes.
func openingBracket(line []byte) int {
	depth := 0
	for i := len(line) - 1; i >= 0; i-- {
		switch line[i] {
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return 0
}

// isKey reports names that label a value, as in "Name: x" of a literal or name={x} of an element.
func (u use) isKey() bool {
	line := u.src.code[u.line]
	before := bytes.TrimSpace(line[:u.col])
	after := bytes.TrimLeft(line[min(u.col+len(u.word), len(line)):], " \t")
	switch u.src.lang {
	case langGo, langJS:
		if len(after) == 0 || after[0] != ':' || len(after) > 1 && after[1] == '=' {
			return u.src.lang == langJS && len(after) > 0 && after[0] == '=' && u.elementName() != nil
		}
		return !bytes.HasPrefix(before, []byte("case")) && (len(before) == 0 || before[len(before)-1] == '{' || before[len(before)-1] == ',')
	case langPython:
		return len(after) > 1 && after[0] == '=' && after[1] != '=' && (len(before) == 0 || before[len(before)-1] == '(' || before[len(before)-1] == ',')
	}
	return false
}

// elementName finds the element whose attribute this is.
func (u use) elementName() *use {
	depth := 0
	for no := u.line; no >= 0 && u.line-no < 40; no-- {
		line := u.src.code[no]
		end := len(line)
		if no == u.line {
			end = u.col
		}
		for i := end - 1; i >= 0; i-- {
			switch line[i] {
			case '}', ')':
				depth++
			case '{', '(':
				depth--
				if depth < 0 {
					return nil
				}
			case '>', ';':
				if depth == 0 && (i == 0 || line[i-1] != '=') {
					return nil
				}
			case '<':
				if depth == 0 && i+1 < len(line) && isIdentByte(line[i+1]) {
					stop := i + 1
					for stop < len(line) && isIdentByte(line[stop]) {
						stop++
					}
					return &use{u.file, u.src, string(line[i+1 : stop]), spot{no, i + 1}}
				}
			}
		}
	}
	return nil
}

// literalOwner finds the name before the bracket that encloses a key, as T in "T{Name: x}".
func (u use) literalOwner() *use {
	depth := 0
	for no := u.line; no >= 0 && u.line-no < 200; no-- {
		line := u.src.code[no]
		end := len(line)
		if no == u.line {
			end = u.col
		}
		for i := end - 1; i >= 0; i-- {
			switch line[i] {
			case '}', ')', ']':
				depth++
			case '{', '(', '[':
				depth--
				if depth >= 0 {
					continue
				}
				depth = 0
				stop := len(bytes.TrimRight(line[:i], " \t"))
				start := stop
				for start > 0 && isIdentByte(line[start-1]) {
					start--
				}
				if start < stop && !bytes.Equal(line[start:stop], []byte("return")) {
					return &use{u.file, u.src, string(line[start:stop]), spot{no, start}}
				}
				if declared := declaredBefore(line[:stop]); declared.end > 0 {
					return &use{u.file, u.src, string(line[declared.start:declared.end]), spot{no, declared.start}}
				}
			}
		}
	}
	return nil
}

// declaredBefore returns the variable in "const x: T =", or the type if there is one.
func declaredBefore(line []byte) span {
	before, ok := bytes.CutSuffix(line, []byte("="))
	if !ok {
		return span{}
	}
	words := identifiers(before, nil)
	if len(words) == 0 {
		return span{}
	}
	return words[len(words)-1]
}

// find returns where a name comes from, best match first. sure is false if the
// answer is a guess by name alone.
func (r *resolver) find(u use, left *budget) (found []target, sure bool) {
	if !left.spend() {
		return nil, false
	}
	receiver, member := u.receiver()
	if member {
		return r.member(u, receiver, left)
	}
	if u.isKey() {
		if found := r.key(u, left); len(found) > 0 {
			return found, true
		}
		if u.src.lang == langGo {
			if found, _ := r.global(u); len(found) > 0 {
				return found, true
			}
		}
		fields := r.candidates(u, func(p place) bool { return p.kind == "field" })
		if u.src.lang == langGo || u.src.lang == langJS {
			return r.targets(rank(r.snap, fields, r.snap.files[u.file].Path, "")), false
		}
	}
	if b, ok := u.src.binding(u.word, u.spot); ok && (!b.file || u.src.lang != langGo) {
		if _, isImport := u.src.imports.names[u.word]; !isImport || !b.file {
			return []target{r.local(u.file, b.spot)}, true
		}
	}
	return r.global(u)
}

func (r *resolver) local(file int, at spot) target {
	if d := r.snap.defAt(file, at); d != nil {
		return target{file, at, d.kind}
	}
	return target{file, at, "local"}
}

func (r *resolver) targets(places []place) []target {
	out := make([]target, len(places))
	for i, p := range places {
		out[i] = target{p.file, spot{p.line - 1, p.column}, p.kind}
	}
	return out
}

func (r *resolver) candidates(u use, keep func(place) bool) []place {
	var out []place
	for _, p := range r.snap.defs[u.word] {
		if languageOf(r.snap.files[p.file].Path) == u.src.lang && keep(p) {
			out = append(out, p)
		}
	}
	return out
}

// global finds names that the whole file or package sees.
func (r *resolver) global(u use) ([]target, bool) {
	from := r.snap.files[u.file].Path
	outer := func(p place) bool { return !memberKind(p.kind) }
	switch u.src.lang {
	case langGo:
		if im, ok := u.src.imports.names[u.word]; ok {
			return []target{{u.file, im.spot, "import"}}, true
		}
		places := r.candidates(u, func(p place) bool {
			return outer(p) && path.Dir(r.snap.files[p.file].Path) == path.Dir(from)
		})
		for _, module := range u.src.imports.open {
			places = append(places, r.inModule(u, module, u.word)...)
		}
		return r.targets(rank(r.snap, places, from, "")), true
	case langJS, langPython:
		if own := r.candidates(u, func(p place) bool { return p.file == u.file && !p.nested && outer(p) }); len(own) > 0 {
			return r.targets(own), true
		}
		im, ok := u.src.imports.names[u.word]
		for _, other := range u.src.imports.names {
			if !ok && other.name == u.word && other.line == u.line {
				im, ok = other, true
			}
		}
		if !ok {
			var places []place
			for _, module := range u.src.imports.open {
				places = append(places, r.inModule(u, module, u.word)...)
			}
			return r.targets(places), true
		}
		here := []target{{u.file, im.spot, "import"}}
		if im.name == "" {
			if files, known := r.snap.moduleFiles(u.src.lang, from, im.module); known && len(files) == 1 {
				return []target{{files[0], spot{}, "module"}}, true
			}
			return here, true
		}
		if places := r.inModule(u, im.module, im.name); len(places) > 0 {
			return r.targets(places), true
		}
		if u.src.lang == langPython {
			if files, known := r.snap.moduleFiles(langPython, from, strings.TrimSuffix(im.module, ".")+"."+im.name); known {
				return []target{{files[0], spot{}, "module"}}, true
			}
		}
		return here, true
	}
	places := r.candidates(u, func(p place) bool { return true })
	return r.targets(rank(r.snap, places, from, "", r.importLines(u)...)), false
}

// importLines returns the parts of the import statements that mention the word, as ["a", "b"] for "import a.b.Word".
func (r *resolver) importLines(u use) []string {
	var out []string
	for i, line := range u.src.code {
		if len(out) > 0 || i > 400 {
			break
		}
		trimmed := bytes.TrimSpace(line)
		for _, kw := range []string{"import ", "use ", "using ", "pub use "} {
			if bytes.HasPrefix(trimmed, []byte(kw)) && slices.ContainsFunc(identifiers(trimmed, nil), func(sp span) bool { return string(trimmed[sp.start:sp.end]) == u.word }) {
				for _, sp := range identifiers(trimmed, nil) {
					out = append(out, string(trimmed[sp.start:sp.end]))
				}
			}
		}
	}
	return out
}

// inModule finds a name that a module exports, also if the module takes it from another one.
func (r *resolver) inModule(u use, module, name string) []place {
	return r.exported(u.src.lang, r.snap.files[u.file].Path, module, name, 5)
}

func (r *resolver) exported(l lang, from, module, name string, hops int) []place {
	files, known := r.snap.moduleFiles(l, from, module)
	if !known {
		return nil
	}
	return r.exportedFrom(l, files, name, hops)
}

func (r *resolver) exportedFrom(l lang, files []int, name string, hops int) []place {
	if hops <= 0 {
		return nil
	}
	var out []place
	for _, file := range files {
		for _, p := range r.snap.defsOf(file) {
			if p.name == name && !p.nested && !memberKind(p.kind) {
				out = append(out, place{file, p})
			}
		}
	}
	if len(out) > 0 || l == langGo {
		return out
	}
	for _, file := range files {
		if own := r.open(file).imports.exports[name]; own != "" && own != name {
			return r.exportedFrom(l, []int{file}, own, hops-1)
		}
	}
	for _, file := range files {
		if at := r.open(file).topLevel(name); at != nil {
			return []place{{file, definition{name: name, kind: "constant", line: at.line + 1, column: at.col}}}
		}
	}
	for _, file := range files {
		im := r.open(file).imports
		if via, ok := im.names[name]; ok && via.name != "" {
			out = append(out, r.exported(l, r.snap.files[file].Path, via.module, via.name, hops-1)...)
		}
		for _, module := range im.open {
			if len(out) > 0 {
				break
			}
			out = append(out, r.exported(l, r.snap.files[file].Path, module, name, hops-1)...)
		}
	}
	return out
}

// topLevel finds names that a file introduces together, as in "export const [a, setA] = f()".
func (t *text) topLevel(name string) *spot {
	for i := range t.code {
		if t.indent[i] == 0 && t.mentions(i, name) {
			if b := t.unit(i, t.closeLine(i)).bind(t.lang, name, nil, false); b != nil {
				return &b.spot
			}
		}
	}
	return nil
}

// key finds the field that a label of a literal or an attribute of an element names.
func (r *resolver) key(u use, left *budget) []target {
	owner := u.literalOwner()
	if u.src.lang == langJS {
		if element := u.elementName(); element != nil {
			owner = element
		}
	}
	if owner == nil {
		return nil
	}
	if u.src.lang != langGo {
		origins, _ := r.find(*owner, left)
		for _, t := range origins[:min(len(origins), 2)] {
			if found := r.parameterMember(u, t, left); len(found) > 0 {
				return found
			}
		}
	}
	found, _ := r.memberOf(u, owner, left)
	return found
}

// parameterMember finds a member of what a function takes, as the attributes of a component.
func (r *resolver) parameterMember(u use, t target, left *budget) []target {
	src := r.open(t.file)
	if t.kind == "module" || t.kind == "import" || src.indent[t.line] == blankLine {
		return nil
	}
	head := src.unit(t.line, src.closeLine(t.line))
	open := slices.IndexFunc(head.tokens, func(tok token) bool { return tok.s == "(" && t.spot.before(tok.spot) })
	if open < 0 || head.match[open] < 0 {
		return nil
	}
	if src.lang == langPython {
		for i := open + 1; i < head.match[open]; i++ {
			if head.at(i) == u.word && isOneOf(head.at(i-1), "(", ",", "*") && head.around(i) == open {
				return []target{{t.file, head.tokens[i].spot, "local"}}
			}
		}
		return nil
	}
	typed := false
	for i := open + 1; i < head.match[open]; i++ {
		tok := head.tokens[i]
		switch {
		case tok.s == ":" && head.around(i) == open:
			typed = true
		case tok.s == "," && head.around(i) == open:
			typed = false
		case typed && tok.s == u.word && isOneOf(head.at(i+1), ":", "?", "(") && isOneOf(head.at(i-1), "{", ";", ","):
			return []target{{t.file, tok.spot, "field"}}
		case typed && tok.word && !notTypeNames[tok.s]:
			if found, sure := r.memberOf(u, &use{t.file, src, tok.s, tok.spot}, left); sure && len(found) > 0 {
				return found
			}
		}
	}
	return nil
}

func (r *resolver) member(u use, receiver *use, left *budget) ([]target, bool) {
	from := r.snap.files[u.file].Path
	if receiver != nil {
		if found, sure := r.memberOf(u, receiver, left); sure {
			return found, true
		}
	}
	places := r.candidates(u, func(p place) bool {
		return memberKind(p.kind) || u.src.lang != langGo && u.src.lang != langJS && u.src.lang != langPython
	})
	qualifier := ""
	if receiver != nil {
		qualifier = receiver.word
	}
	return r.targets(rank(r.snap, places, from, qualifier)), false
}

var selfNames = set("this self cls Self static @")

// memberOf looks for the word among the members of what another name stands for.
// sure is false if the type of that name stays unknown.
func (r *resolver) memberOf(u use, of *use, left *budget) ([]target, bool) {
	if !left.spend() {
		return nil, false
	}
	l := of.src.lang
	if owner := r.snap.ownerAt(of.file, of.line+1); owner != "" {
		if of.word == "super" || of.word == "parent" || of.word == "base" {
			return r.inherited(u, []string{owner}, of.file, left)
		}
		if selfNames[of.word] {
			return r.inOwner(u, []string{owner}, of.file, left)
		}
	}
	if im, ok := of.src.imports.names[of.word]; ok && im.name == "" {
		if b, local := of.src.binding(of.word, of.spot); !local || b.file {
			from := r.snap.files[of.file].Path
			if _, known := r.snap.moduleFiles(l, from, im.module); !known {
				return nil, true
			}
			places := r.exported(l, from, im.module, u.word, 5)
			return r.targets(places), len(places) > 0
		}
	}
	found, known := r.find(*of, left)
	if known && len(found) == 0 {
		return nil, true
	}
	for _, t := range found[:min(len(found), 3)] {
		if t.kind == "import" {
			return nil, true
		}
		if in := r.inlineMember(t, u.word); in != nil {
			return []target{*in}, true
		}
		if members, sure := r.membersOf(u, t, left); sure {
			return members, true
		}
	}
	return nil, false
}

// inOwner finds the members of types by the name of the type.
func (r *resolver) inOwner(u use, owners []string, near int, left *budget) ([]target, bool) {
	places := r.candidates(u, func(p place) bool { return p.owner != "" && slices.Contains(owners, p.owner) })
	if len(places) == 0 {
		return r.promoted(u, owners, near, left)
	}
	return r.targets(rank(r.snap, places, r.snap.files[near].Path, "")), true
}

// promoted finds members that a type takes over from the types it embeds.
func (r *resolver) promoted(u use, owners []string, near int, left *budget) ([]target, bool) {
	for file := range r.nearby(near) {
		for _, d := range r.snap.defsOf(file) {
			if !d.embedded || !slices.Contains(owners, d.owner) {
				continue
			}
			src := r.open(file)
			at := use{file, src, d.name, spot{d.line - 1, d.column}}
			if found, sure := r.memberOf(u, &at, left); sure && len(found) > 0 {
				return found, true
			}
		}
	}
	return r.inherited(u, owners, near, left)
}

// inherited finds members in the types that a type extends.
func (r *resolver) inherited(u use, owners []string, near int, left *budget) ([]target, bool) {
	if u.src.lang == langGo {
		return nil, false
	}
	for _, owner := range owners {
		for _, p := range rank(r.snap, r.snap.defs[owner], r.snap.files[near].Path, "") {
			if !ownerKinds[p.kind] {
				continue
			}
			src := r.open(p.file)
			head := src.unit(p.line-1, p.line-1)
			after := false
			for i, tok := range head.tokens {
				if tok.s == "{" {
					break
				}
				if after && tok.word && !notTypeNames[tok.s] && tok.s != owner && head.at(i+1) != "=" {
					if found, sure := r.memberOf(u, &use{p.file, src, tok.s, tok.spot}, left); sure && len(found) > 0 {
						return found, true
					}
				}
				after = after || isOneOf(tok.s, "extends", "implements", "(", ":", "<") && tok.spot.col > p.column
			}
			break
		}
	}
	return nil, false
}

// nearby lists a file and the others of its folder.
func (r *resolver) nearby(file int) iter.Seq[int] {
	return func(yield func(int) bool) {
		if !yield(file) {
			return
		}
		for _, other := range r.snap.dirs[path.Dir(r.snap.files[file].Path)] {
			if other != file && !yield(other) {
				return
			}
		}
	}
}

// inlineMember finds a member in a type that is written out next to the name, as in "props: { name: string }".
func (r *resolver) inlineMember(t target, word string) *target {
	src := r.open(t.file)
	if src.lang == langGo && t.kind != "module" {
		return src.structMember(t, word)
	}
	if src.lang != langJS || t.kind == "module" || t.line >= len(src.code) || src.indent[t.line] == blankLine {
		return nil
	}
	first := t.line
	if up := src.unitAround(t.line); up.first < first {
		first = up.first
	}
	u := src.unit(first, max(src.closeLine(first), t.line))
	for i, tok := range u.tokens {
		if tok.spot != t.spot {
			continue
		}
		if u.at(i+1) != ":" {
			return nil
		}
		around := u.around(i)
		for j := i + 2; j < len(u.tokens) && (around < 0 || j != u.match[around]) && u.at(j) != "="; j++ {
			if u.at(j) == "," && u.around(j) == around {
				break
			}
			open := u.around(j)
			if u.at(j) == word && u.tokens[j].word && isOneOf(u.at(j+1), ":", "?", "(") && u.at(open) == "{" && u.around(open) == around {
				return &target{t.file, u.tokens[j].spot, "field"}
			}
		}
	}
	return nil
}

// structMember finds a field of a struct type that is written out where the variable is declared.
func (t *text) structMember(of target, word string) *target {
	if of.line >= len(t.code) || !bytes.HasSuffix(bytes.TrimSpace(t.code[of.line]), []byte("struct {")) {
		return nil
	}
	for no := of.line + 1; no < len(t.code) && t.indent[no] != t.indent[of.line]; no++ {
		if t.indent[no] != t.indent[of.line]+1 {
			continue
		}
		for _, sp := range identifiers(t.code[no], nil) {
			if string(t.code[no][sp.start:sp.end]) == word {
				return &target{of.file, spot{no, sp.start}, "field"}
			}
			if sp.end >= len(t.code[no]) || t.code[no][sp.end] != ',' {
				break
			}
		}
	}
	return nil
}

// membersOf looks at the declaration of a value or type and follows the names in it.
func (r *resolver) membersOf(u use, t target, left *budget) ([]target, bool) {
	src := r.open(t.file)
	if t.kind == "module" {
		var out []place
		for _, d := range r.snap.defsOf(t.file) {
			if d.name == u.word && !d.nested && !memberKind(d.kind) {
				out = append(out, place{t.file, d})
			}
		}
		return r.targets(out), len(out) > 0
	}
	if t.line >= len(src.code) || src.indent[t.line] == blankLine {
		return nil, false
	}
	name := src.wordAt(t.spot)
	if found, sure := r.inOwner(u, []string{name}, t.file, left); sure && t.kind != "field" && t.kind != "local" {
		return found, true
	}
	names, declared := src.typeNames(t.spot)
	if len(names) == 0 && src.lang == langJS {
		if of := r.callbackSource(t, src); of != nil {
			return r.memberOf(u, of, left)
		}
	}
	if len(names) == 0 {
		return nil, false
	}
	external := declared
	for i, of := range names {
		at := use{t.file, src, of.s, of.spot}
		if _, dotted := at.receiver(); !dotted {
			if _, isImport := src.imports.names[of.s]; isImport && src.lang == langGo {
				continue
			}
		}
		found, sure := r.memberOf(u, &at, left)
		if sure && len(found) > 0 {
			return found, true
		}
		if sure && (i == 0 || src.lang == langGo && i == 1) {
			return nil, true
		}
		if declared && r.snap.isOwner(of.s) {
			external = false
		}
	}
	return nil, external
}

var listMethods = set("map filter forEach find findIndex some every sort toSorted reduce flatMap slice reverse toReversed concat values flat")

// callbackSource finds the list whose items a callback receives, as users in "users.map((u) => u.name)".
func (r *resolver) callbackSource(t target, src *source) *use {
	u := src.unitAround(t.line)
	i := slices.IndexFunc(u.tokens, func(tok token) bool { return tok.spot == t.spot })
	if i < 0 {
		return nil
	}
	call := u.around(i)
	if u.at(i+1) != "=>" {
		if call < 0 || u.match[call] < 0 || u.at(u.match[call]+1) != "=>" {
			return nil
		}
		call = u.around(call)
	}
	if u.at(call) != "(" || !u.isWord(call-1) || !listMethods[u.at(call-1)] {
		return nil
	}
	at := &use{t.file, src, u.at(call - 1), u.tokens[call-1].spot}
	for range 8 {
		of, _ := at.receiver()
		if of == nil || !listMethods[of.word] {
			return of
		}
		at = of
	}
	return nil
}

func (t *text) wordAt(at spot) string {
	line := t.code[at.line]
	end := at.col
	for end < len(line) && isIdentByte(line[end]) {
		end++
	}
	return string(line[min(at.col, len(line)):end])
}

var notTypeNames = set("const let var func type struct interface map chan range return new await async function string number boolean bool int int64 uint32 byte error any void null undefined true false nil None self class def export default if for in of readonly extends implements typeof keyof Promise Array Record Partial Optional List Dict Union as public private protected static final final mut ref fn impl dyn")

// typeNames lists the names that tell the type of what is declared at a place,
// most telling first. declared is true if the type is written there.
func (t *text) typeNames(at spot) (names []token, declared bool) {
	first := at.line
	if above := t.unitAround(at.line); above.first < first {
		first = above.first
	}
	u := t.unit(first, max(t.closeLine(at.line), at.line))
	i := slices.IndexFunc(u.tokens, func(tok token) bool { return tok.spot == at })
	if i < 0 {
		return nil, false
	}
	end := len(u.tokens)
	if open := u.around(i); open >= 0 && u.match[open] >= 0 {
		end = u.match[open]
	}
	start := i + 1
	if u.at(start) == "?" || u.at(start) == "!" {
		start++
	}
	if u.at(start) == "(" && u.match[start] > 0 {
		return u.resultNames(u.match[start]+1, end), true
	}
	assigned := -1
	stop := end
	for j := start; j < end; j++ {
		if opens(u.at(j)) && u.match[j] > 0 {
			if u.at(j) == "{" {
				stop = j
				break
			}
			j = u.match[j]
			continue
		}
		if isOneOf(u.at(j), "=", ":=", "in", "of") {
			assigned = j
			stop = j
			break
		}
		if u.at(j) == "," && !(t.lang == langGo && u.isWord(j+1)) || u.at(j) == ";" {
			stop = j
			break
		}
	}
	if stop > start && (u.at(start) != "," || t.lang == langGo) {
		if names := u.names(start, stop, true); len(names) > 0 {
			return names, assigned < 0 || u.at(assigned) == "="
		}
	}
	if writesTypeFirst(t.lang) && u.isWord(i-1) {
		if names := u.names(max(0, i-4), i, true); len(names) > 0 {
			return names, true
		}
	}
	if assigned >= 0 {
		return u.names(assigned+1, end, false), false
	}
	return nil, false
}

func writesTypeFirst(l lang) bool {
	return l == langJVM || l == langCSharp || l == langC || l == langDart
}

// resultNames lists the names in the result type of a function.
func (u *unit) resultNames(from, end int) []token {
	stop := from
	for stop < end && u.at(stop) != "{" && u.at(stop) != "=>" && u.at(stop) != "=" {
		if opens(u.at(stop)) && u.match[stop] > 0 {
			stop = u.match[stop]
		}
		stop++
	}
	return u.names(from, min(stop, end), true)
}

// names lists identifiers. In an expression the last name outside of brackets
// tells the most, as New in "store.New(path)".
func (u *unit) names(from, to int, isType bool) []token {
	var outer, nested []token
	for j := from; j < to; j++ {
		tok := u.tokens[j]
		if tok.s == "{" && !isType || tok.s == ";" {
			break
		}
		if tok.word && !notTypeNames[tok.s] {
			if u.around(j) >= from {
				nested = append(nested, tok)
			} else {
				outer = append(outer, tok)
			}
		}
	}
	if !isType {
		slices.Reverse(outer)
		if len(outer) > 0 {
			nested = nil
		}
	}
	return append(outer, nested...)[:min(len(outer)+len(nested), 6)]
}

// rank sorts places by how likely the file at `from` means them.
func rank(s *snapshot, places []place, from, qualifier string, hints ...string) []place {
	score := func(p place) int {
		file := s.files[p.file].Path
		n := 2 * commonDirs(file, from)
		if file == from {
			n += 100
		} else if path.Dir(file) == path.Dir(from) {
			n += 40
		}
		if qualifier != "" && (qualifies(file, qualifier) || strings.EqualFold(p.owner, qualifier)) {
			n += 60
		}
		for _, hint := range hints {
			if qualifies(file, hint) || strings.Contains(path.Dir(file)+"/", "/"+hint+"/") {
				n += 15
			}
		}
		if p.kind == "declaration" || p.kind == "extension" {
			n -= 30
		}
		if isTestPath(file) && !isTestPath(from) {
			n -= 50
		}
		if strings.Contains(file, "vendor/") || strings.Contains(file, "node_modules/") || strings.Contains(file, "third_party/") {
			n -= 20
		}
		return n
	}
	out := slices.Clone(places)
	sort.SliceStable(out, func(i, j int) bool { return score(out[i]) > score(out[j]) })
	return out
}
