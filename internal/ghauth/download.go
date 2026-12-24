package ghauth

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Releases is where the GitHub CLI is published.
const Releases = "https://github.com/cli/cli/releases"

const (
	maxArchive = 200 << 20
	maxProgram = 500 << 20
)

var versionPattern = regexp.MustCompile(`/tag/v(\d+\.\d+\.\d+)$`)

// CanDownload tells whether the GitHub CLI is published for this computer.
func CanDownload() bool { return archiveName("0") != "" }

func archiveName(version string) string {
	arch := map[string]string{"amd64": "amd64", "arm64": "arm64", "386": "386"}[runtime.GOARCH]
	system := map[string]string{"linux": "linux_%s.tar.gz", "darwin": "macOS_%s.zip", "windows": "windows_%s.zip"}[runtime.GOOS]
	if arch == "" || system == "" || runtime.GOOS == "darwin" && arch == "386" {
		return ""
	}
	return "gh_" + version + "_" + fmt.Sprintf(system, arch)
}

func programName() string {
	if runtime.GOOS == "windows" {
		return "gh.exe"
	}
	return "gh"
}

// Download puts the latest GitHub CLI from releases into dir.
func Download(ctx context.Context, releases, dir string, progress func(done, total int64)) error {
	version, err := latestVersion(ctx, releases)
	if err != nil {
		return err
	}
	name := archiveName(version)
	if name == "" {
		return errors.New("the GitHub CLI is not published for this computer")
	}
	folder := releases + "/download/v" + version + "/"
	sums, err := fetch(ctx, folder+"gh_"+version+"_checksums.txt", func(int64, int64) {})
	if err != nil {
		return err
	}
	archive, err := fetch(ctx, folder+name, progress)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if !strings.Contains(string(sums), hex.EncodeToString(sum[:])+"  "+name+"\n") {
		return fmt.Errorf("%s does not match its checksum", name)
	}
	program, err := unpack(name, archive)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = program.Close() }()
	return save(program, dir)
}

// latestVersion reads the version from the page that the latest release redirects to,
// because the API allows only a few requests without a login.
func latestVersion(ctx context.Context, releases string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, releases+"/latest", nil)
	if err != nil {
		return "", err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	_ = res.Body.Close()
	found := versionPattern.FindStringSubmatch(res.Header.Get("Location"))
	if found == nil {
		return "", fmt.Errorf("%s does not name the latest version (%s)", releases, res.Status)
	}
	return found[1], nil
}

func fetch(ctx context.Context, address string, progress func(done, total int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", address, res.Status)
	}
	var data bytes.Buffer
	counted := io.TeeReader(io.LimitReader(res.Body, maxArchive), counter(func(done int64) { progress(done, res.ContentLength) }))
	if _, err := io.Copy(&data, counted); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

// counter returns a writer that reports how much it has seen.
func counter(report func(done int64)) io.Writer {
	done := int64(0)
	return writerFunc(func(p []byte) (int, error) {
		done += int64(len(p))
		report(done)
		return len(p), nil
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// unpack finds the program in the archive, which also holds manual pages.
func unpack(name string, archive []byte) (io.ReadCloser, error) {
	missing := errors.New("the program is missing in the archive")
	isProgram := func(file string) bool {
		return path.Base(file) == programName() && path.Base(path.Dir(file)) == "bin"
	}
	if strings.HasSuffix(name, ".zip") {
		files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range files.File {
			if isProgram(f.Name) {
				return f.Open()
			}
		}
		return nil, missing
	}
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	for files := tar.NewReader(unzipped); ; {
		f, err := files.Next()
		if errors.Is(err, io.EOF) {
			return nil, missing
		}
		if err != nil {
			return nil, err
		}
		if f.Typeflag == tar.TypeReg && isProgram(f.Name) {
			return io.NopCloser(files), nil
		}
	}
}

func save(program io.Reader, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	part, err := os.CreateTemp(dir, "download-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(part.Name()) }()
	_, err = io.Copy(part, io.LimitReader(program, maxProgram))
	if err := errors.Join(err, part.Close()); err != nil {
		return err
	}
	if err := os.Chmod(part.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(part.Name(), filepath.Join(dir, programName()))
}
