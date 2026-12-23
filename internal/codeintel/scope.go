package codeintel

import "bytes"

// binding is the place that introduces a name inside of a file.
type binding struct {
	spot
	// block means that only the block that follows sees the name, as for a parameter.
	block bool
	// again means that the statement may also assign to a name that exists already.
	again bool
	// file means that the whole file sees the name.
	file bool
}

// functionScoped marks languages in which a name stays visible after the block that introduced it.
func functionScoped(l lang) bool {
	switch l {
	case langPython, langRuby, langPHP, langShell:
		return true
	}
	return false
}

// binding looks for the innermost place that introduces the word for code at `from`.
func (t *text) binding(word string, from spot) (binding, bool) {
	if from.line >= len(t.code) {
		return binding{}, false
	}
	level := t.indent[from.line]
	for i := from.line; level == blankLine && i > 0; i-- {
		level = t.indent[i-1]
	}
	var found, loose *binding
	take := func(b *binding, top bool) {
		if b == nil {
			return
		}
		b.file = top && !b.block
		if found == nil || found.again {
			found = b
		}
	}
	first := from.line
	if t.indent[first] != blankLine {
		u := t.unitAround(first)
		take(u.bind(t.lang, word, &from, true), t.indent[u.first] == 0)
		if found != nil && (found.block || !found.again) {
			return *found, true
		}
		first = u.first
		level = min(level, t.indent[first])
	}
	for i := first - 1; i >= 0; i-- {
		ind := t.indent[i]
		if ind == blankLine || t.isMarker(i) {
			continue
		}
		if ind > level {
			if functionScoped(t.lang) && t.mentions(i, word) {
				if b := t.unit(i, t.closeLine(i)).bind(t.lang, word, nil, false); b != nil && !b.block {
					loose = b
				}
			}
			continue
		}
		encloses := ind < level
		first := t.firstLine(i)
		mentioned := t.anyMentions(first, i, word)
		if encloses && found == nil && loose != nil && isFunctionHead(t.unit(first, i)) {
			return *loose, true
		}
		if encloses && found != nil {
			if mentioned && found.again {
				if b := t.unit(first, i).bind(t.lang, word, nil, true); b != nil && b.block {
					return *b, true
				}
			}
			return *found, true
		}
		if encloses {
			loose = nil
		}
		level = ind
		if mentioned {
			b := t.unit(first, i).bind(t.lang, word, nil, encloses)
			take(b, ind == 0)
			if b != nil && (b.block || !b.again) {
				return *found, true
			}
		}
		if ind == 0 && t.lang == langGo {
			break
		}
		if encloses && t.continuesBlock(i) {
			level = ind + 1
		}
		i = first
	}
	if found != nil {
		return *found, true
	}
	if t.lang == langJS {
		return t.bindingBelow(word, from)
	}
	return binding{}, false
}

// bindingBelow finds functions and constants that a closure uses before the line that defines them.
func (t *text) bindingBelow(word string, from spot) (binding, bool) {
	level := t.indent[from.line]
	for i := from.line + 1; i < len(t.code) && level != blankLine; i++ {
		ind := t.indent[i]
		if ind == blankLine || ind > level {
			continue
		}
		level = ind
		if t.mentions(i, word) {
			u := t.unit(i, t.closeLine(i))
			if b := u.bind(t.lang, word, nil, false); b != nil && !b.block {
				b.file = ind == 0
				return *b, true
			}
		}
	}
	return binding{}, false
}

// isMarker reports lines that sit further left than the code around them.
func (t *text) isMarker(i int) bool {
	line := bytes.TrimSpace(t.code[i])
	if line[0] == '#' && (t.lang == langC || t.lang == langCSharp) {
		return true
	}
	return t.lang != langPython && line[len(line)-1] == ':' && len(bytes.Fields(line)) == 1 && !bytes.ContainsAny(line, "()[]{}\"'")
}

// continuesBlock reports lines such as "} else {", "case 1:" or a lone "{", whose head is further up at the same indent.
func (t *text) continuesBlock(i int) bool {
	line := bytes.TrimSpace(t.code[i])
	return line[0] == '}' || line[0] == '{' || bytes.HasPrefix(line, []byte("case ")) || bytes.HasPrefix(line, []byte("default:"))
}

func (t *text) mentions(i int, word string) bool { return bytes.Contains(t.code[i], []byte(word)) }

func (t *text) anyMentions(first, last int, word string) bool {
	for i := first; i <= last; i++ {
		if t.mentions(i, word) {
			return true
		}
	}
	return false
}

