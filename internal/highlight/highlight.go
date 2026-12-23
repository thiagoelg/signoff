// Package highlight turns source text into compact per-line color tokens.
package highlight

import (
	"container/list"
	"path"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/thiagoelg/signoff/internal/core"
)

// Token classes. The web UI maps the numbers to colors.
const (
	plain = iota
	keyword
	str
	comment
	number
	function
	typeName
	constant
	attribute
	inserted
	deleted
)

const (
	maxBytes      = 600_000
	maxLineBytes  = 4000
	cachedResults = 512
)

type Highlighter struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	order   *list.List
}

type entry struct {
	key    string
	tokens core.Tokens
}

func New() *Highlighter {
	return &Highlighter{entries: map[string]*list.Element{}, order: list.New()}
}

// Cached highlights text once per key. The key must identify both content and language.
func (h *Highlighter) Cached(key, file, text string) core.Tokens {
	h.mu.Lock()
	if e, ok := h.entries[key]; ok {
		h.order.MoveToFront(e)
		h.mu.Unlock()
		return e.Value.(*entry).tokens
	}
	h.mu.Unlock()
	tokens := Text(file, text)
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.entries[key]; !ok {
		h.entries[key] = h.order.PushFront(&entry{key, tokens})
		if h.order.Len() > cachedResults {
			oldest := h.order.Back()
			delete(h.entries, oldest.Value.(*entry).key)
			h.order.Remove(oldest)
		}
	}
	return tokens
}

// Text returns nil when the language is unknown or the text is too large.
func Text(file, text string) core.Tokens {
	if len(text) > maxBytes || hasHugeLine(text) {
		return nil
	}
	lexer := lexerFor(file)
	if lexer == nil {
		return nil
	}
	it, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root", EnsureLF: false}, text)
	if err != nil {
		return nil
	}
	tokens := it.Tokens()
	b := builder{lines: core.Tokens{nil}}
	for i, t := range tokens {
		b.add(t.Value, classify(tokens, i))
	}
	return b.lines
}

func hasHugeLine(text string) bool {
	for line := range strings.Lines(text) {
		if len(line) > maxLineBytes {
			return true
		}
	}
	return false
}

// Matching lexers scans hundreds of globs, so the result is kept per extension.
var lexerCache sync.Map

func lexerFor(file string) chroma.Lexer {
	name := path.Base(file)
	key := name
	if ext := path.Ext(name); ext != "" {
		key = strings.ToLower(ext)
	}
	if l, ok := lexerCache.Load(key); ok {
		lexer, _ := l.(chroma.Lexer)
		return lexer
	}
	var lexer chroma.Lexer
	switch key {
	case ".mts", ".cts":
		lexer = lexers.Get("typescript")
	case ".mjs", ".cjs":
		lexer = lexers.Get("javascript")
	case ".jsonc", ".json5":
		lexer = lexers.Get("json")
	default:
		lexer = lexers.Match(name)
	}
	if lexer == nil {
		lexerCache.Store(key, false)
		return nil
	}
	lexerCache.Store(key, lexer)
	return lexer
}

func classify(tokens []chroma.Token, i int) int {
	t := tokens[i]
	switch {
	case t.Type.InCategory(chroma.Comment):
		return comment
	case t.Type == chroma.KeywordType:
		return typeName
	case t.Type == chroma.KeywordConstant:
		return constant
	case t.Type.InCategory(chroma.Keyword) || t.Type == chroma.OperatorWord:
		return keyword
	case t.Type.InSubCategory(chroma.LiteralString):
		return str
	case t.Type.InSubCategory(chroma.LiteralNumber):
		return number
	case t.Type == chroma.GenericInserted:
		return inserted
	case t.Type == chroma.GenericDeleted:
		return deleted
	case t.Type == chroma.GenericHeading || t.Type == chroma.GenericSubheading:
		return keyword
	case !t.Type.InCategory(chroma.Name):
		return plain
	}
	switch t.Type {
	case chroma.NameFunction, chroma.NameFunctionMagic:
		return function
	case chroma.NameClass, chroma.NameNamespace, chroma.NameException:
		return typeName
	case chroma.NameTag, chroma.NameAttribute, chroma.NameDecorator, chroma.NameProperty:
		return attribute
	}
	if i+1 < len(tokens) && strings.HasPrefix(tokens[i+1].Value, "(") {
		return function
	}
	if t.Type == chroma.NameBuiltin || t.Type == chroma.NameConstant || t.Type == chroma.NameBuiltinPseudo {
		return constant
	}
	if first, _ := utf8.DecodeRuneInString(t.Value); unicode.IsUpper(first) {
		if len(t.Value) > 1 && strings.ToUpper(t.Value) == t.Value {
			return constant
		}
		return typeName
	}
	return plain
}

type builder struct {
	lines core.Tokens
}

func (b *builder) add(text string, class int) {
	for {
		part, rest, more := strings.Cut(text, "\n")
		if units := utf16Units(part); units > 0 {
			line := &b.lines[len(b.lines)-1]
			if n := len(*line); n > 0 && (*line)[n-1] == class {
				(*line)[n-2] += units
			} else {
				*line = append(*line, units, class)
			}
		}
		if !more {
			return
		}
		b.lines = append(b.lines, nil)
		text = rest
	}
}

func utf16Units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}
