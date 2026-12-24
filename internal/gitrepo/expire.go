package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// usedFile is in every mirror. Its modification time says when the mirror was last used.
	usedFile = "signoff-used"
	// expiredPrefix starts the names of mirrors that are being deleted.
	expiredPrefix = ".expired-"
)

// Expire deletes the mirrors at root/host/owner/repo that nobody used for maxAge.
// It ignores failures, because the next call tries again.
func Expire(ctx context.Context, root string, maxAge time.Duration) {
	// These are left when the program ended during an earlier call.
	leftovers, _ := filepath.Glob(filepath.Join(root, expiredPrefix+"*"))
	for _, dir := range leftovers {
		_ = os.RemoveAll(dir)
	}
	dirs, _ := filepath.Glob(filepath.Join(root, "*", "*", "*"))
	for _, dir := range dirs {
		if ctx.Err() != nil {
			return
		}
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() || strings.HasPrefix(dir, filepath.Join(root, expiredPrefix)) {
			continue
		}
		if unused(dir, maxAge) {
			remove(root, dir, maxAge)
		}
	}
}

func unused(dir string, maxAge time.Duration) bool {
	info, err := os.Stat(filepath.Join(dir, usedFile))
	if errors.Is(err, os.ErrNotExist) {
		// An earlier version made this mirror. Its time starts now.
		_ = markUsed(dir)
		return false
	}
	return err == nil && time.Since(info.ModTime()) > maxAge
}

// remove renames the mirror first, so that nobody finds half of one.
func remove(root, dir string, maxAge time.Duration) {
	trash, err := os.MkdirTemp(root, expiredPrefix)
	if err != nil {
		return
	}
	defer os.RemoveAll(trash)
	moved := filepath.Join(trash, "mirror")
	if os.Rename(dir, moved) != nil {
		return
	}
	// Another Signoff may have started to use it just before the move.
	if !unused(moved, maxAge) && os.Rename(moved, dir) == nil {
		return
	}
	// These fail while the folders hold other mirrors.
	owner := filepath.Dir(dir)
	_ = os.Remove(owner)
	_ = os.Remove(filepath.Dir(owner))
}

func markUsed(dir string) error {
	name := filepath.Join(dir, usedFile)
	now := time.Now()
	err := os.Chtimes(name, now, now)
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// MarkUsed keeps the mirror from expiring. It returns false when the mirror has
// already expired, and then the caller has to open it again.
func (r *Repo) MarkUsed() bool {
	return !errors.Is(markUsed(r.dir), os.ErrNotExist)
}
