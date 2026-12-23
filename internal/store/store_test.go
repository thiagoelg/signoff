package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

func TestTakeOver(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	if err := TakeOver(from, to); err != nil {
		t.Fatalf("without an earlier folder: %v", err)
	}
	old, err := Open(from, filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	settings := core.DefaultSettings()
	settings.FontSize = 17
	if err := old.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := TakeOver(from, to); err != nil {
		t.Fatal(err)
	}
	moved, err := Open(to, filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if got := moved.Settings().FontSize; got != 17 {
		t.Errorf("font size after the move: %d", got)
	}
	if err := os.Mkdir(from, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := TakeOver(from, to); err != nil {
		t.Fatal(err)
	}
	if got := moved.Settings().FontSize; got != 17 {
		t.Errorf("a second move replaced the settings: %d", got)
	}
}
