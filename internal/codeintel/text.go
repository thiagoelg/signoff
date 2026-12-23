package codeintel

import (
	"bytes"
	"sync"
	"unicode/utf8"
)

// text is a file whose comments and strings are blanked out, so that only code
// is left. Every byte keeps its place.
type text struct {
	path   string
	lang   lang
	raw    [][]byte
	code   [][]byte
	indent []int

	mu    sync.Mutex
	units map[[2]int]*unit
}

const blankLine = -1

func readText(path string, data []byte) *text {
	t := &text{path: path, lang: languageOf(path)}
	t.raw = bytes.Split(data, []byte("\n"))
	t.code = bytes.Split(blanked(t.lang, data), []byte("\n"))
	t.indent = make([]int, len(t.code))
	for i, line := range t.code {
		trimmed := bytes.TrimLeft(line, " \t")
		t.indent[i] = len(line) - len(trimmed)
		if len(bytes.TrimSpace(trimmed)) == 0 {
			t.indent[i] = blankLine
		}
	}
	return t
}

func hasHashComments(l lang) bool {
	switch l {
	case langPython, langRuby, langShell, langElixir, langGQL, langPHP:
		return true
	}
	return false
}

// interpolation returns how a string of the language starts to embed code.
func interpolation(l lang, quote byte, prefix byte) string {
	switch l {
	case langJS:
		if quote == '`' {
			return "${"
		}
	case langJVM, langDart:
		return "${"
	case langRuby, langElixir:
		if quote == '"' {
			return "#{"
		}
	case langSwift:
		return `\(`
	case langPython:
		if prefix == 'f' || prefix == 'F' {
			return "{"
		}
	case langCSharp:
		if prefix == '$' {
			return "{"
		}
	}
	return ""
}

type blanker struct {
	lang lang
	in   []byte
	out  []byte
}

func blanked(l lang, data []byte) []byte {
	b := blanker{lang: l, in: data, out: bytes.Clone(data)}
	for i := 0; i < len(data); {
		i = b.code(i, 0)
	}
	return b.out
}

func (b *blanker) has(i int, s string) bool { return bytes.HasPrefix(b.in[i:], []byte(s)) }

func (b *blanker) wipe(from, to int) int {
	to = min(to, len(b.in))
	for i := from; i < to; i++ {
		if b.out[i] != '\n' && b.out[i] != '\t' {
			b.out[i] = ' '
		}
	}
	return to
}

func (b *blanker) wipeThrough(from int, end string) int {
	if n := bytes.Index(b.in[from:], []byte(end)); n >= 0 {
		return b.wipe(from, from+n+len(end))
	}
	return b.wipe(from, len(b.in))
}

func (b *blanker) wipeLine(from int) int {
	if n := bytes.IndexByte(b.in[from:], '\n'); n >= 0 {
		return b.wipe(from, from+n)
	}
	return b.wipe(from, len(b.in))
}

// code walks over code until the closing byte that ends an embedded expression.
func (b *blanker) code(i int, closer byte) int {
	depth := 0
	for i < len(b.in) {
		c := b.in[i]
		switch {
		case closer != 0 && c == closer:
			if depth == 0 {
				return i + 1
			}
			depth--
		case closer == '}' && c == '{' || closer == ')' && c == '(':
			depth++
		case c == '#' && hasHashComments(b.lang) && (b.lang != langShell || i == 0 || b.in[i-1] == ' ' || b.in[i-1] == '\t' || b.in[i-1] == '\n'):
			i = b.wipeLine(i)
			continue
		case c == '-' && b.lang == langLua && b.has(i, "--[["):
			i = b.wipeThrough(i, "]]")
			continue
		case c == '-' && b.lang == langLua && b.has(i, "--"), c == '/' && b.has(i, "//") && !hasSlashOperator(b.lang):
			i = b.wipeLine(i)
			continue
		case c == '/' && b.has(i, "/*") && !hasSlashOperator(b.lang):
			b.wipe(i, i+2)
			i = b.wipeThrough(i+2, "*/")
			continue
		case c == '"' || c == '\'' || c == '`':
			i = b.quoted(i, c)
			continue
		}
		i++
	}
	return i
}

func hasSlashOperator(l lang) bool {
	return l == langPython || l == langRuby || l == langShell || l == langElixir || l == langLua
}

func (b *blanker) quoted(i int, quote byte) int {
	if quote == '`' && b.lang != langGo && b.lang != langJS {
		return i + 1
	}
	if quote == '"' && b.lang == langShell {
		return i + 1
	}
	if quote == '\'' && (b.lang == langRust || b.lang == langGo || b.lang == langC || b.lang == langJVM || b.lang == langCSharp) {
		// A character has a closing quote close by. A lifetime of Rust has none.
		end := bytes.IndexByte(b.in[i+1:min(i+12, len(b.in))], '\'')
		if end == 0 || end < 0 {
			return i + 1
		}
		if b.in[i+1] == '\\' && b.in[i+2] == '\'' {
			end = 2
		}
		return b.wipe(i, i+end+2)
	}
	var prefix byte
	if i > 0 {
		prefix = b.in[i-1]
	}
	end, multiline := string(quote), quote == '`'
	if triple := string([]byte{quote, quote, quote}); b.has(i, triple) && (b.lang == langPython || b.lang == langJVM || b.lang == langSwift || b.lang == langElixir || b.lang == langCSharp || b.lang == langDart) {
		end, multiline = triple, true
	}
	raw := quote == '`' && b.lang == langGo
	embed := interpolation(b.lang, quote, prefix)
	from := i
	i += len(end)
	for i < len(b.in) {
		switch {
		case b.has(i, end):
			return b.wipe(from, i+len(end))
		case embed != "" && b.has(i, embed):
			b.wipe(from, i+len(embed))
			closer := byte('}')
			if embed == `\(` {
				closer = ')'
			}
			i = b.code(i+len(embed), closer)
			from = max(from, i-1)
		case b.in[i] == '\\' && !raw:
			i += 2
		case b.in[i] == '\n' && !multiline:
			return b.wipe(from, i)
		default:
			i++
		}
	}
	return b.wipe(from, len(b.in))
}

