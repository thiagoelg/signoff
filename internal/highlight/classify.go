package highlight

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// Token classes. The web UI maps the numbers to colors.
const (
	plain = iota
	keyword
	str
	comment
	constant
	function
	className
	tag
	inserted
	deleted
)

// grammar holds what GitHub colors differently from one language to the next.
type grammar struct {
	operator     int
	wordOperator int
	call         int
	memberCall   int
	created      int
	keys         bool
	classes      bool
	script       bool
	preprocessor bool
}

var (
	common = grammar{wordOperator: keyword, call: function, memberCall: function}
	script = grammar{
		operator: constant, wordOperator: keyword, call: function, memberCall: function,
		created: className, keys: true, classes: true, script: true,
	}
	grammars = map[string]grammar{
		"TypeScript": script,
		"JavaScript": script,
		"react":      script,
		"Go":         {operator: constant, memberCall: constant, keys: true},
		"Python":     {operator: constant, wordOperator: constant, call: function, memberCall: constant, classes: true},
		"Ruby":       {operator: constant, wordOperator: keyword, call: function, memberCall: function},
		"C":          {operator: constant, call: function, memberCall: constant, preprocessor: true},
		"C++":        {wordOperator: keyword, call: function, memberCall: constant, preprocessor: true},
		"C#":         {operator: constant, wordOperator: keyword, call: function, memberCall: function, preprocessor: true},
		"Bash":       {operator: keyword, wordOperator: keyword, call: function, memberCall: function},
	}
)

// classifier colors the same things as GitHub, which looks at the role of a name and not only at its spelling.
type classifier struct {
	grammar
	tokens   []chroma.Token
	language string
	brackets []byte
}

func newClassifier(language string, tokens []chroma.Token) *classifier {
	g, ok := grammars[language]
	if !ok {
		g = common
	}
	return &classifier{grammar: g, tokens: tokens, language: language}
}

// next must be called for every token in order, because it follows the open brackets.
func (c *classifier) next(i int) int {
	t := c.tokens[i]
	switch {
	case t.Type == chroma.CommentPreprocFile:
		return str
	case t.Type == chroma.CommentPreproc:
		if c.preprocessor {
			return keyword
		}
		return plain
	case t.Type.InCategory(chroma.Comment):
		return comment
	case t.Type == chroma.LiteralStringDoc && c.language != "Python":
		return comment
	case t.Type.InSubCategory(chroma.LiteralNumber):
		return constant
	case t.Type.InCategory(chroma.Literal):
		return str
	case t.Type == chroma.GenericInserted:
		return inserted
	case t.Type == chroma.GenericDeleted:
		return deleted
	case t.Type == chroma.GenericHeading || t.Type == chroma.GenericSubheading:
		return keyword
	case t.Type == chroma.OperatorWord:
		return c.wordOperator
	case t.Type.InCategory(chroma.Keyword):
		return c.keywordClass(i)
	case t.Type.InCategory(chroma.Name):
		return c.nameClass(i)
	}
	c.follow(t.Value)
	if c.language == "Bash" && t.Value == "=" && c.at(i-1) != " " {
		return plain
	}
	if c.isOperator(t.Value) {
		return c.operator
	}
	return plain
}

func (c *classifier) follow(value string) {
	for _, b := range []byte(value) {
		switch b {
		case '(', '[', '{':
			c.brackets = append(c.brackets, b)
		case ')', ']', '}':
			if len(c.brackets) > 0 {
				c.brackets = c.brackets[:len(c.brackets)-1]
			}
		}
	}
}

func (c *classifier) isOperator(value string) bool {
	if value == "" || value == "->" && c.language != "C" {
		return false
	}
	if value == "?" || value == ":" {
		return c.language == "C" || c.language == "C#"
	}
	return strings.Trim(value, "=<>!+-*/%&|^~:") == "" && value != "::" || value == "..."
}

var literals = []string{"true", "false", "null", "undefined", "nil", "None", "True", "False"}

func (c *classifier) keywordClass(i int) int {
	t := c.tokens[i]
	switch {
	case c.language == "CSS":
		if t.Type == chroma.KeywordConstant {
			return plain
		}
		return constant
	case t.Type == chroma.KeywordConstant || slices.Contains(literals, t.Value):
		return constant
	case t.Value == "this" || t.Value == "self":
		return plain
	case t.Type == chroma.KeywordType:
		// The TypeScript lexer takes every word after a colon for a type.
		return c.nameClass(i)
	case strings.HasPrefix(t.Value, "@"):
		return function
	}
	return keyword
}

