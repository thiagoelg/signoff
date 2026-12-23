package lsp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/thiagoelg/signoff/internal/codeintel"
	"github.com/thiagoelg/signoff/internal/core"
)

type folder map[string]string

func (m folder) Tree(context.Context, string) ([]core.TreeEntry, error) {
	var out []core.TreeEntry
	for p := range m {
		out = append(out, core.TreeEntry{Path: p, OID: p})
	}
	return out, nil
}
func (m folder) FetchBlobs(context.Context, string, map[string]bool) error { return nil }
func (m folder) ReadBlobs(context.Context, []string, int, func(int, []byte)) error {
	return nil
}
func (m folder) Checkout(_ context.Context, _, target string) error {
	for p, text := range m {
		file := filepath.Join(target, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func waitReady(t *testing.T, p *Provider, ws codeintel.Workspace, file string) {
	t.Helper()
	for range 200 {
		if p.Ready(ws, file) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("not ready: %+v", p.Status(ws))
}

func TestRealServers(t *testing.T) {
	for _, tc := range []struct {
		server string
		files  folder
		query  core.CodeQuery
		want   core.Location
		hover  string
	}{
		{"gopls", folder{
			"go.mod":   "module example.com/x\n\ngo 1.20\n",
			"a/a.go":   "package a\n\ntype T struct{}\n\n// Run runs.\nfunc (T) Run() int { return 1 }\n",
			"b/run.go": "package b\n\nfunc Run() {}\n",
			"main.go":  "package main\n\nimport \"example.com/x/a\"\n\nfunc main() {\n\tt := a.T{}\n\tt.Run()\n}\n",
		}, core.CodeQuery{Path: "main.go", Line: 7, Column: 3, Word: "Run"}, core.Location{Path: "a/a.go", Line: 6, Column: 9, Text: "func (T) Run() int { return 1 }"}, "func (a.T) Run() int"},
		{"clangd", folder{
			"a.cpp": "int helper(int x) { return x; }\nint main() { return helper(1); }\n",
		}, core.CodeQuery{Path: "a.cpp", Line: 2, Column: 21, Word: "helper"}, core.Location{Path: "a.cpp", Line: 1, Column: 4, Text: "int helper(int x) { return x; }"}, "helper"},
	} {
		t.Run(tc.server, func(t *testing.T) {
			t.Parallel()
			installed := false
			for i := range Catalog {
				installed = installed || Catalog[i].Name == tc.server && Catalog[i].find() != nil
			}
			if !installed {
				t.Skip(tc.server + " is not installed")
			}
			p := New(filepath.Join(t.TempDir(), "trees"), func(core.RepoRef) bool { return false })
			defer p.Close()
			ws := codeintel.Workspace{SHA: "s", Source: tc.files, Focus: []string{tc.query.Path}}
			p.Prepare(ws)
			waitReady(t, p, ws, tc.query.Path)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			got, err := p.Definition(ctx, ws, tc.query)
			if err != nil || len(got) != 1 || got[0] != tc.want {
				t.Errorf("definition: %+v %v", got, err)
			}
			refs, err := p.References(ctx, ws, tc.query)
			if err != nil || len(refs) != 2 {
				t.Errorf("references: %+v %v", refs, err)
			}
			hover, err := p.Hover(ctx, ws, tc.query)
			if err != nil || !strings.Contains(hover.Signature, tc.hover) {
				t.Errorf("hover: %+v %v", hover, err)
			}
		})
	}
}

func TestServersThatRunRepoCodeNeedTrust(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "rust-analyzer"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "rust-analyzer.exe"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	p := New(filepath.Join(t.TempDir(), "trees"), func(core.RepoRef) bool { return false })
	defer p.Close()
	ws := codeintel.Workspace{SHA: "s", Source: folder{}, Focus: []string{"src/main.rs"}}
	p.Prepare(ws)
	if st := p.Status(ws); len(st) != 1 || st[0].State != "untrusted" {
		t.Errorf("status: %+v", st)
	}
}

func TestCommittedNodeModulesKeepServersOff(t *testing.T) {
	if err := checkout(codeintel.Workspace{Source: folder{"node_modules/typescript/lib/tsserver.js": ""}}, t.TempDir()); err == nil {
		t.Error("expected an error")
	}
}

func TestHoverShapes(t *testing.T) {
	for raw, want := range map[string]core.Hover{
		`"plain"`: {Signature: "plain"},
		`{"kind":"markdown","value":"` + "```go\\nfunc A()\\n```\\n\\nDocs here" + `"}`: {Signature: "func A()", Docs: "Docs here"},
		`[{"language":"ts","value":"let a: b"},"more"]`:                                 {Signature: "let a: b", Docs: "more"},
	} {
		if got := splitHover(hoverText(json.RawMessage(raw))); got != want {
			t.Errorf("%s: got %+v", raw, got)
		}
	}
}
