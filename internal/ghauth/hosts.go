// Package ghauth finds the GitHub hosts the user is logged in to with the gh CLI
// and borrows their tokens, so that no personal access token has to be configured.
package ghauth

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// HostsFileEnv names a JSON file that replaces gh as the source of hosts.
const HostsFileEnv = "SIGNOFF_HOSTS"

const tokenTimeout = 10 * time.Second

type Host struct {
	Name    string `json:"name"`
	User    string `json:"user"`
	API     string `json:"api"`
	GraphQL string `json:"graphql"`
	Git     string `json:"git"`
	Static  string `json:"token,omitempty"`

	mu     sync.Mutex
	token  string
	asking *question
}

// question is one run of gh that several requests may wait for.
type question struct {
	answered chan struct{}
	token    string
	err      error
}

func NewHost(name, user string) *Host {
	h := &Host{Name: name, User: user, Git: "https://" + name}
	switch {
	case name == "github.com":
		h.API = "https://api.github.com"
		h.GraphQL = "https://api.github.com/graphql"
	case strings.HasSuffix(name, ".ghe.com"):
		h.API = "https://api." + name
		h.GraphQL = "https://api." + name + "/graphql"
	default:
		h.API = "https://" + name + "/api/v3"
		h.GraphQL = "https://" + name + "/api/graphql"
	}
	return h
}

func (h *Host) Token(ctx context.Context) (string, error) {
	if h.Static != "" {
		return h.Static, nil
	}
	h.mu.Lock()
	if h.token != "" {
		defer h.mu.Unlock()
		return h.token, nil
	}
	if h.asking == nil {
		h.asking = &question{answered: make(chan struct{})}
		go h.ask(h.asking)
	}
	q := h.asking
	h.mu.Unlock()
	select {
	case <-q.answered:
		return q.token, q.err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(tokenTimeout):
		return "", fmt.Errorf("gh has not answered with the token for %s yet; your keyring may be locked", h.Name)
	}
}

// ask runs gh to its end, also when nobody waits for it any more. It may be
// renewing the login, and the login is lost when somebody interrupts that.
func (h *Host) ask(q *question) {
	gh, err := ghPath()
	if err == nil {
		var out []byte
		if out, err = exec.Command(gh, "auth", "token", "--hostname", h.Name).Output(); err != nil {
			err = fmt.Errorf("gh has no token for %s; run: gh auth login --hostname %s", h.Name, h.Name)
		}
		q.token = strings.TrimSpace(string(out))
	}
	q.err = err
	h.mu.Lock()
	h.token, h.asking = q.token, nil
	h.mu.Unlock()
	close(q.answered)
}

// ForgetToken makes the next request ask gh again, which picks up a new login.
func (h *Host) ForgetToken() {
	h.mu.Lock()
	h.token = ""
	h.mu.Unlock()
}

func ghPath() (string, error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return "", errors.New("the GitHub CLI (gh) was not found; install it from https://cli.github.com")
	}
	return gh, nil
}

// CredentialHelper lets git ask gh for the login, so tokens never show up in
// command lines or in the configuration of a repository.
func (h *Host) CredentialHelper() string {
	gh, err := ghPath()
	if err != nil || h.Static != "" {
		return ""
	}
	return fmt.Sprintf(`!"%s" auth git-credential`, filepath.ToSlash(gh))
}

// Discover lists the logins of the user. There may be none.
func Discover() ([]*Host, error) {
	if file := os.Getenv(HostsFileEnv); file != "" {
		return fromFile(file)
	}
	f, err := os.Open(filepath.Join(configDir(), "hosts.yml"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var hosts []*Host
	if err == nil {
		defer f.Close()
		hosts = parseHosts(f)
	}
	if len(hosts) == 0 && (os.Getenv("GH_TOKEN") != "" || os.Getenv("GITHUB_TOKEN") != "") {
		return []*Host{NewHost("github.com", "")}, nil
	}
	return hosts, nil
}

func fromFile(file string) ([]*Host, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var hosts []*Host
	if err := json.Unmarshal(data, &hosts); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return hosts, nil
}

func configDir() string {
	if d := os.Getenv("GH_CONFIG_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "gh")
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("AppData"); d != "" {
			return filepath.Join(d, "GitHub CLI")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gh")
}

// parseHosts reads only the host names and active users. It avoids
// `gh auth status`, which contacts every host and hangs on unreachable ones.
func parseHosts(r io.Reader) []*Host {
	var hosts []*Host
	var current *Host
	childIndent := 0
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \r")
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(trimmed)
		key, value, _ := strings.Cut(trimmed, ":")
		key = strings.Trim(key, `"'`)
		if indent == 0 {
			current = NewHost(key, "")
			childIndent = 0
			hosts = append(hosts, current)
			continue
		}
		if childIndent == 0 {
			childIndent = indent
		}
		if current != nil && indent == childIndent && key == "user" {
			current.User = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	sort.SliceStable(hosts, func(i, j int) bool {
		return hosts[i].Name == "github.com" && hosts[j].Name != "github.com"
	})
	return hosts
}