// unitAbove returns the statement that ends in line i, seen from the lines below.
func (t *text) unitAbove(i int) *unit { return t.unit(t.firstLine(i), i) }

// firstLine returns the line in which the statement that ends in line i starts.
func (t *text) firstLine(i int) int {
	line := t.code[i][t.indent[i]:]
	if line[0] == '>' && t.lang == langJS {
		for up := i - 1; up >= 0 && i-up < 100; up-- {
			if t.indent[up] == t.indent[i] {
				return up
			}
		}
	}
	if line[0] != ')' && line[0] != ']' && !(line[0] == '}' && closesPattern(line)) {
		return i
	}
	first := t.openLine(i)
	if first == i || first == 0 {
		return first
	}
	if above := t.indent[first]; above == t.indent[i] && closes(string(t.code[first][above])) {
		return t.firstLine(first)
	}
	return first
}

// closesPattern tells the end of a pattern or type, as in "} = props" or "}: Props) {", from the end of a block.
func closesPattern(line []byte) bool {
	rest := bytes.TrimSpace(line[1:])
	if len(rest) == 0 {
		return false
	}
	if rest[0] == ')' {
		// A call that ends with a function looks like "})", without a body behind it.
		rest = bytes.TrimSpace(rest[1:])
		return len(rest) > 0 && (rest[0] == '{' || rest[0] == ':' || bytes.HasPrefix(rest, []byte("=>")))
	}
	return rest[0] == '=' || rest[0] == ':' || bytes.HasPrefix(rest, []byte("from"))
}

// unitAround returns the statement that line i belongs to. It leaves out the
// lines below, unless they complete a list of parameters or a pattern.
func (t *text) unitAround(i int) *unit {
	if c := t.code[i][t.indent[i]]; c == ')' || c == ']' || c == '}' && closesPattern(t.code[i][t.indent[i]:]) {
		return t.unitAbove(i)
	}
	first := i
	for up := i - 1; up >= 0 && i-up < 60; up-- {
		if t.indent[up] == blankLine {
			continue
		}
		if t.indent[up] < t.indent[i] {
			line := bytes.TrimSpace(t.code[up])
			if last := line[len(line)-1]; last == '(' || last == '[' || last == '<' || last == '{' && t.closesPatternBelow(up) {
				first = t.firstLine(up)
			}
			break
		}
	}
	last := t.closeLine(first)
	if first == i {
		line := bytes.TrimSpace(t.code[i])
		if c := line[len(line)-1]; c != '(' && c != '[' && !(c == '{' && t.closesPatternBelow(i)) {
			last = i
		}
	}
	return t.unit(first, last)
}

func (t *text) closesPatternBelow(open int) bool {
	last := t.closeLine(open)
	return last > open && t.indent[last] != blankLine && t.code[last][t.indent[last]] == '}' && closesPattern(t.code[last][t.indent[last]:])
}

func isFunctionHead(u *unit) bool {
	for i, tok := range u.tokens {
		if i > 6 {
			break
		}
		if tok.s == "def" || tok.s == "function" || tok.s == "fn" || tok.s == "class" {
			return true
		}
	}
	return len(u.tokens) > 2 && u.at(1) == "(" && u.at(2) == ")"
}

// bind finds the token of the unit that introduces the word. With a limit it
// takes the last one before that place, and otherwise the first one. A name that
// belongs to a block counts only if the code in question is inside of the block.
func (u *unit) bind(l lang, word string, limit *spot, inside bool) *binding {
	var best *binding
	for i, tok := range u.tokens {
		if tok.s != word || !tok.word {
			continue
		}
		b := u.introduces(l, i)
		if b == nil || b.block && !inside {
			continue
		}
		b.spot = tok.spot
		if limit == nil {
			if best == nil || best.again && !b.again {
				best = b
			}
			continue
		}
		if b.again || !b.block && l != langJS || l == langGo {
			if u.isValueOf(i, *limit) {
				continue
			}
		}
		if !limit.before(tok.spot) {
			if best == nil || !best.again || b.block {
				best = b
			}
		} else if best == nil && l == langPython && b.block {
			best = b
		}
	}
	return best
}

// isValueOf reports whether a place is on the right side of the assignment to token i, where the name is still the older one.
func (u *unit) isValueOf(i int, at spot) bool {
	assigned := false
	for _, tok := range u.tokens[i:] {
		if !tok.spot.before(at) {
			return assigned
		}
		if tok.s == ";" || tok.s == "{" {
			return false
		}
		assigned = assigned || tok.s == "=" || tok.s == ":="
	}
	return false
}

