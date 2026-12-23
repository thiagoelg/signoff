package diff

import (
	"reflect"
	"strings"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

func TestParsePatch(t *testing.T) {
	hunks := ParsePatch("@@ -1,3 +1,4 @@ func main() {\n a\n-b\n+B\n+c\n d\n\\ No newline at end of file\n@@ -10 +11 @@\n---x\n+++y")
	if len(hunks) != 2 {
		t.Fatalf("got %d hunks", len(hunks))
	}
	if hunks[0].Section != "func main() {" || !reflect.DeepEqual(hunks[0].Lines, []string{" a", "-b", "+B", "+c", " d"}) {
		t.Errorf("first hunk: %+v", hunks[0])
	}
	if hunks[1].OldLines != 1 || !reflect.DeepEqual(hunks[1].Lines, []string{"---x", "+++y"}) {
		t.Errorf("second hunk: %+v", hunks[1])
	}
}

func TestParseGit(t *testing.T) {
	files := ParseGit(strings.Join([]string{
		"diff --git a/old name.go b/new name.go",
		"similarity index 90%",
		"rename from old name.go",
		"rename to new name.go",
		"index 1111111111111111111111111111111111111111..2222222222222222222222222222222222222222 100644",
		"--- a/old name.go\t",
		"+++ b/new name.go\t",
		"@@ -1 +1 @@",
		"-a",
		"+b",
		"diff --git a/logo.png b/logo.png",
		"new file mode 100644",
		"index 0000000000000000000000000000000000000000..3333333333333333333333333333333333333333",
		"Binary files /dev/null and b/logo.png differ",
		`diff --git "a/caf\303\251.txt" "b/caf\303\251.txt"`,
		"deleted file mode 100644",
		"index 4444444444444444444444444444444444444444..0000000000000000000000000000000000000000",
		`--- "a/caf\303\251.txt"`,
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-diff --git a/x b/x",
		"",
	}, "\n"))
	if len(files) != 3 {
		t.Fatalf("got %d files: %+v", len(files), files)
	}
	if f := files[0]; f.OldPath != "old name.go" || f.Path != "new name.go" || f.Status != core.FileStatusRenamed || f.Additions != 1 || f.SHA[0] != '2' {
		t.Errorf("rename: %+v", f)
	}
	if f := files[1]; f.Path != "logo.png" || !f.Binary || f.Status != core.FileStatusAdded {
		t.Errorf("binary: %+v", f)
	}
	if f := files[2]; f.Path != "café.txt" || f.Status != core.FileStatusRemoved || f.Deletions != 1 {
		t.Errorf("removed: %+v", f)
	}
}

func TestPairsAlignBySimilarity(t *testing.T) {
	h := ParsePatch("@@ -1,1 +1,3 @@\n-func load(path string) error {\n+// load reads the file.\n+\n+func load(ctx Context, path string) error {")[0]
	annotatePairs(&h)
	if !reflect.DeepEqual(h.Pairs, map[int]int{3: 0}) {
		t.Fatalf("pairs: %v", h.Pairs)
	}
	if got := h.Words[3]; !reflect.DeepEqual(got, []core.Range{{10, 23}}) {
		t.Errorf("added words: %v", got)
	}
	if got := h.Words[0]; got != nil {
		t.Errorf("removed words: %v", got)
	}
}

func TestWordRangesUseUTF16(t *testing.T) {
	old, new := changedWords(splitWords(`"😀" + a`), splitWords(`"😀" + b`))
	want := []core.Range{{7, 8}}
	if !reflect.DeepEqual(old, want) || !reflect.DeepEqual(new, want) {
		t.Errorf("got %v and %v", old, new)
	}
}

func TestIndentationIsMarkedOnlyWhenNothingElseChanged(t *testing.T) {
	old, new := changedWords(splitWords("  call(a)"), splitWords("    call(b)"))
	if !reflect.DeepEqual(old, []core.Range{{7, 8}}) || !reflect.DeepEqual(new, []core.Range{{9, 10}}) {
		t.Errorf("text changed: %v and %v", old, new)
	}
	old, new = changedWords(splitWords("  call(a)"), splitWords("    call(a)"))
	if !reflect.DeepEqual(old, []core.Range{{0, 2}}) || !reflect.DeepEqual(new, []core.Range{{0, 4}}) {
		t.Errorf("only the indentation changed: %v and %v", old, new)
	}
}

func TestMovedBlocks(t *testing.T) {
	block := []string{"func helper(value int) int {", "	total := value * multiplier", "	return total + offset", "}"}
	files := []core.DiffFile{
		{Path: "a.go", Hunks: ParsePatch("@@ -5,4 +5,0 @@\n-" + strings.Join(block, "\n-"))},
		{Path: "b.go", Hunks: ParsePatch("@@ -1,0 +1,5 @@\n+package b\n+" + strings.Join(block, "\n+"))},
	}
	Annotate(files)
	if got := files[0].Hunks[0].Moved[0]; got != (core.MovedTo{Path: "b.go", Line: 2, Side: core.SideRight}) {
		t.Errorf("removed side: %+v", got)
	}
	if got := files[1].Hunks[0].Moved[4]; got != (core.MovedTo{Path: "a.go", Line: 8, Side: core.SideLeft}) {
		t.Errorf("added side: %+v", got)
	}
	if _, moved := files[1].Hunks[0].Moved[0]; moved {
		t.Error("the package line did not move")
	}
}

func TestIsGenerated(t *testing.T) {
	for path, want := range map[string]bool{
		"go.sum": true, "web/pnpm-lock.yaml": true, "api/v1/x.pb.go": true,
		"README.md": false, "src/main.rs": false, "pkg/a_test.go": false, "src/distance/a.go": false,
	} {
		if got := IsGenerated(path); got != want {
			t.Errorf("%s: %t", path, got)
		}
	}
}

func BenchmarkAnnotate(b *testing.B) {
	var patch strings.Builder
	patch.WriteString("@@ -1,10000 +1,10000 @@\n")
	for i := range 2500 {
		patch.WriteString(" context line that stays\n-	oldValue := compute(first, second)\n+	newValue := compute(first, third)\n context\n")
		_ = i
	}
	for b.Loop() {
		files := []core.DiffFile{{Path: "a.go", Hunks: ParsePatch(patch.String())}}
		Annotate(files)
	}
}
