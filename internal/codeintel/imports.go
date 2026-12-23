package codeintel

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"
)

// imported is a name that a file takes from another module.
type imported struct {
	spot
	module string
	// name is what the module calls it. It is empty if the name stands for the whole module.
	name string
}

const defaultExport = "default"

type imports struct {
	names map[string]imported
	// open lists the modules of which the file imports every name.
	open []string
	// exports maps the names that a file exports to what the file itself calls them, where the two differ.
	exports map[string]string
}

var (
	jsImport     = regexp.MustCompile(`(?m)^[ \t]*(?:import|export)\s+(?:type\s+)?((?:[\w$]+\s*,?\s*)?(?:\{[^}]*\}|\*\s+as\s+[\w$]+)?)\s*from\s*['"]([^'"\n]+)['"]`)
	jsExportList = regexp.MustCompile(`(?m)^[ \t]*export\s*(?:type\s*)?\{([^}]*)\}[ \t]*(?:;|$)`)
	jsDefault    = regexp.MustCompile(`(?m)^export\s+default\s+(?:async\s+)?(?:abstract\s+)?(?:function\s*\*?|class)?\s*([\w$]+)`)
	jsRequire    = regexp.MustCompile(`(?m)^[ \t]*(?:const|let|var)\s+([\w$]+|\{[^}]*\})\s*=\s*require\(\s*['"]([^'"\n]+)['"]`)
	jsExportAll  = regexp.MustCompile(`(?m)^[ \t]*export\s*\*\s*from\s*['"]([^'"\n]+)['"]`)
	pythonFrom   = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+([\w.]+)[ \t]+import[ \t]+(\([^)]*\)|(?:[^\n\\]|\\\n)*)`)
	pythonImport = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([^\n#]+)`)
	goImport     = regexp.MustCompile(`^\s*(?:import\s+)?([\w.]+\s+)?"([^"]+)"`)
	goVersion    = regexp.MustCompile(`^v\d+$|\.v\d+$`)
	importedName = regexp.MustCompile(`(?:type\s+)?([\w$*]+)(?:\s+as\s+([\w$]+))?`)
)

func (t *text) imports() *imports {
	im := &imports{names: map[string]imported{}, exports: map[string]string{}}
	switch t.lang {
	case langGo:
		im.readGo(t)
	case langJS:
		im.readJS(bytes.Join(t.raw, []byte("\n")))
	case langPython:
		im.readPython(bytes.Join(t.raw, []byte("\n")))
	}
	return im
}

func (im *imports) readGo(t *text) {
	group := false
	for no, line := range t.raw {
		trimmed := bytes.TrimSpace(line)
		switch {
		case bytes.HasPrefix(trimmed, []byte("import (")):
			group = true
			continue
		case group && len(trimmed) > 0 && trimmed[0] == ')':
			group = false
			continue
		case bytes.HasPrefix(line, []byte("func ")), bytes.HasPrefix(line, []byte("type ")):
			return
		case !group && !bytes.HasPrefix(line, []byte("import ")):
			continue
		}
		m := goImport.FindSubmatchIndex(line)
		if m == nil {
			continue
		}
		module := string(line[m[4]:m[5]])
		name := path.Base(module)
		if goVersion.MatchString(name) {
			if trimmed := goVersion.ReplaceAllString(name, ""); trimmed != "" {
				name = trimmed
			} else {
				name = path.Base(path.Dir(module))
			}
		}
		at := spot{no, m[4]}
		if m[2] >= 0 {
			name = string(bytes.TrimSpace(line[m[2]:m[3]]))
			at.col = m[2]
		}
		if name == "." {
			im.open = append(im.open, module)
			continue
		}
		im.names[name] = imported{spot: at, module: module}
	}
}

func spotAt(data []byte, offset int) spot {
	return spot{bytes.Count(data[:offset], []byte("\n")), offset - 1 - bytes.LastIndexByte(data[:offset], '\n')}
}

// readNames reads a list such as "a, b as c" that starts at an offset of the data.
func (im *imports) readNames(data []byte, from, to int, module string) {
	for _, m := range importedName.FindAllSubmatchIndex(data[from:to], -1) {
		name, at := string(data[from+m[2]:from+m[3]]), from+m[2]
		local := name
		if m[4] >= 0 {
			local, at = string(data[from+m[4]:from+m[5]]), from+m[4]
		}
		if name == "*" {
			name = ""
			if local == "*" {
				im.open = append(im.open, module)
				continue
			}
		}
		im.names[local] = imported{spot: spotAt(data, at), module: module, name: name}
	}
}

func (im *imports) readJS(data []byte) {
	for _, re := range []*regexp.Regexp{jsImport, jsRequire} {
		for _, m := range re.FindAllSubmatchIndex(data, -1) {
			module := string(data[m[4]:m[5]])
			before := len(im.names)
			im.readNames(data, m[2], m[3], module)
			first := importedName.FindSubmatch(data[m[2]:m[3]])
			if len(im.names) == before || data[m[2]] == '{' || data[m[2]] == '*' {
				continue
			}
			local := im.names[string(first[1])]
			local.name = defaultExport
			if re == jsRequire {
				local.name = ""
			}
			im.names[string(first[1])] = local
		}
	}
	for _, m := range jsExportList.FindAllSubmatch(data, -1) {
		for _, pair := range importedName.FindAllSubmatch(m[1], -1) {
			if len(pair[2]) > 0 {
				im.exports[string(pair[2])] = string(pair[1])
			}
		}
	}
	if m := jsDefault.FindSubmatch(data); m != nil {
		im.exports[defaultExport] = string(m[1])
	}
	for _, m := range jsExportAll.FindAllSubmatch(data, -1) {
		im.open = append(im.open, string(m[1]))
	}
}

