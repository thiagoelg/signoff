package codeintel

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

type memory map[string]string

func (m memory) Tree(context.Context, string) ([]core.TreeEntry, error) {
	var out []core.TreeEntry
	for p := range m {
		out = append(out, core.TreeEntry{Path: p, OID: p})
	}
	return out, nil
}
func (m memory) FetchBlobs(context.Context, string, map[string]bool) error { return nil }
func (m memory) ReadBlobs(_ context.Context, oids []string, _ int, fn func(int, []byte)) error {
	for i, o := range oids {
		fn(i, []byte(m[o]))
	}
	return nil
}

func names(l lang, src string) []string {
	var out []string
	for _, d := range scanFile(l, []byte(src)).defs {
		out = append(out, fmt.Sprintf("%s:%s:%d", d.name, d.kind, d.line))
	}
	return out
}

func TestDefinitions(t *testing.T) {
	for _, tc := range []struct {
		lang lang
		src  string
		want string
	}{
		{langGo, "func Plain() {}\nfunc (r *Repo) Fetch(x int) {\n\tconst local = 1\n}\nconst (\n\tA = iota\n\tB\n)\ntype T struct {\n\tName string\n}\nvar v = f()", "Plain:function:1 Fetch:method:2 A:constant:6 B:constant:7 T:type:9 Name:field:10 v:variable:12"},
		{langJS, "export default async function main() {\n  const x = 1;\n  if (x) {\n  }\n  const go = () => 1;\n}\nexport const API = {\n  load: async (id) => id,\n};\nclass Foo extends Bar {\n  private render(a: string): void {\n  }\n  get size() {\n  }\n}\nexport type Id = string;\nconst { a, b } = x;", "main:function:1 go:constant:5 API:constant:7 load:method:8 Foo:class:10 render:method:11 size:method:13 Id:type:16"},
		{langPython, "LIMIT = 3\nclass A(B):\n    x = 1\n    async def run(self):\n        pass\n# def no():", "LIMIT:variable:1 A:class:2 x:field:3 run:method:4"},
		{langRust, "pub(crate) async fn go() {}\npub struct S;\nimpl S {\n    const fn k() {}\n}\nmacro_rules! m {}", "go:function:1 S:struct:2 k:function:4 m:macro:6"},
		{langJVM, "public final class Foo {\n    private static String name(int a) {\n        return compute(a);\n    }\n}\nfun top() = 1", "Foo:class:1 name:method:2 top:function:6"},
		{langC, "#define MAX 3\nstruct point {\n  int x;\n};\nstatic int add(int a, int b)\n{\n  return add(a, b);\n}\nvoid use(struct point *p);", "MAX:macro:1 point:struct:2 x:field:3 add:method:5 use:declaration:9"},
		{langRuby, "module A\n  class B\n    def self.make(x)\n    end\n  end\nend", "A:module:1 B:class:2 make:function:3"},
	} {
		if got := strings.Join(names(tc.lang, tc.src), " "); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.lang, got, tc.want)
		}
	}
}

func workspace(m memory) Workspace {
	return Workspace{Repo: core.RepoRef{Host: "h", Owner: "o", Repo: "r"}, SHA: "s", Source: m}
}

func TestNavigation(t *testing.T) {
	ws := workspace(memory{
		"go.mod":         "module example.com/m\n",
		"api/client.go":  "package api\n\n// Load reads it.\nfunc Load(id int) error {\n\treturn nil\n}\n",
		"other/x.go":     "package other\n\nfunc Load() {}\n",
		"main.go":        "package main\n\nimport \"example.com/m/api\"\n\nfunc main() {\n\tresult := api.Load(1)\n\tprint(result)\n}\n",
		"web/client.ts":  "export function Load() {\n}\nexport interface State {\n  loading: boolean;\n}\n",
		"docs/readme.md": "Load\n",
	})
	x := New(func(core.RepoStatus) {})
	ctx := context.Background()

	defs, err := x.Definition(ctx, ws, core.CodeQuery{Path: "main.go", Line: 6, Column: 15, Word: "Load", Qualifier: "api"})
	if err != nil {
		t.Fatal(err)
	}
	want := core.Location{Path: "api/client.go", Line: 4, Column: 5, Text: "func Load(id int) error {", Kind: "function"}
	if len(defs.Locations) != 1 || defs.Locations[0] != want {
		t.Errorf("definition: %+v", defs)
	}
	local, _ := x.Definition(ctx, ws, core.CodeQuery{Path: "main.go", Line: 7, Column: 7, Word: "result"})
	if len(local.Locations) != 1 || local.Locations[0].Line != 6 || local.Locations[0].Column != 1 {
		t.Errorf("local: %+v", local)
	}
	refs, _ := x.References(ctx, ws, core.CodeQuery{Path: "main.go", Line: 6, Column: 15, Word: "Load", Qualifier: "api"})
	var where []string
	for _, r := range refs.Locations {
		where = append(where, fmt.Sprintf("%s:%d", r.Path, r.Line))
	}
	if !reflect.DeepEqual(where, []string{"main.go:6", "api/client.go:4"}) {
		t.Errorf("references: %v", where)
	}
	hover, _ := x.Hover(ctx, ws, core.CodeQuery{Path: "main.go", Word: "Load", Qualifier: "api"})
	if hover.Signature != "func Load(id int) error" || hover.Docs != "// Load reads it." {
		t.Errorf("hover: %+v", hover)
	}
	syms, _ := x.Symbols(ctx, ws, "loa", 10)
	if len(syms) != 3 {
		t.Errorf("symbols without the field: %+v", syms)
	}
	text, _ := x.SearchText(ctx, ws, "RESULT :=")
	if len(text.Locations) != 0 {
		t.Errorf("uppercase search must be exact: %+v", text)
	}
	text, _ = x.SearchText(ctx, ws, "result :=")
	if len(text.Locations) != 1 {
		t.Errorf("text search: %+v", text)
	}
}
