package codeintel

import "bytes"

// owner is a type or object whose body the scanner is in.
type owner struct {
	name string
	kind string
	// indent is that of the line that opens the body, and body that of its first member.
	indent, body int
}

var ownerKinds = set("class struct interface enum trait type object record protocol message service module extension namespace impl")

func (s *scanner) push(name, kind string, indent int) {
	s.owners = append(s.owners, owner{name: name, kind: kind, indent: indent, body: -1})
}

// leave drops the owners whose body ended before this line.
func (s *scanner) leave(trimmed []byte, indent int) {
	if c := trimmed[0]; c == '{' || c == ')' {
		return
	}
	for len(s.owners) > 0 && s.owners[len(s.owners)-1].indent >= indent {
		s.owners = s.owners[:len(s.owners)-1]
	}
}

// inBody returns the owner if this line is directly inside of its body.
func (s *scanner) inBody(indent int) *owner {
	if len(s.owners) == 0 {
		return nil
	}
	o := &s.owners[len(s.owners)-1]
	if o.kind == "function" {
		return nil
	}
	if o.body < 0 {
		o.body = indent
	}
	if o.body != indent {
		return nil
	}
	return o
}

func (s *scanner) ownerName() string {
	for i := len(s.owners) - 1; i >= 0; i-- {
		if s.owners[i].kind != "function" {
			return s.owners[i].name
		}
	}
	return ""
}

func (s *scanner) member(no int, line []byte, at span, kind, of string) {
	s.defs = append(s.defs, definition{name: string(line[at.start:at.end]), kind: kind, line: no, column: at.start, owner: of, nested: true})
}

func (s *scanner) word(line []byte, i int) string {
	if i < 0 || i >= len(s.spans) {
		return ""
	}
	return string(line[s.spans[i].start:s.spans[i].end])
}

// openBody records which type or object the following lines belong to.
func (s *scanner) openBody(line, trimmed []byte, indent int) {
	end := bytes.TrimRight(line, " \t\r")
	switch s.lang {
	case langRust:
		if bytes.HasPrefix(trimmed, []byte("impl")) || bytes.HasPrefix(trimmed, []byte("unsafe impl")) {
			name := ""
			depth := 0
			at := 0
			for i, c := range line {
				for at < len(s.spans) && s.spans[at].start == i {
					w := s.word(line, at)
					if depth == 0 && w != "impl" && w != "unsafe" && w != "for" && w != "where" && w != "dyn" {
						name = w
					}
					at++
				}
				if c == '<' {
					depth++
				} else if c == '>' {
					depth--
				} else if c == '{' {
					break
				}
			}
			s.push(name, "impl", indent)
		}
	case langJS:
		if end[len(end)-1] != '{' {
			return
		}
		if bytes.HasPrefix(trimmed, []byte("return {")) {
			for i := len(s.owners) - 1; i >= 0; i-- {
				if s.owners[i].kind == "function" {
					s.push(s.owners[i].name, "object", indent)
					return
				}
			}
		}
	}
}

// opened decides whether a new definition has members in the lines below.
func (s *scanner) opened(line []byte, name, kind string, indent int) {
	end := bytes.TrimRight(line, " \t\r")
	last := end[len(end)-1]
	switch {
	case s.lang == langJS && (kind == "constant" || kind == "variable"):
		if last == '{' && bytes.HasSuffix(bytes.TrimRight(end[:len(end)-1], " "), []byte("=")) {
			s.push(name, "object", indent)
		} else {
			s.push(name, "function", indent)
		}
	case s.lang == langGo && last != '{':
	case kind == "function" || kind == "method":
		s.push(name, "function", indent)
	case ownerKinds[kind] && last != ';' && last != '}':
		s.push(name, kind, indent)
	}
}

// bodyMember records the field or method that a line of a type introduces.
func (s *scanner) bodyMember(no int, line, trimmed []byte, indent int) bool {
	switch s.lang {
	case langPython:
		if len(s.spans) > 1 && s.word(line, 0) == "self" && s.spans[0].start == indent && s.spans[1].start == s.spans[0].end+1 {
			s.pythonAttribute(no, line)
			return true
		}
	case langRuby:
		if bytes.HasPrefix(trimmed, []byte("attr_")) && len(s.spans) > 0 {
			for _, sp := range s.spans[1:] {
				s.member(no, line, sp, "field", s.ownerName())
			}
			return true
		}
	}
	if s.lang == langJS {
		s.constructorFields(no, line)
	}
	o := s.inBody(indent)
	if o == nil || len(s.spans) == 0 {
		return false
	}
	switch s.lang {
	case langGo:
		return s.goMember(no, line, trimmed, indent, o)
	case langJS:
		return s.jsBodyMember(no, line, indent, o)
	case langPython:
		rest := bytes.TrimLeft(line[s.spans[0].end:], " ")
		if s.spans[0].start == indent && len(rest) > 1 && (rest[0] == ':' || rest[0] == '=' && rest[1] != '=') && !notFunctions[s.word(line, 0)] {
			s.member(no, line, s.spans[0], "field", o.name)
			return true
		}
	case langRust, langSwift, langJVM, langCSharp, langC, langDart, langPHP, langProto, langGQL:
		return s.typedMember(no, line, trimmed, indent, o)
	}
	return false
}

