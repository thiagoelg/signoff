// Package highlight turns source text into compact per-line color tokens.
package highlight

import (
	"container/list"
	"path"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/thiagoelg/signoff/internal/core"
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
	c := newClassifier(lexer.Config().Name, tokens)
	b := builder{lines: core.Tokens{nil}}
	for i, t := range tokens {
		b.add(t.Value, c.next(i))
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
