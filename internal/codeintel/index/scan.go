package index

import (
	"bytes"
	"path"
	"strings"
)

type lang string

const (
	langGo     lang = "go"
	langJS     lang = "js"
	langPython lang = "py"
	langRust   lang = "rust"
	langJVM    lang = "jvm"
	langCSharp lang = "cs"
	langC      lang = "c"
	langRuby   lang = "ruby"
	langPHP    lang = "php"
	langSwift  lang = "swift"
	langShell  lang = "sh"
	langLua    lang = "lua"
	langElixir lang = "elixir"
	langDart   lang = "dart"
	langZig    lang = "zig"
	langProto  lang = "proto"
	langGQL    lang = "graphql"
)

var byExtension = map[string]lang{
	".go": langGo,
	".js": langJS, ".jsx": langJS, ".ts": langJS, ".tsx": langJS, ".mjs": langJS, ".cjs": langJS, ".mts": langJS, ".cts": langJS, ".vue": langJS, ".svelte": langJS, ".astro": langJS,
	".py": langPython, ".pyi": langPython,
	".rs":   langRust,
	".java": langJVM, ".kt": langJVM, ".kts": langJVM, ".scala": langJVM, ".groovy": langJVM,
	".cs": langCSharp,
	".c":  langC, ".h": langC, ".cc": langC, ".cpp": langC, ".cxx": langC, ".hpp": langC, ".hh": langC, ".m": langC, ".mm": langC,
	".rb": langRuby, ".rake": langRuby,
	".php":   langPHP,
	".swift": langSwift,
	".sh":    langShell, ".bash": langShell, ".zsh": langShell,
	".lua": langLua,
	".ex":  langElixir, ".exs": langElixir,
	".dart":    langDart,
	".zig":     langZig,
	".proto":   langProto,
	".graphql": langGQL, ".gql": langGQL,
}

func languageOf(p string) lang { return byExtension[strings.ToLower(path.Ext(p))] }

// definers maps the keywords that introduce a name to the kind of symbol they define.
var definers = map[lang]map[string]string{
	langGo:     {"func": "function", "type": "type", "const": "constant", "var": "variable"},
	langJS:     {"function": "function", "class": "class", "interface": "interface", "type": "type", "enum": "enum", "const": "constant", "let": "variable", "var": "variable", "namespace": "namespace"},
	langPython: {"def": "function", "class": "class"},
	langRust:   {"fn": "function", "struct": "struct", "enum": "enum", "trait": "trait", "type": "type", "const": "constant", "static": "constant", "mod": "module", "macro_rules": "macro", "union": "struct"},
	langJVM:    {"class": "class", "interface": "interface", "enum": "enum", "record": "record", "object": "object", "fun": "function", "def": "function", "trait": "trait", "typealias": "type"},
	langCSharp: {"class": "class", "interface": "interface", "enum": "enum", "record": "record", "struct": "struct", "delegate": "type", "namespace": "namespace"},
	langC:      {"struct": "struct", "class": "class", "enum": "enum", "union": "struct", "define": "macro", "namespace": "namespace"},
	langRuby:   {"def": "function", "class": "class", "module": "module"},
	langPHP:    {"function": "function", "class": "class", "interface": "interface", "trait": "trait", "enum": "enum"},
	langSwift:  {"func": "function", "class": "class", "struct": "struct", "enum": "enum", "protocol": "protocol", "actor": "class", "typealias": "type", "extension": "extension"},
	langShell:  {"function": "function"},
	langLua:    {"function": "function"},
	langElixir: {"def": "function", "defp": "function", "defmodule": "module", "defmacro": "macro"},
	langDart:   {"class": "class", "enum": "enum", "mixin": "class", "extension": "extension", "typedef": "type"},
	langZig:    {"fn": "function", "const": "constant", "var": "variable"},
	langProto:  {"message": "message", "enum": "enum", "service": "service", "rpc": "function"},
	langGQL:    {"type": "type", "interface": "interface", "enum": "enum", "input": "type", "scalar": "type", "union": "type", "fragment": "fragment", "query": "query", "mutation": "mutation"},
}

var modifiers = set("export default async public private protected internal static final abstract sealed open override virtual pub crate in super unsafe extern inline declare readonly partial data inner companion suspend operator infix tailrec lateinit local typedef template constexpr friend mutating fileprivate indirect nonisolated native synchronized strictfp implicit lazy case annotation value new global required base")

