package codeintel

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

// Repositories hold broken and unusual files, and none of them may stop the program.
func FuzzNavigation(f *testing.F) {
	for file, text := range samples {
		f.Add(file, text, uint64(1))
	}
	f.Fuzz(func(t *testing.T, file, text string, seed uint64) {
		if languageOf(file) == "" || len(text) > 4000 {
			t.Skip()
		}
		x := New(func(core.RepoStatus) {})
		ws := workspace(memory{file: text})
		src := readText(file, []byte(text))
		random := rand.New(rand.NewPCG(seed, seed))
		for no, line := range src.raw {
			for _, sp := range identifiers(line, nil) {
				if random.IntN(4) > 0 {
					continue
				}
				q := core.CodeQuery{Path: file, Line: no + 1, Column: utf16Column(line, sp.start), Word: string(line[sp.start:sp.end])}
				if _, err := x.Definition(context.Background(), ws, q); err != nil {
					t.Fatal(err)
				}
				if _, err := x.References(context.Background(), ws, q); err != nil {
					t.Fatal(err)
				}
				if _, err := x.Hover(context.Background(), ws, q); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
}

var samples = map[string]string{
	"a.go":    "package a\n\nimport (\n\tx \"fmt\"\n)\n\ntype T struct {\n\tx.Stringer\n\tName, B string\n}\n\nfunc (t *T) Run(a, b int) (err error) {\n\tif v, ok := t.f(a); ok {\n\t\treturn v\n\t} else {\n\t\tx.Print(`a\nb`, 'c')\n\t}\n\treturn T{Name: a}\n}\n",
	"a.tsx":   "import { a as b, type C } from \"./b\";\nexport class D extends C {\n  constructor(private x: C) {}\n  run = async ({ a, b: [c] }: { a: string }) => `x ${a + `${c}`} y`;\n}\nexport const [q, setQ] = f<{ a: 1 }>();\nfunction V(props: P & { z: number }) {\n  return <A b={props.z} c={[1].map((x) => x.y)} />;\n}\n",
	"a.py":    "from .b import (\n  c as d,\n)\nclass A(B):\n    x: int = 1\n    def run(self, *args, k=2):\n        self.y = f\"{k + 1} {args!r}\"\n        for a, b in args:\n            pass\n        return [z for z in self.y if a]\n",
	"a.rs":    "impl<'a, T> Foo for Bar<'a, T> {\n    pub fn run(&self, x: u8) -> Option<u8> {\n        let Some(y) = self.z.map(|v| v + x) else { return None };\n        match y { n => n }\n    }\n}\n",
	"A.java":  "import a.b.C;\npublic class A<T> extends C {\n    private final List<T> items = new ArrayList<>();\n    @Override\n    public void run(int a, String... b) {\n        for (T t : items) { t.go(x -> x + a); }\n    }\n}\n",
	"a.rb":    "class A < B\n  attr_reader :x, :y\n  def run(a, b = 1)\n    a.each { |v, w| puts \"#{v + b}\" }\n  end\nend\n",
	"a.php":   "<?php\nclass A {\n  private $x = 1;\n  function run(int $a) { foreach ($a as $k => $v) { $this->x = $v; } } # c\n}\n",
	"a.sh":    "run() {\n  local a=1 # x\n  for b in $a; do echo \"$b\"; done\n}\nattr_\n",
	"a.c":     "#define X 1\nstruct p {\n  int x;\n};\nint add(struct p *a, int b)\n{\n  return a->x + b * X;\n}\n",
	"a.swift": "class A: B {\n  var x: Int = 1\n  func run(_ a: Int) { guard let y = a else { return }; print(\"\\(y + 1)\") }\n}\n",
	"a.kt":    "class A(val x: Int) : B() {\n  fun run(a: Int) = listOf(a).map { b -> \"${b + x}\" }\n}\n",
	"a.lua":   "--[[ x\n]]\nlocal function f(a) for i, v in pairs(a) do print(i) end end\n",
	"a.ex":    "defmodule A do\n  def run(a), do: \"#{a}\"\nend\n",
	"a.cs":    "class A : B {\n  int X { get; set; }\n  void Run(int a) { var b = $\"{a + X}\"; }\n}\n",
}
