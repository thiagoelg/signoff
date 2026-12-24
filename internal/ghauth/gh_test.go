package ghauth

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakeGH(t *testing.T, script string) (dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake gh is a shell script")
	}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\ncd "+dir+"\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestTokenSurvivesCancelledRequest(t *testing.T) {
	dir := fakeGH(t, "echo run >> runs\nwhile [ ! -e go ]; do sleep 0.02; done\necho secret\n")
	h := NewHost("github.com", "mona")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := h.Token(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a cancelled request: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if token, err := h.Token(t.Context()); token != "secret" || err != nil {
		t.Errorf("token %q, %v", token, err)
	}
	if runs, _ := os.ReadFile(filepath.Join(dir, "runs")); string(runs) != "run\n" {
		t.Errorf("gh ran more than once: %q", runs)
	}
}

func TestLoginFails(t *testing.T) {
	fakeGH(t, "echo; echo 'error connecting to x.example' >&2; exit 1\n")
	err := Login(t.Context(), "x.example", func(string, string) { t.Error("there is no code") })
	if err == nil || err.Error() != "error connecting to x.example" {
		t.Errorf("got %v", err)
	}
}

func archiveOf(t *testing.T, name, program string) []byte {
	t.Helper()
	files := []struct{ name, text string }{{"x/share/gh", "no"}, {"x/bin/" + programName(), program}}
	var out bytes.Buffer
	if strings.HasSuffix(name, ".zip") {
		archive := zip.NewWriter(&out)
		for _, f := range files {
			w, _ := archive.Create(f.name)
			_, _ = io.WriteString(w, f.text)
		}
		_ = archive.Close()
		return out.Bytes()
	}
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for _, f := range files {
		_ = archive.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(f.text))})
		_, _ = io.WriteString(archive, f.text)
	}
	_ = archive.Close()
	_ = zipped.Close()
	return out.Bytes()
}

func TestDownload(t *testing.T) {
	name := archiveName("1.2.3")
	if name == "" {
		t.Skip("the GitHub CLI is not published for this computer")
	}
	archive := archiveOf(t, name, "program")
	sums := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), name)
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/tag/v1.2.3", http.StatusFound)
		case "/download/v1.2.3/gh_1.2.3_checksums.txt":
			_, _ = io.WriteString(w, sums)
		case "/download/v1.2.3/" + name:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer releases.Close()
	dir := filepath.Join(t.TempDir(), "tools")
	last := int64(0)
	if err := Download(t.Context(), releases.URL, dir, func(done, _ int64) { last = done }); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, programName())); string(got) != "program" || last != int64(len(archive)) {
		t.Errorf("got %q after %d bytes", got, last)
	}

	sums = strings.Repeat("0", 64) + "  " + name + "\n"
	dir = filepath.Join(t.TempDir(), "tools")
	if err := Download(t.Context(), releases.URL, dir, func(int64, int64) {}); err == nil {
		t.Error("a wrong checksum is accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, programName())); err == nil {
		t.Error("a program with a wrong checksum is on the disk")
	}
}