var notFunctions = set("if for while switch catch return function else do with await yield throw new typeof instanceof sizeof in of and or not elif match when guard defer go select assert super this self using lock foreach constructor import require print")

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

type definition struct {
	name   string
	kind   string
	line   int
	column int
}

type fileSymbols struct {
	defs []definition
	// words holds the sorted hashes of all identifiers in the file.
	words []uint32
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func hashWord(w []byte) uint32 {
	h := uint32(2166136261)
	for _, c := range w {
		h = (h ^ uint32(c)) * 16777619
	}
	return h
}

type span struct{ start, end int }

type scanner struct {
	lang  lang
	group string
	spans []span
	defs  []definition
}

func (s *scanner) line(no int, line []byte) {
	trimmed := bytes.TrimLeft(line, " \t")
	if len(trimmed) == 0 || isComment(s.lang, trimmed) || len(line) > 2000 {
		return
	}
	indent := len(line) - len(trimmed)
	s.spans = identifiers(line, s.spans[:0])
	if s.lang == langGo && s.goGroup(no, line, trimmed, indent) {
		return
	}
	if len(s.spans) == 0 {
		return
	}
	if s.keywordDefinition(no, line, indent) {
		return
	}
	s.shapedDefinition(no, line, trimmed, indent)
}

func identifiers(line []byte, out []span) []span {
	for i := 0; i < len(line); {
		if !isIdentByte(line[i]) {
			i++
			continue
		}
		start := i
		for i < len(line) && isIdentByte(line[i]) {
			i++
		}
		if c := line[start]; c < '0' || c > '9' {
			out = append(out, span{start, i})
		}
	}
	return out
}

func isComment(l lang, trimmed []byte) bool {
	switch l {
	case langPython, langRuby, langShell, langElixir, langGQL:
		return trimmed[0] == '#'
	case langLua:
		return bytes.HasPrefix(trimmed, []byte("--"))
	}
	return trimmed[0] == '*' || bytes.HasPrefix(trimmed, []byte("//")) || bytes.HasPrefix(trimmed, []byte("/*"))
}

func (s *scanner) add(no int, line []byte, at span, kind string) {
	s.defs = append(s.defs, definition{name: string(line[at.start:at.end]), kind: kind, line: no, column: at.start})
}

// goGroup handles the names inside `const ( ... )`, `var ( ... )` and `type ( ... )`.
func (s *scanner) goGroup(no int, line, trimmed []byte, indent int) bool {
	if s.group != "" {
		if indent == 0 && trimmed[0] == ')' {
			s.group = ""
		} else if indent == 1 && len(s.spans) > 0 && s.spans[0].start == 1 {
			s.add(no, line, s.spans[0], s.group)
		}
		return true
	}
	if indent == 0 && bytes.HasSuffix(bytes.TrimRight(line, " \t\r"), []byte("(")) && len(s.spans) == 1 {
		word := string(line[s.spans[0].start:s.spans[0].end])
		if word != "func" {
			s.group = definers[langGo][word]
		}
		return s.group != ""
	}
	return false
}

func (s *scanner) keywordDefinition(no int, line []byte, indent int) bool {
	kind, exported := "", false
	for i, sp := range s.spans {
		word := string(line[sp.start:sp.end])
		if k, ok := definers[s.lang][word]; ok && (kind == "" || i+1 < len(s.spans)) {
			kind = k
			if s.lang == langGo && word == "func" && bytes.HasPrefix(line[sp.end:], []byte(" (")) {
				return s.goMethod(no, line, sp.end)
			}
			continue
		}
		if kind == "" {
			if !modifiers[word] {
				return false
			}
			exported = exported || word == "export"
			continue
		}
		if !s.accept(line, sp, kind, indent, exported) {
			return kind != "struct" || s.lang != langC
		}
		if s.lang == langRuby || s.lang == langLua {
			sp = s.lastOfPath(line, i)
		}
		s.add(no, line, sp, kind)
		return true
	}
	return false
}

func (s *scanner) accept(line []byte, name span, kind string, indent int, exported bool) bool {
	before := bytes.TrimRight(line[:name.start], " \t")
	last := before[len(before)-1]
	switch s.lang {
	case langJS:
		if kind != "constant" && kind != "variable" {
			return isIdentByte(last) || last == '*'
		}
		if !isIdentByte(last) {
			return false
		}
		return indent == 0 || exported || bytes.Contains(line, []byte("=>")) || bytes.Contains(line, []byte("function"))
	case langGo, langZig:
		return indent == 0 || kind != "constant" && kind != "variable"
	case langC:
		// Without a body this is a use of the type, such as a parameter or a field.
		return kind == "macro" || kind == "namespace" || !bytes.ContainsAny(line[name.end:], ";()*=")
	}
	return true
}

// lastOfPath returns "c" for the name in "a.b.c" or "a:c".
func (s *scanner) lastOfPath(line []byte, i int) span {
	for i+1 < len(s.spans) && s.spans[i+1].start == s.spans[i].end+1 && (line[s.spans[i].end] == '.' || line[s.spans[i].end] == ':') {
		i++
	}
	return s.spans[i]
}

func (s *scanner) goMethod(no int, line []byte, from int) bool {
	end := bytes.IndexByte(line[from:], ')')
	if end < 0 {
		return true
	}
	for _, sp := range s.spans {
		if sp.start > from+end {
			s.add(no, line, sp, "method")
			break
		}
	}
	return true
}

// shapedDefinition recognizes definitions that no keyword introduces.
func (s *scanner) shapedDefinition(no int, line, trimmed []byte, indent int) {
	first := s.spans[0]
	switch s.lang {
	case langJS:
		s.jsMember(no, line, trimmed, indent)
	case langPython:
		rest := bytes.TrimLeft(line[first.end:], " ")
		if indent == 0 && first.start == 0 && len(rest) > 1 && (rest[0] == '=' && rest[1] != '=' || rest[0] == ':') && !notFunctions[string(line[:first.end])] {
			s.add(no, line, first, "variable")
		}
	case langShell:
		if bytes.HasPrefix(line[first.end:], []byte("()")) || bytes.HasPrefix(line[first.end:], []byte(" ()")) {
			s.add(no, line, first, "function")
		}
	case langJVM, langCSharp, langDart, langC:
		s.typedFunction(no, line, trimmed, indent)
	}
}

func (s *scanner) jsMember(no int, line, trimmed []byte, indent int) {
	if indent == 0 || !isIdentByte(trimmed[0]) && trimmed[0] != '#' {
		return
	}
	i := 0
	for i+1 < len(s.spans) && (modifiers[string(line[s.spans[i].start:s.spans[i].end])] || line[s.spans[i].start] == 'g' && string(line[s.spans[i].start:s.spans[i].end]) == "get") && line[s.spans[i].end] == ' ' {
		i++
	}
	name := s.spans[i]
	if notFunctions[string(line[name.start:name.end])] {
		return
	}
	rest := line[name.end:]
	end := bytes.TrimRight(line, " \t\r")
	switch {
	case len(rest) > 0 && (rest[0] == '(' || rest[0] == '<') && end[len(end)-1] == '{' && !bytes.Contains(rest, []byte("=>")) && !bytes.Contains(rest, []byte("function")):
		s.add(no, line, name, "method")
	case (bytes.HasPrefix(rest, []byte(" = ")) || bytes.HasPrefix(rest, []byte(": "))) && (bytes.Contains(rest, []byte("=>")) && bytes.ContainsAny(rest[:4], "(a") || bytes.Contains(rest, []byte(" function"))):
		s.add(no, line, name, "method")
	}
}

// typedFunction matches "ReturnType name(" in C-like languages.
func (s *scanner) typedFunction(no int, line, trimmed []byte, indent int) {
	open := bytes.IndexByte(line, '(')
	if open <= 0 || trimmed[0] == '@' || trimmed[0] == '#' || trimmed[0] == '[' {
		return
	}
	if s.lang == langC && indent > 0 && !bytes.HasSuffix(bytes.TrimRight(line, " \t\r"), []byte("{")) {
		return
	}
	before := line[:open]
	if bytes.ContainsAny(before, "=.\"'+-!?;") {
		return
	}
	n := 0
	for n < len(s.spans) && s.spans[n].end <= open {
		if notFunctions[string(line[s.spans[n].start:s.spans[n].end])] {
			return
		}
		n++
	}
	if n < 2 || s.spans[n-1].end != open {
		return
	}
	kind := "method"
	if bytes.HasSuffix(bytes.TrimRight(line, " \t\r"), []byte(";")) {
		kind = "declaration"
	}
	s.add(no, line, s.spans[n-1], kind)
}