// constructorFields finds parameters such as "private store: Store", which are also fields of the class.
func (s *scanner) constructorFields(no int, line []byte) {
	if len(s.owners) == 0 || len(s.spans) == 0 {
		return
	}
	class := s.owners[len(s.owners)-1]
	if class.kind != "class" {
		return
	}
	inside := class.body >= 0 && s.spans[0].start > class.body
	for i := 0; i+1 < len(s.spans); i++ {
		if s.word(line, i) == "constructor" {
			inside = true
			continue
		}
		next := s.spans[i+1]
		if inside && isOneOf(s.word(line, i), "private", "public", "protected", "readonly") && !modifiers[s.word(line, i+1)] && next.end < len(line) && (line[next.end] == ':' || line[next.end] == '?') {
			s.member(no, line, next, "field", s.ownerName())
		}
	}
}

func (s *scanner) pythonAttribute(no int, line []byte) {
	sp := s.spans[1]
	rest := bytes.TrimLeft(line[sp.end:], " ")
	if len(rest) < 2 || rest[0] != ':' && (rest[0] != '=' || rest[1] == '=') {
		return
	}
	of := s.ownerName()
	key := of + "." + string(line[sp.start:sp.end])
	if s.attributes[key] {
		return
	}
	if s.attributes == nil {
		s.attributes = map[string]bool{}
	}
	s.attributes[key] = true
	s.member(no, line, sp, "field", of)
}

func (s *scanner) goMember(no int, line, trimmed []byte, indent int, o *owner) bool {
	first := s.spans[0]
	if first.start != indent && trimmed[0] != '*' {
		return true
	}
	rest := line[first.end:]
	switch {
	case len(rest) > 0 && rest[0] == '(':
		s.member(no, line, first, "method", o.name)
	case trimmed[0] == '*' || len(bytes.TrimSpace(rest)) == 0 || rest[0] == '.':
		at := first
		if len(rest) > 0 && rest[0] == '.' && len(s.spans) > 1 {
			at = s.spans[1]
		}
		s.member(no, line, at, "field", o.name)
		s.defs[len(s.defs)-1].embedded = true
	default:
		s.member(no, line, first, "field", o.name)
		for i := 1; i < len(s.spans) && string(line[s.spans[i-1].end:s.spans[i].start]) == ", "; i++ {
			s.member(no, line, s.spans[i], "field", o.name)
		}
	}
	return true
}

func (s *scanner) jsBodyMember(no int, line []byte, indent int, o *owner) bool {
	i := 0
	for i+1 < len(s.spans) && (modifiers[s.word(line, i)] || isOneOf(s.word(line, i), "get", "set", "accessor")) && line[s.spans[i].end] == ' ' {
		i++
	}
	name := s.spans[i]
	if i == 0 && name.start != indent && !(name.start == indent+1 && line[indent] == '#') {
		return false
	}
	rest := bytes.TrimRight(line[name.end:], " \t\r")
	kind := "field"
	switch {
	case len(rest) == 0:
		if o.kind != "enum" && o.kind != "object" {
			return false
		}
	case rest[0] == '(' || rest[0] == '<':
		if o.kind == "object" && rest[len(rest)-1] != '(' && !(rest[len(rest)-1] == '{' && (rest[0] == '<' || headOfMethod(rest))) {
			return false
		}
		kind = "method"
	case rest[0] == ',' || rest[0] == ';' || rest[0] == '!' || rest[0] == '?':
	case rest[0] == ':' || bytes.HasPrefix(rest, []byte(" =")):
		if value := bytes.TrimLeft(rest[1:], "= "); bytes.Contains(rest, []byte("=>")) && len(value) > 0 && (value[0] == '(' || bytes.HasPrefix(value, []byte("async"))) || bytes.HasPrefix(value, []byte("function")) {
			kind = "method"
		}
	default:
		return false
	}
	s.member(no, line, name, kind, o.name)
	if rest = bytes.TrimSpace(rest); len(rest) > 1 && rest[len(rest)-1] == '{' && kind == "method" {
		s.push(string(line[name.start:name.end]), "function", indent)
	}
	return true
}

// typedMember finds the fields of the languages that do not need rules of their own.
func (s *scanner) typedMember(no int, line, trimmed []byte, indent int, o *owner) bool {
	if trimmed[0] == '@' || trimmed[0] == '[' || trimmed[0] == '}' {
		return false
	}
	add := func(i int) bool {
		at := s.spans[i]
		if line[at.start] == '$' {
			at.start++
		}
		s.member(no, line, at, "field", o.name)
		return true
	}
	end := bytes.IndexAny(line, "=;{(")
	if end < 0 {
		end = len(line)
	}
	last := -1
	for i, sp := range s.spans {
		w := s.word(line, i)
		if sp.end > end {
			break
		}
		if isOneOf(w, "val", "var", "let", "case") && i+1 < len(s.spans) {
			return add(i + 1)
		}
		if notFunctions[w] || definers[s.lang][w] != "" {
			return false
		}
		last = i
	}
	if last < 0 {
		return false
	}
	switch s.lang {
	case langRust, langGQL:
		if colon := bytes.IndexByte(line, ':'); colon > 0 {
			for i, sp := range s.spans {
				if sp.end == colon || s.lang == langGQL && i == 0 {
					return add(i)
				}
			}
		}
	}
	rest := bytes.TrimSpace(line[s.spans[last].end:])
	if o.kind == "enum" {
		if s.spans[0].start == indent && (last == 0 || len(rest) > 0 && rest[0] == '=') {
			return add(0)
		}
		return false
	}
	if last == 0 || len(rest) == 0 || rest[0] == '(' || rest[0] == '{' && s.lang != langCSharp || rest[0] != ';' && rest[0] != '=' && rest[0] != '{' {
		return false
	}
	return add(last)
}
