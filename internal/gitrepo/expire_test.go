package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const maxAge = 30 * 24 * time.Hour

func setUsed(t *testing.T, dir string, ago time.Duration) {
	t.Helper()
	at := time.Now().Add(-ago)
	if err := os.Chtimes(filepath.Join(dir, usedFile), at, at); err != nil {
		t.Fatal(err)
	}
}

func exists(t *testing.T, name string) bool {
	t.Helper()
	_, err := os.Stat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func TestExpire(t *testing.T) {
	ctx := context.Background()
	url, first, _ := origin(t)
	root := t.TempDir()
	open := func(key string) (*Repo, string) {
		t.Helper()
		dir := filepath.Join(root, filepath.FromSlash(key))
		repo, err := Open(dir, url, "")
		if err != nil {
			t.Fatal(err)
		}
		return repo, dir
	}
	old, oldDir := open("github.com/kite/old")
	if _, err := old.Tree(ctx, first); err != nil {
		t.Fatal(err)
	}
	setUsed(t, oldDir, maxAge+time.Hour)
	_, alone := open("example.com/ana/alone")
	setUsed(t, alone, maxAge+time.Hour)
	_, recent := open("github.com/kite/recent")
	setUsed(t, recent, maxAge-time.Hour)
	inUse, inUseDir := open("github.com/kite/in-use")
	setUsed(t, inUseDir, maxAge+time.Hour)
	if !inUse.MarkUsed() {
		t.Error("the mirror in use is gone")
	}
	_, reopened := open("github.com/kite/reopened")
	setUsed(t, reopened, maxAge+time.Hour)
	open("github.com/kite/reopened")
	// Mirrors of earlier versions do not say when they were used.
	_, unmarked := open("github.com/kite/unmarked")
	if err := os.Remove(filepath.Join(unmarked, usedFile)); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(root, expiredPrefix+"1")
	if err := os.MkdirAll(filepath.Join(leftover, "mirror", "objects"), 0o700); err != nil {
		t.Fatal(err)
	}

	Expire(ctx, root, maxAge)
	for dir, want := range map[string]bool{
		oldDir: false, alone: false, filepath.Join(root, "example.com"): false, leftover: false,
		recent: true, inUseDir: true, reopened: true, unmarked: true,
	} {
		if got := exists(t, dir); got != want {
			t.Errorf("%s exists: %t, want %t", dir, got, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(root, expiredPrefix+"*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}

	setUsed(t, unmarked, maxAge+time.Hour)
	Expire(ctx, root, maxAge)
	if exists(t, unmarked) {
		t.Error("a mirror of an earlier version never expires")
	}

	if old.MarkUsed() {
		t.Error("an expired mirror must be opened again")
	}
	if exists(t, oldDir) {
		t.Error("marking an expired mirror brought back a part of it")
	}
	old, _ = open("github.com/kite/old")
	if tree, err := old.Tree(ctx, first); err != nil || len(tree) != 2 {
		t.Errorf("after opening it again: %v %v", tree, err)
	}
}

func TestRemoveKeepsMirrorUsedJustBefore(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "github.com", "kite", "kite")
	if _, err := Open(dir, "https://example.com", ""); err != nil {
		t.Fatal(err)
	}
	remove(root, dir, maxAge)
	if !exists(t, filepath.Join(dir, "HEAD")) {
		t.Error("the mirror is gone")
	}
}