var (
	plain  = &binding{}
	repeat = &binding{again: true}
	inner  = &binding{block: true}
)

// introduces reports how token i introduces its name, or nil if it only uses the name.
func (u *unit) introduces(l lang, i int) *binding {
	if prev := u.at(i - 1); prev == "." || prev == "?." || prev == "->" && l != langPython || prev == "::" {
		return nil
	}
	var b *binding
	switch l {
	case langGo:
		b = u.goBinds(i)
	case langJS:
		b = u.jsBinds(i)
	case langPython:
		b = u.pythonBinds(i)
	case langRuby, langShell, langElixir, langPHP, langLua:
		b = u.scriptBinds(l, i)
	case langRust, langSwift, langZig:
		b = u.nameFirstBinds(l, i)
	case langJVM, langCSharp, langC, langDart:
		b = u.typedBinds(l, i)
	}
	if b == nil {
		return nil
	}
	found := *b
	return &found
}

func isOneOf(s string, all ...string) bool {
	for _, x := range all {
		if s == x {
			return true
		}
	}
	return false
}

// startsBlock reports statements such as "if x := f(); x > 0 {", whose names end with the block.
func (u *unit) startsBlock() bool {
	i := 0
	for u.at(i) == "}" || u.at(i) == "else" {
		i++
	}
	return isOneOf(u.at(i), "if", "for", "while", "switch", "select", "case", "catch", "match", "with", "foreach", "using", "try")
}

func (u *unit) goBinds(i int) *binding {
	if isOneOf(u.at(i-1), "var", "const", "type", "func") {
		return plain
	}
	many := u.at(i-1) == ","
	end := i + 1
	for u.at(end) == "," && u.isWord(end+1) {
		many = true
		end += 2
	}
	start := i - 1
	for u.at(start) == "," && u.isWord(start-1) {
		start -= 2
	}
	switch {
	case u.at(end) == ":=":
		if start >= 0 && isOneOf(u.at(start), "if", "for", "switch", "case") {
			return inner
		}
		if many {
			return repeat
		}
		return plain
	case start >= 0 && isOneOf(u.at(start), "var", "const"):
		return plain
	}
	if open := u.around(i); open > 0 && isOneOf(u.at(open-1), "var", "const") {
		if first := max(start+1, 0); u.tokens[first-1].line < u.tokens[first].line {
			return plain
		}
		return nil
	}
	if !isOneOf(u.at(i-1), "(", ",", "[") || isOneOf(u.at(end), ")", ".", "]", ",", "") || u.at(end) == "..." && u.at(end+1) == ")" {
		return nil
	}
	open := u.around(i)
	if u.at(open) == "(" && u.goParameters(open) {
		return inner
	}
	if u.at(open) == "[" && u.isWord(open-1) && isOneOf(u.at(open-2), "func", "type") {
		return inner
	}
	return nil
}

func (u *unit) goParameters(open int) bool {
	before := open - 1
	if u.at(before) == "]" && u.match[before] > 0 {
		before = u.match[before] - 1
	}
	if u.at(before) == "func" {
		return true
	}
	if u.at(before) == ")" && u.match[before] >= 0 {
		return u.goParameters(u.match[before])
	}
	if !u.isWord(before) {
		return false
	}
	return u.at(before-1) == "func" || u.at(before-1) == ")" && u.match[before-1] == 1 && u.at(0) == "func"
}