func (im *imports) readPython(data []byte) {
	for _, m := range pythonFrom.FindAllSubmatchIndex(data, -1) {
		im.readNames(data, m[4], m[5], string(data[m[2]:m[3]]))
	}
	for _, m := range pythonImport.FindAllSubmatchIndex(data, -1) {
		at := spotAt(data, m[2])
		for part := range strings.SplitSeq(string(data[m[2]:m[3]]), ",") {
			fields := strings.Fields(part)
			if len(fields) == 0 {
				continue
			}
			local, _, _ := strings.Cut(fields[0], ".")
			module := fields[0]
			if len(fields) == 3 {
				local = fields[2]
			}
			im.names[local] = imported{spot: at, module: module}
		}
	}
}

// moduleFiles returns the files of the snapshot that a module name stands for.
// known is false if the module is not part of the repository.
func (s *snapshot) moduleFiles(l lang, from, module string) (files []int, known bool) {
	switch l {
	case langGo:
		dir, ok := s.goDir(module)
		if !ok {
			return nil, false
		}
		return s.dirs[dir], true
	case langPython:
		return s.pythonModule(from, module)
	case langJS:
		return s.jsModule(from, module)
	}
	return nil, false
}

func (s *snapshot) goDir(module string) (string, bool) {
	for dir, name := range s.goModules {
		if module == name || strings.HasPrefix(module, name+"/") {
			dir = path.Join(dir, strings.TrimPrefix(module, name))
			if _, ok := s.dirs[dir]; ok {
				return dir, true
			}
		}
	}
	return "", false
}

func (s *snapshot) pythonModule(from, module string) ([]int, bool) {
	dots := len(module) - len(strings.TrimLeft(module, "."))
	rest := strings.ReplaceAll(module[dots:], ".", "/")
	if dots > 0 {
		dir := path.Dir(from)
		for range dots - 1 {
			dir = path.Dir(dir)
		}
		rest = path.Join(dir, rest)
	}
	var out []int
	for _, name := range []string{rest + ".py", rest + "/__init__.py", rest + ".pyi"} {
		for _, i := range s.endingWith(name, dots > 0) {
			root := path.Dir(strings.TrimSuffix(s.files[i].Path, name) + "x")
			if _, inside := s.byPath[path.Join(root, "__init__.py")]; dots > 0 || !inside {
				out = append(out, i)
			}
		}
	}
	if len(out) == 0 && rest != "" && dots > 0 {
		out = s.dirs[rest]
	}
	return out, len(out) > 0
}

var jsEndings = []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".mts", ".d.ts", ".vue", ".svelte", "/index.ts", "/index.tsx", "/index.js", "/index.jsx", "/index.mjs", "/src/index.ts", "/src/index.tsx"}

func (s *snapshot) jsModule(from, module string) ([]int, bool) {
	relative := strings.HasPrefix(module, ".")
	if out := s.ownPackage(module); len(out) > 0 {
		return out, true
	}
	rest := module
	if relative {
		rest = path.Join(path.Dir(from), module)
	} else if first, tail, ok := strings.Cut(module, "/"); ok && len(first) > 0 && !(first[0] >= 'a' && first[0] <= 'z') {
		rest = tail
	}
	bases := []string{rest}
	if ext := path.Ext(rest); isOneOf(ext, ".js", ".mjs", ".jsx") {
		// TypeScript names the file that the compiler writes.
		bases = append(bases, strings.TrimSuffix(rest, ext))
	}
	var out []int
	for _, base := range bases {
		for _, ending := range jsEndings {
			out = append(out, s.endingWith(base+ending, relative)...)
			if relative && len(out) > 0 {
				return out, true
			}
		}
	}
	// The part before an alias such as "~/api" is unknown. The file closest to the root is the best match.
	depth := func(i int) int {
		return strings.Count(strings.TrimSuffix(s.files[i].Path, path.Ext(s.files[i].Path)), "/")
	}
	slices.SortStableFunc(out, func(a, b int) int { return depth(a) - depth(b) })
	return out[:min(len(out), 1)], relative || len(out) > 0
}

// ownPackage finds the file for a package of the repository, as in a monorepo.
func (s *snapshot) ownPackage(module string) []int {
	name, rest := module, ""
	for {
		if dir, ok := s.jsPackages[name]; ok {
			for _, folder := range []string{"src", "source", "lib", "."} {
				for _, ending := range jsEndings {
					if out := s.endingWith(path.Join(dir, folder, rest)+ending, true); len(out) > 0 {
						return out
					}
				}
			}
			return nil
		}
		parent, last := path.Split(name)
		if parent == "" {
			return nil
		}
		name, rest = strings.TrimSuffix(parent, "/"), path.Join(last, rest)
	}
}

// endingWith finds files by their path, or by the end of it if the path is not exact.
func (s *snapshot) endingWith(name string, exact bool) []int {
	name = path.Clean(name)
	if i, ok := s.byPath[name]; ok {
		return []int{i}
	}
	if exact {
		return nil
	}
	var out []int
	for _, i := range s.byName[path.Base(name)] {
		if strings.HasSuffix(s.files[i].Path, "/"+name) {
			out = append(out, i)
		}
	}
	slices.Sort(out)
	return out
}
