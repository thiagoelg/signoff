package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func origin(t *testing.T) (url, first, second string) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	run(t, dir, "config", "uploadpack.allowFilter", "true")
	run(t, dir, "config", "uploadpack.allowAnySHA1InWant", "true")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "package a\n\nfunc A() {}\n")
	write("same.go", "package a\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "one")
	first = run(t, dir, "rev-parse", "HEAD")
	write("a.go", "package a\n\nfunc  A() {}\n\nfunc B() {}\n")
	run(t, dir, "commit", "-qam", "two")
	return "file://" + filepath.ToSlash(dir), first, run(t, dir, "rev-parse", "HEAD")
}

func TestMirror(t *testing.T) {
	ctx := context.Background()
	url, first, second := origin(t)
	repo, err := Open(filepath.Join(t.TempDir(), "mirror"), url, "")
	if err != nil {
		t.Fatal(err)
	}

	files, err := repo.Diff(ctx, first, second, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Status != core.FileStatusModified || files[0].Additions != 3 {
		t.Errorf("diff: %+v", files)
	}
	files, err = repo.Diff(ctx, first, second, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Additions != 2 {
		t.Errorf("diff without whitespace: %+v", files)
	}

	tree, err := repo.Tree(ctx, second)
	if err != nil || len(tree) != 2 {
		t.Fatalf("tree: %v %v", tree, err)
	}
	wanted, oids := map[string]bool{}, []string{}
	for _, e := range tree {
		wanted[e.OID] = true
		oids = append(oids, e.OID)
	}
	if err := repo.FetchBlobs(ctx, second, wanted); err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	if err := repo.ReadBlobs(ctx, oids, 1000, func(i int, data []byte) { got[i] = string(data) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !strings.Contains(got[0], "func B") {
		t.Errorf("blobs: %v", got)
	}

	target := filepath.Join(t.TempDir(), "tree")
	if err := repo.Checkout(ctx, first, target); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(target, "a.go")); string(data) != "package a\n\nfunc A() {}\n" {
		t.Errorf("checkout: %q", data)
	}
}

func TestRejectsOptionLikeRevisions(t *testing.T) {
	repo := &Repo{}
	if err := repo.Ensure(context.Background(), "--upload-pack=evil"); err == nil {
		t.Error("expected an error")
	}
}