func (u *unit) jsBinds(i int) *binding {
	prev, next := u.at(i-1), u.at(i+1)
	if next == "=>" {
		return inner
	}
	if isOneOf(prev, "function", "class", "interface", "enum", "namespace") || prev == "*" && u.at(i-2) == "function" {
		return plain
	}
	if prev == "type" && isOneOf(next, "=", "<") {
		return plain
	}
	if prev == "infer" || isOneOf(prev, "<", ",", "const") && next == "extends" {
		return inner
	}
	if isOneOf(prev, "<", ",") && isOneOf(next, ">", ",", "=") {
		start := i - 1
		for start > 0 && u.at(start) != "<" && u.at(start) != "(" && u.at(start) != ";" {
			start--
		}
		if u.at(start) == "<" && (isOneOf(u.at(start-2), "function", "type", "class", "interface") || next == "=" && u.around(i) == u.around(start) || !u.isWord(start-1) && u.at(start-1) != ")") {
			return inner
		}
	}
	at := i
	for {
		open := u.around(at)
		before := u.at(at - 1)
		if isOneOf(before, "const", "let", "var") {
			if u.at(at-2) == "(" && u.at(at-3) == "for" || u.at(at-2) == "(" && u.at(at-3) == "await" {
				return inner
			}
			return plain
		}
		if open < 0 {
			if before == "," && isOneOf(u.at(0), "const", "let", "var") && isOneOf(u.at(at+1), "=", ",", ";", ":", "") {
				return plain
			}
			return nil
		}
		if u.at(open) == "(" {
			if before == "..." || isOneOf(before, "private", "public", "protected", "readonly") {
				before = "("
			}
			end := at
			if opens(u.at(at)) {
				end = u.match[at]
			}
			if end < 0 || before != "(" && before != "," || !isOneOf(u.at(end+1), ",", ")", ":", "=", "?") {
				return nil
			}
			if u.jsParameters(open) {
				return inner
			}
			return nil
		}
		if at == i && next == ":" && u.at(open) == "{" {
			return nil
		}
		renamed := before == ":" && u.isWord(at-2) && u.at(open) == "{"
		if !renamed && !isOneOf(before, "{", "[", ",", "...") {
			return nil
		}
		at = open
	}
}

func (u *unit) jsParameters(open int) bool {
	lead := u.at(open - 1)
	if isOneOf(lead, "if", "for", "while", "switch", "with", "return", "await", "typeof") {
		return false
	}
	if lead == "catch" || lead == "function" || u.at(open-2) == "function" {
		return true
	}
	end := u.match[open]
	if end < 0 {
		return false
	}
	switch u.at(end + 1) {
	case "=>", "{":
		return true
	case ":":
		return lead != "?" && lead != "case" && u.at(open-2) != "?"
	}
	return false
}

func (u *unit) pythonBinds(i int) *binding {
	prev, next := u.at(i-1), u.at(i+1)
	if isOneOf(prev, "def", "class") {
		return plain
	}
	if prev == "as" && u.at(0) != "import" && u.at(0) != "from" {
		return repeat
	}
	if next == ":=" {
		return repeat
	}
	open := u.around(i)
	if open >= 0 && u.at(open) == "(" && u.at(open-2) == "def" {
		if isOneOf(prev, "(", ",", "*", "**") && isOneOf(next, ")", ",", ":", "=") {
			return inner
		}
		return nil
	}
	for j := i - 1; j > open; j-- {
		switch u.at(j) {
		case "lambda":
			if isOneOf(prev, "lambda", ",", "*", "**") {
				return inner
			}
			return nil
		case "for":
			if open < 0 && j <= 1 {
				return repeat
			}
			return inner
		case ",":
			continue
		}
		if !u.isWord(j) || u.at(j) == "in" || u.at(j) == "if" {
			break
		}
	}
	if open >= 0 && u.at(open) == "(" && u.at(open-1) == "for" {
		return repeat
	}
	if u.at(0) == "import" || u.at(0) == "from" || u.at(0) == "return" {
		return nil
	}
	if open >= 0 && open != 0 {
		return nil
	}
	if i == 0 && next == ":" {
		return repeat
	}
	if next != "=" && next != "," && next != ")" {
		return nil
	}
	for j := 0; j < i; j++ {
		if u.at(j) != "," && u.at(j) != "(" && u.at(j) != "*" && !u.isWord(j) && u.at(j) != "=" {
			return nil
		}
		if j > 0 && u.isWord(j) && u.isWord(j-1) {
			return nil
		}
	}
	for j := i + 1; j < len(u.tokens); j++ {
		if u.at(j) == "=" {
			return repeat
		}
		if u.at(j) != "," && u.at(j) != ")" && u.at(j) != "*" && u.at(j) != "." && u.at(j) != "(" && !u.isWord(j) {
			return nil
		}
	}
	return nil
}

