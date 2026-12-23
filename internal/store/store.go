// Package store keeps the user's data and the caches on disk as JSON files.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

const (
	cacheMaxAge    = 30 * 24 * time.Hour
	checkoutMaxAge = 7 * 24 * time.Hour
)

type Store struct {
	data  string
	cache string
	mu    sync.Mutex
}

// Open uses data for what must survive, such as drafts, and cache for what can be rebuilt.
func Open(data, cache string) (*Store, error) {
	for _, d := range []string{data, cache} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	s := &Store{data: data, cache: cache}
	go s.prune()
	return s, nil
}

// TakeOver moves the folder of an earlier version to its new place. It does
// nothing when there is no such folder, or when the new one already exists.
func TakeOver(from, to string) error {
	if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err := os.Rename(from, to)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) prune() {
	// A server deletes its checkouts when it exits. What is left after a week belongs to one that crashed.
	checkouts, _ := os.ReadDir(filepath.Join(s.cache, "checkouts"))
	for _, e := range checkouts {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > checkoutMaxAge {
			_ = os.RemoveAll(filepath.Join(s.cache, "checkouts", e.Name()))
		}
	}
	entries, _ := os.ReadDir(filepath.Join(s.cache, "json"))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > cacheMaxAge {
			_ = os.Remove(filepath.Join(s.cache, "json", e.Name()))
		}
	}
}

// CacheDir returns a folder for caches that other packages manage.
func (s *Store) CacheDir(name string) string { return filepath.Join(s.cache, name) }

func fileName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16]) + ".json"
}

func (s *Store) CacheGet(key string, out any) bool {
	return readJSON(filepath.Join(s.cache, "json", fileName(key)), out) == nil
}

// CachePut ignores failures, because a missing cache entry only costs time.
func (s *Store) CachePut(key string, value any) {
	_ = writeJSON(filepath.Join(s.cache, "json", fileName(key)), value)
}

func (s *Store) Settings() core.Settings {
	settings := core.DefaultSettings()
	_ = readJSON(filepath.Join(s.data, "settings.json"), &settings)
	return settings
}

func (s *Store) SaveSettings(settings core.Settings) error {
	return writeJSON(filepath.Join(s.data, "settings.json"), settings)
}

func (s *Store) TrustsRepo(ref core.RepoRef) bool {
	return slices.Contains(s.Settings().TrustedRepos, ref.Key())
}

type draftFile struct {
	PR string `json:"pr"`
	core.ReviewDraft
}

func (s *Store) draftPath(ref core.PRRef) string {
	return filepath.Join(s.data, "drafts", fileName(ref.Key()))
}

func (s *Store) Drafts(ref core.PRRef) (core.ReviewDraft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readDrafts(ref)
}

func (s *Store) readDrafts(ref core.PRRef) (core.ReviewDraft, error) {
	file := draftFile{ReviewDraft: core.ReviewDraft{Drafts: []core.Draft{}}}
	err := readJSON(s.draftPath(ref), &file)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return file.ReviewDraft, err
}

// UpdateDrafts changes the drafts of one pull request atomically.
func (s *Store) UpdateDrafts(ref core.PRRef, change func(*core.ReviewDraft) error) (core.ReviewDraft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.readDrafts(ref)
	if err != nil {
		return draft, err
	}
	if err := change(&draft); err != nil {
		return draft, err
	}
	if draft.Body == "" && len(draft.Drafts) == 0 {
		err := os.Remove(s.draftPath(ref))
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return draft, err
	}
	return draft, writeJSON(s.draftPath(ref), draftFile{PR: ref.Key(), ReviewDraft: draft})
}

func (s *Store) viewedPath(ref core.PRRef) string {
	return filepath.Join(s.data, "viewed", fileName(ref.Key()))
}

// Viewed maps each viewed path to the content hash the user saw.
func (s *Store) Viewed(ref core.PRRef) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	viewed := map[string]string{}
	_ = readJSON(s.viewedPath(ref), &viewed)
	return viewed
}

func (s *Store) SetViewed(ref core.PRRef, path, sha string, viewed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := map[string]string{}
	_ = readJSON(s.viewedPath(ref), &all)
	delete(all, path)
	if viewed {
		all[path] = sha
	}
	return writeJSON(s.viewedPath(ref), all)
}

func readJSON(file string, out any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// writeJSON replaces the file in one step, so a crash cannot leave half of it.
func writeJSON(file string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