// spot is a place in a text. Both numbers count from zero, and col counts bytes.
type spot struct{ line, col int }

func (a spot) before(b spot) bool { return a.line < b.line || a.line == b.line && a.col < b.col }

type token struct {
	spot
	s string
	// word tells an identifier from an operator or a number.
	word bool
}

var operators = []string{"...", "===", "!==", "**=", "<<=", ">>=", ":=", "=>", "->", "::", "?.", "??", "==", "!=", "<=", ">=", "+=", "-=", "*=", "/=", "|=", "&=", "%=", "**", "&&", "||", "++", "--"}

// tokens splits the lines from first to last, both included.
func (t *text) tokens(first, last int) []token {
	var out []token
	for no := first; no <= last && no < len(t.code); no++ {
		line := t.code[no]
	next:
		for i := 0; i < len(line); {
			c := line[i]
			if c == ' ' || c == '\t' || c == '\r' {
				i++
				continue
			}
			start := i
			if isIdentByte(c) {
				for i < len(line) && isIdentByte(line[i]) {
					i++
				}
				out = append(out, token{spot{no, start}, string(line[start:i]), c < '0' || c > '9'})
				continue
			}
			for _, op := range operators {
				if op[0] == c && bytes.HasPrefix(line[i:], []byte(op)) {
					out = append(out, token{spot: spot{no, i}, s: op})
					i += len(op)
					continue next
				}
			}
			out = append(out, token{spot: spot{no, i}, s: string(c)})
			i++
		}
	}
	return out
}

func opens(s string) bool  { return s == "(" || s == "[" || s == "{" }
func closes(s string) bool { return s == ")" || s == "]" || s == "}" }

// unit is a statement or the head of a block. It spans several lines if its
// brackets do.
type unit struct {
	first, last int
	tokens      []token
	// match holds the index of the other bracket of a pair, or -1.
	match []int
}

func (t *text) unit(first, last int) *unit {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := [2]int{first, last}
	if t.units[key] == nil {
		if t.units == nil {
			t.units = map[[2]int]*unit{}
		}
		t.units[key] = t.readUnit(first, last)
	}
	return t.units[key]
}

func (t *text) readUnit(first, last int) *unit {
	u := &unit{first: first, last: last, tokens: t.tokens(first, last)}
	u.match = make([]int, len(u.tokens))
	var open []int
	for i, tok := range u.tokens {
		u.match[i] = -1
		if opens(tok.s) {
			open = append(open, i)
		} else if closes(tok.s) && len(open) > 0 {
			j := open[len(open)-1]
			open = open[:len(open)-1]
			u.match[i], u.match[j] = j, i
		}
	}
	return u
}

func (u *unit) at(i int) string {
	if i < 0 || i >= len(u.tokens) {
		return ""
	}
	return u.tokens[i].s
}

func (u *unit) isWord(i int) bool { return i >= 0 && i < len(u.tokens) && u.tokens[i].word }

// around returns the index of the bracket that encloses token i, or -1.
func (u *unit) around(i int) int {
	for i--; i >= 0; i-- {
		if closes(u.tokens[i].s) {
			if u.match[i] < 0 {
				return -1
			}
			i = u.match[i]
		} else if opens(u.tokens[i].s) {
			return i
		}
	}
	return -1
}

// openLine finds the line of the bracket that the first token of line no closes.
func (t *text) openLine(no int) int {
	depth := 0
	for i := no; i >= 0 && no-i < 400; i-- {
		line := t.code[i]
		end := len(line)
		if i == no {
			end = t.indent[no] + 1
		}
		for j := end - 1; j >= 0; j-- {
			switch line[j] {
			case ')', ']', '}':
				depth++
			case '(', '[', '{':
				depth--
				if depth == 0 {
					return i
				}
			}
		}
	}
	return no
}

// closeLine finds the line that ends the brackets which line no leaves open.
func (t *text) closeLine(no int) int {
	depth := 0
	for i := no; i < len(t.code) && i-no < 400; i++ {
		for _, c := range t.code[i] {
			switch c {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
		}
		if depth <= 0 {
			return i
		}
	}
	return no
}

func byteColumn(line []byte, utf16Col int) int {
	col := 0
	for col < len(line) && utf16Col > 0 {
		r, n := utf8.DecodeRune(line[col:])
		if r > 0xFFFF {
			utf16Col--
		}
		utf16Col--
		col += n
	}
	return col
}