func (u *unit) scriptBinds(l lang, i int) *binding {
	prev, next := u.at(i-1), u.at(i+1)
	if isOneOf(prev, "function", "def", "defp", "class", "module", "local", "defmodule") {
		return plain
	}
	open := u.around(i)
	if open >= 0 && u.at(open) == "(" {
		if isOneOf(u.at(open-1), "function", "fn", "catch", "def") || isOneOf(u.at(open-2), "function", "def", "defp", "fn", "defmacro") {
			if isOneOf(next, ",", ")", "=", ":") {
				return inner
			}
		}
		if l == langPHP && u.at(open-1) == "foreach" && (prev == "as" || prev == "=>") {
			return repeat
		}
	}
	switch l {
	case langRuby:
		if isOneOf(prev, "|", ",") && isOneOf(next, "|", ",") {
			for j := i - 1; j >= 0; j-- {
				if u.at(j) == "|" {
					return inner
				}
				if !u.isWord(j) && u.at(j) != "," {
					break
				}
			}
		}
	case langLua:
		if u.at(0) == "local" || u.at(0) == "for" {
			for j := i + 1; j < len(u.tokens) && (u.isWord(j) || u.at(j) == ","); j++ {
				if u.at(j) == "in" {
					return inner
				}
			}
			if u.at(0) == "for" && next == "=" {
				return inner
			}
		}
	case langShell:
		if isOneOf(prev, "for", "read", "export", "readonly", "declare") {
			return repeat
		}
	}
	if next == "=" && (i == 0 || isOneOf(prev, ",", ";", "local", "{", "static")) {
		return repeat
	}
	if i == 0 && next == "," && l != langLua {
		for j := i + 1; u.at(j) == "," || u.isWord(j); j++ {
			if u.at(j+1) == "=" {
				return repeat
			}
		}
	}
	return nil
}

// nameFirstBinds covers languages that write the name before the type.
func (u *unit) nameFirstBinds(l lang, i int) *binding {
	prev, next := u.at(i-1), u.at(i+1)
	if next == "::" || next == "(" && prev != "fn" && prev != "func" {
		return nil
	}
	if isOneOf(prev, "fn", "func", "struct", "enum", "trait", "protocol", "class", "mod") {
		return plain
	}
	if open := u.around(i); open >= 0 && u.at(open) == "(" && next == ":" && (isOneOf(u.at(open-2), "fn", "func") || isOneOf(u.at(open-1), "init", "fn", ">")) {
		return inner
	}
	if l == langRust && isOneOf(prev, "|", ",", "&", "mut", "(") && isOneOf(next, "|", ",", ":", ")") {
		bars := 0
		for j := range i {
			if u.at(j) == "|" {
				bars++
			}
		}
		if bars%2 == 1 {
			return inner
		}
	}
	for j := i - 1; j >= 0; j-- {
		switch u.at(j) {
		case "let", "var", "const", "static", "for":
			if u.startsBlock() {
				return inner
			}
			return plain
		case "=", ":", ";", "{", ".", "in":
			return nil
		}
	}
	if l == langRust && u.at(i) != "" && u.at(i)[0] >= 'a' {
		for j := i + 1; j < len(u.tokens) && u.at(j) != "."; j++ {
			if u.at(j) == "=>" {
				return inner
			}
		}
	}
	return nil
}

var notTypes = set("return throw new else case in is as await yield typeof instanceof goto delete not and or if while package import extends implements throws using out ref")

// typedBinds covers languages that write the type before the name.
func (u *unit) typedBinds(l lang, i int) *binding {
	prev, next := u.at(i-1), u.at(i+1)
	if isOneOf(next, "->", "=>") && !u.isWord(i-1) {
		return inner
	}
	open := u.around(i)
	parens := open >= 0 && u.at(open) == "("
	if isOneOf(prev, "val", "var", "let", "fun", "def", "class", "interface", "record", "object", "enum", "struct") {
		if parens || prev == "var" && u.startsBlock() {
			return inner
		}
		return plain
	}
	if l == langJVM && parens && next == ":" && isOneOf(prev, "(", ",") {
		return inner
	}
	if parens && isOneOf(prev, "(", ",") && isOneOf(next, ",", ")") {
		if end := u.match[open]; end > 0 && isOneOf(u.at(end+1), "->", "=>") {
			return inner
		}
	}
	if !isOneOf(next, "=", ";", ",", ")", ":", "[", "{", "in") {
		return nil
	}
	at := i - 1
	for isOneOf(u.at(at), "*", "&", "?", "&&", "]", "[") {
		at--
	}
	starred := at != i-1
	if u.at(at) != ">" && (!u.isWord(at) || notTypes[u.at(at)]) {
		return nil
	}
	if starred {
		if before := u.at(at - 1); before != "" && !isOneOf(before, "(", ",", ";", "const", "static", "::", ".", "final", "struct", "{", "unsigned") {
			return nil
		}
	}
	if parens || u.startsBlock() {
		return inner
	}
	if next == ")" || next == "{" && l != langC {
		return nil
	}
	return plain
}
