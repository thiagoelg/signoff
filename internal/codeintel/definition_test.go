package codeintel

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/thiagoelg/signoff/internal/core"
)

// at removes the marks from a file with one name in marks, as in "return «x»", and returns the query for it.
func at(t *testing.T, files memory) core.CodeQuery {
	t.Helper()
	for file, text := range files {
		start := strings.Index(text, "«")
		if start < 0 {
			continue
		}
		end := strings.Index(text, "»")
		before := text[:start]
		word := text[start+len("«") : end]
		files[file] = before + word + text[end+len("»"):]
		line := before[strings.LastIndexByte(before, '\n')+1:]
		return core.CodeQuery{Path: file, Line: strings.Count(before, "\n") + 1, Column: utf8.RuneCountInString(line), Word: word}
	}
	t.Fatal("no marked name")
	return core.CodeQuery{}
}

func places(found []core.Location) string {
	var out []string
	for _, l := range found {
		out = append(out, fmt.Sprintf("%s:%d", l.Path, l.Line))
	}
	return strings.Join(out, " ")
}

func TestDefinitionFollowsScopesImportsAndTypes(t *testing.T) {
	const module = "module example.com/m\n"
	for _, tc := range []struct {
		name  string
		files memory
		want  string
	}{
		{"Go: a parameter hides a function of another file", memory{"a.go": "package a\n\nfunc f(run int) int {\n\treturn «run»\n}\n", "b.go": "package a\n\nfunc run() {}\n"}, "a.go:3"},
		{"Go: a name that is assigned again", memory{"a.go": "package a\n\nfunc f() {\n\tx, err := g()\n\ty, err := g()\n\tprint(x, y, «err»)\n}\n"}, "a.go:4"},
		{"Go: the value of a variable with the same name", memory{"a.go": "package a\n\nfunc f(x any) {\n\tswitch x := «x».(type) {\n\t}\n}\n"}, "a.go:3"},
		{"Go: a function of an imported package", memory{"go.mod": module, "a.go": "package a\n\nimport \"example.com/m/b\"\n\nvar _ = b.«Run»()\n", "b/b.go": "package b\n\nfunc Run() {}\n", "c/c.go": "package c\n\nfunc Run() {}\n"}, "b/b.go:3"},
		{"Go: a function from outside of the repository", memory{"go.mod": module, "a.go": "package a\n\nimport \"errors\"\n\nvar _ = errors.«New»(\"\")\n", "b/b.go": "package b\n\nfunc New() {}\n"}, ""},
		{"Go: the method of the type of a variable", memory{"a.go": "package a\n\ntype T struct{}\n\nfunc (T) Close() {}\n\ntype U struct{}\n\nfunc (*U) Close() {}\n\nfunc newU() *U { return nil }\n\nfunc f() {\n\tu := newU()\n\tu.«Close»()\n}\n"}, "a.go:9"},
		{"Go: a field of an embedded type", memory{"a.go": "package a\n\ntype Base struct {\n\tHost string\n}\n\ntype T struct {\n\tBase\n}\n\ntype Other struct {\n\tHost string\n}\n\nfunc f(t T) string { return t.«Host» }\n"}, "a.go:4"},
		{"Go: the field that a literal sets", memory{"a.go": "package a\n\ntype T struct {\n\tName string\n}\n\ntype U struct {\n\tName string\n}\n\nvar all = []U{{«Name»: \"x\"}}\n"}, "a.go:8"},
		{"TypeScript: an import through another module", memory{"src/a.ts": "import { run } from \"~/lib\";\n«run»();\n", "src/lib/index.ts": "export { run } from \"./run\";\n", "src/lib/run.ts": "export function run() {}\n", "src/z.ts": "export function run() {}\n"}, "src/lib/run.ts:1"},
		{"TypeScript: an import from outside of the repository", memory{"a.ts": "import { run } from \"library\";\n«run»();\n", "b.ts": "export function run() {}\n"}, "a.ts:1"},
		{"TypeScript: a package of the same repository", memory{"packages/core/package.json": `{"name":"@x/core"}`, "packages/core/src/index.ts": "export const run = () => 1;\n", "packages/app/a.ts": "import { run } from \"@x/core\";\n«run»();\n"}, "packages/core/src/index.ts:1"},
		{"TypeScript: a property of the parameter", memory{"a.tsx": "interface Props {\n  name: string;\n}\ninterface Other {\n  name: string;\n}\nfunction View(props: Props) {\n  return props.«name»;\n}\n"}, "a.tsx:2"},
		{"TypeScript: an attribute of a component", memory{"a.tsx": "interface Props {\n  name: string;\n}\nfunction View(props: Props) {\n  return null;\n}\nconst x = <View «name»=\"a\" />;\n"}, "a.tsx:2"},
		{"TypeScript: an item in a callback", memory{"a.ts": "interface User {\n  id: string;\n}\ninterface Other {\n  id: string;\n}\nfunction f(users: User[]) {\n  return users.map((u) => u.«id»);\n}\n"}, "a.ts:2"},
		{"TypeScript: a member of an inherited class", memory{"a.ts": "class Base {\n  run() {\n  }\n}\nclass A extends Base {\n  go() {\n    this.«run»();\n  }\n}\n", "b.ts": "class B {\n  run() {\n  }\n}\n"}, "a.ts:2"},
		{"TypeScript: a function further down", memory{"a.ts": "function f() {\n  const go = () => «later»();\n  const later = () => 1;\n}\n"}, "a.ts:3"},
		{"Python: a name from another module", memory{"app/a.py": "from .b import run as go\n\n«go»()\n", "app/b.py": "def run():\n    pass\n", "app/c.py": "def run():\n    pass\n"}, "app/b.py:1"},
		{"Python: an attribute of the object", memory{"a.py": "class A:\n    def __init__(self):\n        self.x = 1\n\n    def f(self):\n        return self.«x»\n\nclass B:\n    x = 2\n"}, "a.py:3"},
		{"Python: a name from an inner block", memory{"a.py": "def f(a):\n    if a:\n        x = 1\n    return «x»\n"}, "a.py:3"},
		{"Java: a local variable", memory{"A.java": "class A {\n    void run(int count) {\n        List<String> names = load();\n        print(«names»);\n    }\n}\n", "B.java": "class B {\n    String names;\n}\n"}, "A.java:3"},
		{"Java: a field of the class", memory{"A.java": "class A {\n    private final int count = 1;\n    int run() {\n        return «count»;\n    }\n}\n"}, "A.java:2"},
		{"Kotlin: a parameter", memory{"a.kt": "fun run(count: Int): Int {\n    return «count»\n}\n"}, "a.kt:1"},
		{"C#: a parameter", memory{"A.cs": "class A {\n    int Run(int count)\n    {\n        return «count»;\n    }\n}\n"}, "A.cs:2"},
		{"C: a field", memory{"a.c": "struct p {\n  int size;\n};\nint f(struct p *a) {\n  return a->«size»;\n}\n"}, "a.c:2"},
		{"Rust: a field", memory{"a.rs": "struct A {\n    size: u8,\n}\nimpl A {\n    fn f(&self) -> u8 {\n        self.«size»\n    }\n}\n"}, "a.rs:2"},
		{"Rust: a variable that hides another one", memory{"a.rs": "fn f() {\n    let x = 1;\n    let x = 2;\n    g(«x»);\n}\n"}, "a.rs:3"},
		{"Ruby: a parameter of a block", memory{"a.rb": "def f(list)\n  list.each do |item|\n    puts «item»\n  end\nend\n"}, "a.rb:2"},
		{"PHP: a parameter", memory{"a.php": "<?php\nfunction f($a) {\n  return «$a»;\n}\n"}, "a.php:2"},
		{"Swift: a constant", memory{"a.swift": "func f(_ a: Int) -> Int {\n  let b = a\n  return «b»\n}\n"}, "a.swift:2"},
	} {
		q := at(t, tc.files)
		found, err := New(func(core.RepoStatus) {}).Definition(context.Background(), workspace(tc.files), q)
		if err != nil {
			t.Fatal(err)
		}
		if got := places(found.Locations); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestReferencesLeaveOutOtherThingsWithTheSameName(t *testing.T) {
	files := memory{
		"go.mod": "module example.com/m\n",
		"a.go":   "package a\n\ntype T struct{}\n\nfunc (T) «Close»() {}\n\n// Close is not a use.\nfunc f(t T, close func()) {\n\tt.Close()\n\tclose()\n}\n",
		"b/b.go": "package b\n\nimport \"example.com/m\"\n\ntype U struct{}\n\nfunc (U) Close() {}\n\nfunc f(t a.T, u U) {\n\tu.Close()\n}\n",
	}
	q := at(t, files)
	found, err := New(func(core.RepoStatus) {}).References(context.Background(), workspace(files), q)
	if err != nil {
		t.Fatal(err)
	}
	if got := places(found.Locations); got != "a.go:5 a.go:9" {
		t.Errorf("got %q", got)
	}
}
