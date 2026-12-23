package demo

import (
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed all:testdata
var fixtures embed.FS

type commit struct {
	sha, parent, message, author, date string
}

type gitDir string

func (d gitDir) run(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = string(d)
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0"), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], out)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (d gitDir) init() error {
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "uploadpack.allowFilter", "true"},
		{"config", "uploadpack.allowAnySHA1InWant", "true"},
		{"config", "core.autocrlf", "false"},
	} {
		if _, err := d.run(nil, args...); err != nil {
			return err
		}
	}
	return nil
}

// overlay copies a fixture folder over the work tree.
func (d gitDir) overlay(name string) error {
	root := "testdata/" + name
	return fs.WalkDir(fixtures, root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := fixtures.ReadFile(p)
		if err != nil {
			return err
		}
		// A real go.mod would turn the fixtures into a module that go:embed skips.
		return d.write(strings.TrimSuffix(strings.TrimPrefix(p, root+"/"), ".txt"), data)
	})
}

func (d gitDir) write(name string, data []byte) error {
	target := filepath.Join(string(d), filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o600)
}

func (d gitDir) commit(author, date, message string) (commit, error) {
	c := commit{message: message, author: author, date: date}
	env := []string{
		"GIT_AUTHOR_NAME=" + author, "GIT_AUTHOR_EMAIL=" + author + "@example.com", "GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=" + author, "GIT_COMMITTER_EMAIL=" + author + "@example.com", "GIT_COMMITTER_DATE=" + date,
	}
	if _, err := d.run(nil, "add", "-A"); err != nil {
		return c, err
	}
	if _, err := d.run(env, "commit", "-q", "-m", message); err != nil {
		return c, err
	}
	out, err := d.run(nil, "log", "-1", "--format=%H %P")
	c.sha, c.parent, _ = strings.Cut(out, " ")
	return c, err
}

const onePixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func (d gitDir) build(now time.Time) (base commit, retry, large, docs []commit, err error) {
	fail := func(e error) (commit, []commit, []commit, []commit, error) {
		return commit{}, nil, nil, nil, e
	}
	ago := func(t time.Duration) string { return now.Add(-t).Format(time.RFC3339) }
	if err := d.init(); err != nil {
		return fail(err)
	}
	if err := d.overlay("kite/base"); err != nil {
		return fail(err)
	}
	for i := range largeFiles {
		if err := d.write(largeName(i), []byte(largeText(i, false))); err != nil {
			return fail(err)
		}
	}
	if base, err = d.commit("mona", ago(30*day), "Start the project"); err != nil {
		return fail(err)
	}
	if _, err := d.run(nil, "checkout", "-q", "-b", "retry"); err != nil {
		return fail(err)
	}
	steps := []struct {
		folder  string
		ago     time.Duration
		message string
	}{
		{"01-retry", 3 * day, "Retry requests when the service is overloaded\n\nThe service answers 503 for a few seconds after every deploy."},
		{"02-split-backoff", 26 * time.Hour, "Move the backoff helpers to their own file"},
		{"03-ui", 40 * time.Minute, "Show Beaufort and warn about dangerous gusts"},
	}
	for _, s := range steps {
		if err := d.overlay("kite/" + s.folder); err != nil {
			return fail(err)
		}
		if s.folder == "03-ui" {
			png, err := base64.StdEncoding.DecodeString(onePixel)
			if err != nil {
				return fail(err)
			}
			if err := d.write("web/public/warning.png", png); err != nil {
				return fail(err)
			}
			if err := os.Remove(filepath.Join(string(d), "web", "src", "StationCard.tsx")); err != nil {
				return fail(err)
			}
		}
		c, err := d.commit("hubot", ago(s.ago), s.message)
		if err != nil {
			return fail(err)
		}
		retry = append(retry, c)
	}
	if _, err := d.run(nil, "checkout", "-q", "-b", "large", "main"); err != nil {
		return fail(err)
	}
	for i := range largeFiles {
		if err := d.write(largeName(i), []byte(largeText(i, true))); err != nil {
			return fail(err)
		}
	}
	c, err := d.commit("mona", ago(26*time.Hour), "Rename the handlers everywhere")
	if err != nil {
		return fail(err)
	}
	large = append(large, c)
	if _, err := d.run(nil, "checkout", "-q", "-b", "docs", "main"); err != nil {
		return fail(err)
	}
	if err := d.write("docs/install.md", []byte("# Install\n\nDownload the binary and put it on your `PATH`.\n")); err != nil {
		return fail(err)
	}
	if c, err = d.commit(Viewer, ago(3*day), "Explain how to install Kite"); err != nil {
		return fail(err)
	}
	return base, retry, large, append(docs, c), nil
}

const (
	largeFiles    = 300
	largeHandlers = 40
)

func largeName(i int) string { return fmt.Sprintf("handlers/group%02d/handler_%03d.go", i/20, i) }

func largeText(i int, changed bool) string {
	verb, check := "Handle", "input == nil"
	if changed {
		verb, check = "Serve", "input == nil || input.Empty()"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "package group%02d\n\nimport \"errors\"\n", i/20)
	for h := range largeHandlers {
		fmt.Fprintf(&b, "\n// %s%dx%d processes one request.\nfunc %s%dx%d(input *Request) (*Response, error) {\n\tif %s {\n\t\treturn nil, errors.New(\"no input for handler %d\")\n\t}\n\ttotal := 0\n\tfor _, item := range input.Items {\n\t\ttotal += item.Count * %d\n\t}\n\treturn &Response{Total: total, Name: \"handler %d\"}, nil\n}\n", verb, i, h, verb, i, h, check, h, h+1, h)
	}
	return b.String()
}