var shellDeclarations = []string{"local", "export", "declare", "readonly", "unset"}

func (c *classifier) nameClass(i int) int {
	t := c.tokens[i]
	first, _ := utf8.DecodeRuneInString(t.Value)
	capital := unicode.IsUpper(first)
	called := strings.HasPrefix(c.at(i+1), "(")
	member := c.isMember(i)
	switch {
	case t.Type == chroma.NameBuiltinPseudo:
		return plain
	case t.Type == chroma.NameDecorator && c.language == "Java":
		return constant
	case t.Type == chroma.NameDecorator:
		return function
	case t.Type == chroma.NameTag && !c.script:
		return tag
	case c.beside(i, -1) == "new":
		return c.created
	case called && member:
		return c.memberCall
	case c.isDeclaredFunction(i):
		return function
	case called && capital && c.language == "Rust":
		return className
	case called:
		return c.call
	case member || t.Type == chroma.NameAttribute || t.Type == chroma.NameProperty || c.isKey(i):
		return constant
	case len(t.Value) > 1 && capital && strings.ToUpper(t.Value) == t.Value:
		return constant
	case c.language == "Bash" && slices.Contains(shellDeclarations, t.Value):
		return keyword
	case c.language == "Bash" && t.Type == chroma.NameBuiltin:
		return constant
	case capital && c.classes && !c.isType(i):
		return className
	}
	return plain
}

func (c *classifier) at(i int) string {
	if i < 0 || i >= len(c.tokens) {
		return ""
	}
	return c.tokens[i].Value
}

// beside returns the closest token in a direction that is not blank.
func (c *classifier) beside(i, step int) string {
	for i += step; i >= 0 && i < len(c.tokens); i += step {
		if value := strings.TrimSpace(c.tokens[i].Value); value != "" {
			return value
		}
	}
	return ""
}

func (c *classifier) isDeclaredFunction(i int) bool {
	kind := c.tokens[i].Type
	if kind != chroma.NameFunction && kind != chroma.NameFunctionMagic {
		return false
	}
	// The Go lexer also marks calls. A declaration follows "func" or the receiver.
	before := c.beside(i, -1)
	return c.language != "Go" || before == "func" || before == ")"
}

func (c *classifier) isMember(i int) bool {
	before := c.at(i - 1)
	arrow := before == "->" || before == ">" && c.at(i-2) == "-"
	if !arrow && before != "." && before != "?." {
		return false
	}
	return c.language != "Go" || !c.isGoType(i-2)
}

// isGoType reports whether the package name at i starts a type, as in "w http.ResponseWriter" or "[]http.Handler".
func (c *classifier) isGoType(i int) bool {
	i--
	for c.at(i) == "*" {
		i--
	}
	before := c.at(i)
	if before == "]" {
		return true
	}
	if before != " " || i == 0 {
		return false
	}
	previous := c.tokens[i-1]
	return previous.Type.InCategory(chroma.Name) || previous.Value == ")"
}

var declarations = []string{"let", "const", "var"}

// isKey reports the names of fields in objects and types, as in "{ name: value }".
func (c *classifier) isKey(i int) bool {
	inBraces := len(c.brackets) > 0 && c.brackets[len(c.brackets)-1] == '{'
	if !c.keys || !inBraces || slices.Contains(declarations, c.beside(i, -1)) {
		return false
	}
	after := c.at(i + 1)
	return strings.TrimSpace(after) == ":" && !strings.Contains(after+c.at(i+2), "\n")
}

var (
	beforeType = []string{":", ">", "|", "&", "[", "as", "is", "keyof", "interface", "type", "implements", "satisfies"}
	afterType  = []string{">", "|", "&", "extends"}
)

func (c *classifier) isType(i int) bool {
	before, after := c.beside(i, -1), c.beside(i, 1)
	if before == "<" || before == "/" {
		// A name before the bracket makes it "List<T>" and not the JSX tag "<Card>".
		return i >= 2 && (c.tokens[i-2].Type.InCategory(chroma.Name) || c.tokens[i-2].Type == chroma.KeywordType)
	}
	return slices.Contains(beforeType, before) || c.script && slices.Contains(afterType, after)
}
