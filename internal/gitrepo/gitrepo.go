// Package gitrepo keeps small bare mirrors of remote repositories. A mirror
// starts with commits and trees only and downloads file contents on demand.
package gitrepo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/diff"
)

const fetchTimeout = 10 * time.Minute

var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

type Repo struct {
	dir     string
	url     string
	helper  string
	fetchMu sync.Mutex
	known   sync.Map
}

// Open prepares the mirror directory. credentialHelper is a git credential
// helper command, or empty when the remote needs no login.
func Open(dir, url, credentialHelper string) (*Repo, error) {
	r := &Repo{dir: dir, url: url, helper: credentialHelper}
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err == nil {
		return r, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, args := range [][]string{
		{"init", "--quiet", "--bare", "."},
		{"config", "remote.origin.url", url},
		{"config", "remote.origin.promisor", "true"},
		{"config", "remote.origin.partialclonefilter", "blob:none"},
		{"config", "gc.auto", "0"},
	} {
		if _, err := r.git(ctx, nil, args...); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Repo) command(ctx context.Context, args ...string) *exec.Cmd {
	// The empty value clears helpers from the user's own configuration.
	base := []string{"-c", "credential.helper="}
	if r.helper != "" {
		base = append(base, "-c", "credential.helper="+r.helper)
	}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C", "GIT_DIR="+r.dir)
	hideWindow(cmd)
	return cmd
}

func (r *Repo) git(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := r.command(ctx, args...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("git was not found; code navigation needs it")
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

func validSHA(shas ...string) error {
	for _, s := range shas {
		if !shaPattern.MatchString(s) {
			return fmt.Errorf("invalid commit id %q", s)
		}
	}
	return nil
}

// Ensure downloads the commits and trees that are not in the mirror yet.
func (r *Repo) Ensure(ctx context.Context, shas ...string) error {
	if err := validSHA(shas...); err != nil {
		return err
	}
	if len(r.missing(ctx, shas)) == 0 {
		return nil
	}
	r.fetchMu.Lock()
	defer r.fetchMu.Unlock()
	missing := r.missing(ctx, shas)
	if len(missing) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	args := append([]string{"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--depth=1", "--filter=blob:none", "origin"}, missing...)
	if _, err := r.git(ctx, nil, args...); err != nil {
		return err
	}
	for _, s := range missing {
		r.known.Store(s, true)
	}
	return nil
}

func (r *Repo) missing(ctx context.Context, shas []string) []string {
	var out []string
	for _, s := range shas {
		if _, ok := r.known.Load(s); ok {
			continue
		}
		cmd := r.command(ctx, "cat-file", "-e", s+"^{commit}")
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
		if cmd.Run() == nil {
			r.known.Store(s, true)
			continue
		}
		out = append(out, s)
	}
	return out
}

func (r *Repo) Diff(ctx context.Context, from, to string, ignoreWhitespace bool) ([]core.DiffFile, error) {
	if err := r.Ensure(ctx, from, to); err != nil {
		return nil, err
	}
	args := []string{"-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "-M", "--full-index", "-U3"}
	if ignoreWhitespace {
		args = append(args, "-w", "--ignore-blank-lines")
	}
	out, err := r.git(ctx, nil, append(args, from, to, "--")...)
	if err != nil {
		return nil, err
	}
	return diff.ParseGit(string(out)), nil
}

// Tree lists every file of a commit. Submodules and symlinks are left out.
func (r *Repo) Tree(ctx context.Context, sha string) ([]core.TreeEntry, error) {
	if err := r.Ensure(ctx, sha); err != nil {
		return nil, err
	}
	out, err := r.git(ctx, nil, "ls-tree", "-r", "-z", sha)
	if err != nil {
		return nil, err
	}
	entries := make([]core.TreeEntry, 0, bytes.Count(out, []byte{0}))
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok || !strings.HasPrefix(meta, "100") {
			continue
		}
		fields := strings.Fields(meta)
		entries = append(entries, core.TreeEntry{Path: path, OID: fields[2]})
	}
	return entries, nil
}

func (r *Repo) File(ctx context.Context, sha, path string) ([]byte, error) {
	if err := r.Ensure(ctx, sha); err != nil {
		return nil, err
	}
	return r.git(ctx, nil, "cat-file", "blob", sha+":"+path)
}

// FetchBlobs downloads the contents that are still missing, in one request.
func (r *Repo) FetchBlobs(ctx context.Context, sha string, wanted map[string]bool) error {
	out, err := r.git(ctx, nil, "rev-list", "--objects", "--no-walk", "--missing=print", sha)
	if err != nil {
		return err
	}
	var missing bytes.Buffer
	for line := range strings.Lines(string(out)) {
		if oid, ok := strings.CutPrefix(strings.TrimSpace(line), "?"); ok && wanted[oid] {
			missing.WriteString(oid + "\n")
		}
	}
	if missing.Len() == 0 {
		return nil
	}
	r.fetchMu.Lock()
	defer r.fetchMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	_, err = r.git(ctx, &missing, "-c", "fetch.negotiationAlgorithm=noop", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--recurse-submodules=no", "--filter=blob:none", "--stdin", "origin")
	return err
}

// ReadBlobs streams contents to fn in the order of oids. The data is only valid during the call.
func (r *Repo) ReadBlobs(ctx context.Context, oids []string, maxSize int, fn func(i int, data []byte)) error {
	if len(oids) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := r.command(ctx, "cat-file", "--batch")
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
	cmd.Stdin = strings.NewReader(strings.Join(oids, "\n") + "\n")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	in := bufio.NewReaderSize(stdout, 1<<20)
	var buf []byte
	for i := range oids {
		header, err := in.ReadString('\n')
		if err != nil {
			break
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			continue
		}
		size, _ := strconv.Atoi(fields[2])
		if size > maxSize {
			if _, err := in.Discard(size + 1); err != nil {
				break
			}
			continue
		}
		if cap(buf) < size+1 {
			buf = make([]byte, size+1)
		}
		buf = buf[:size+1]
		if _, err := io.ReadFull(in, buf); err != nil {
			break
		}
		fn(i, buf[:size])
	}
	return cmd.Wait()
}

// Checkout writes the files of a commit to target, for tools that need a real folder.
func (r *Repo) Checkout(ctx context.Context, sha, target string) error {
	if err := r.Ensure(ctx, sha); err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return err
	}
	cmd := r.command(ctx, "-c", "core.hooksPath=/dev/null", "-c", "core.symlinks=false", "--work-tree="+target, "read-tree", "--reset", "-u", sha)
	cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+target+".index", "GIT_LFS_SKIP_SMUDGE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
