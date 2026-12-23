// Package arch holds the test that enforces the module boundaries.
package arch

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/thiagoelg/signoff"

// allowed lists, for every package, which packages of this module it may import.
// Adapters know the core types and nothing about each other. Only main knows them all.
var allowed = map[string][]string{
	"internal/core":            {},
	"internal/arch":            {},
	"internal/ghauth":          {},
	"internal/launch":          {},
	"web":                      {},
	"internal/diff":            {"internal/core"},
	"internal/highlight":       {"internal/core"},
	"internal/store":           {"internal/core"},
	"internal/codeintel":       {"internal/core"},
	"internal/codeintel/index": {"internal/core", "internal/codeintel"},
	"internal/codeintel/lsp":   {"internal/core", "internal/codeintel"},
	"internal/gitrepo":         {"internal/core", "internal/diff"},
	"internal/github":          {"internal/core", "internal/diff", "internal/ghauth"},
	"internal/demo":            {"internal/core", "internal/ghauth"},
	"internal/app":             {"internal/core", "internal/diff", "internal/codeintel"},
	"internal/server":          {"internal/core", "internal/app"},
	"internal/mcp":             {"internal/core", "internal/launch"},
}

func TestBoundaries(t *testing.T) {
	out, err := exec.Command("go", "list", "-json=ImportPath,Imports", module+"/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var pkg struct {
			ImportPath string
			Imports    []string
		}
		if err := dec.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		if pkg.ImportPath == module {
			continue
		}
		name := strings.TrimPrefix(pkg.ImportPath, module+"/")
		seen[name] = true
		rules, ok := allowed[name]
		if !ok {
			t.Errorf("%s has no entry in the boundary rules", name)
			continue
		}
		for _, imp := range pkg.Imports {
			if dep, internal := strings.CutPrefix(imp, module+"/"); internal && !slices.Contains(rules, dep) {
				t.Errorf("%s must not import %s", name, dep)
			}
		}
	}
	for name := range allowed {
		if !seen[name] {
			t.Errorf("the boundary rules mention %s, which does not exist", name)
		}
	}
}
