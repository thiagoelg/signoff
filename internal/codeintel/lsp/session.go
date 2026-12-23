package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

const startTimeout = 60 * time.Second

// session is one running language server for one checked-out revision.
type session struct {
	spec *Spec
	root string
	cmd  *exec.Cmd
	conn *conn

	mu     sync.Mutex
	opened map[string]bool
}

func startSession(ctx context.Context, spec *Spec, command []string, root string) (*session, error) {
	// Servers report resolved paths, so a symlinked root would never match them.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	s := &session{spec: spec, root: root, opened: map[string]bool{}}
	s.cmd = exec.Command(command[0], command[1:]...)
	s.cmd.Dir = root
	s.cmd.Env = append(os.Environ(), spec.Env...)
	isolate(s.cmd)
	stdin, err := s.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	s.conn = newConn(stdout, stdin, s.answer)
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	folder := map[string]any{"uri": fileURI(root), "name": filepath.Base(root)}
	err = s.conn.call(ctx, "initialize", map[string]any{
		"processId":             os.Getpid(),
		"rootUri":               fileURI(root),
		"workspaceFolders":      []any{folder},
		"initializationOptions": spec.Options,
		"capabilities": map[string]any{
			"general":   map[string]any{"positionEncodings": []string{"utf-16"}},
			"workspace": map[string]any{"configuration": true, "workspaceFolders": true},
			"textDocument": map[string]any{
				"hover":      map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"definition": map[string]any{"linkSupport": true},
			},
		},
	}, nil)
	if err == nil {
		err = s.conn.notify("initialized", map[string]any{})
	}
	if err != nil {
		s.stop()
		return nil, err
	}
	return s, nil
}

func (s *session) answer(method string, params json.RawMessage) any {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		for i, item := range p.Items {
			out[i] = s.spec.Settings[item.Section]
		}
		return out
	case "workspace/workspaceFolders":
		return []any{map[string]any{"uri": fileURI(s.root), "name": filepath.Base(s.root)}}
	}
	return nil
}

func (s *session) alive() bool {
	select {
	case <-s.conn.closed:
		return false
	default:
		return true
	}
}

func (s *session) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if s.conn.call(ctx, "shutdown", nil, nil) == nil {
		_ = s.conn.notify("exit", nil)
	}
	terminate(s.cmd)
	_ = s.cmd.Wait()
}

func (s *session) open(file string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opened[file] {
		return nil
	}
	local, err := s.local(file)
	if err != nil {
		return err
	}
	text, err := os.ReadFile(local)
	if err != nil {
		return err
	}
	s.opened[file] = true
	return s.conn.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": fileURI(local), "languageId": s.spec.Extensions[strings.ToLower(path.Ext(file))], "version": 1, "text": string(text),
	}})
}

func (s *session) local(file string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(file)) {
		return "", errors.New("the path leaves the repository")
	}
	return filepath.Join(s.root, filepath.FromSlash(file)), nil
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type textRange struct {
	Start position `json:"start"`
}

type lspLocation struct {
	URI                  string    `json:"uri"`
	Range                textRange `json:"range"`
	TargetURI            string    `json:"targetUri"`
	TargetSelectionRange textRange `json:"targetSelectionRange"`
}

func (s *session) params(q core.CodeQuery) (map[string]any, error) {
	if err := s.open(q.Path); err != nil {
		return nil, err
	}
	local, err := s.local(q.Path)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"textDocument": map[string]any{"uri": fileURI(local)},
		"position":     position{Line: q.Line - 1, Character: q.Column},
	}, nil
}

func (s *session) locate(ctx context.Context, method string, q core.CodeQuery) ([]core.Location, error) {
	params, err := s.params(q)
	if err != nil {
		return nil, err
	}
	if method == "textDocument/references" {
		params["context"] = map[string]any{"includeDeclaration": true}
	}
	var raw json.RawMessage
	if err := s.conn.call(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	return s.locations(raw)
}

// locations accepts the three shapes LSP allows: null, one location or a list.
func (s *session) locations(raw json.RawMessage) ([]core.Location, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var list []lspLocation
	if raw[0] == '{' {
		list = make([]lspLocation, 1)
		if err := json.Unmarshal(raw, &list[0]); err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	lines := map[string][]string{}
	var out []core.Location
	for _, l := range list {
		uri, at := l.URI, l.Range.Start
		if l.TargetURI != "" {
			uri, at = l.TargetURI, l.TargetSelectionRange.Start
		}
		rel, ok := s.relative(uri)
		if !ok {
			continue
		}
		if lines[rel] == nil {
			lines[rel] = readLines(filepath.Join(s.root, filepath.FromSlash(rel)))
		}
		loc := core.Location{Path: rel, Line: at.Line + 1, Column: at.Character}
		if at.Line < len(lines[rel]) {
			loc.Text = strings.TrimSpace(lines[rel][at.Line])
		}
		out = append(out, loc)
	}
	return out, nil
}

// relative rejects files outside the checkout, such as the standard library,
// because the web UI can only show files of the repository.
func (s *session) relative(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		p = strings.TrimPrefix(p, "/")
	}
	rel, err := filepath.Rel(s.root, filepath.FromSlash(p))
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (s *session) hover(ctx context.Context, q core.CodeQuery) (core.Hover, error) {
	params, err := s.params(q)
	if err != nil {
		return core.Hover{}, err
	}
	var res struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := s.conn.call(ctx, "textDocument/hover", params, &res); err != nil {
		return core.Hover{}, err
	}
	return splitHover(hoverText(res.Contents)), nil
}

func hoverText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var object struct {
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	if json.Unmarshal(raw, &object) == nil {
		if object.Language != "" {
			return "```" + object.Language + "\n" + object.Value + "\n```"
		}
		return object.Value
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return ""
	}
	parts := make([]string, len(list))
	for i, item := range list {
		parts[i] = hoverText(item)
	}
	return strings.Join(parts, "\n")
}

// splitHover separates the leading code block, which holds the signature, from the prose.
func splitHover(text string) core.Hover {
	text = strings.TrimSpace(text)
	if _, rest, ok := strings.Cut(text, "```"); ok {
		if code, docs, ok := strings.Cut(rest, "```"); ok {
			_, signature, _ := strings.Cut(code, "\n")
			return core.Hover{Signature: strings.TrimSpace(signature), Docs: strings.Trim(docs, " \n-")}
		}
	}
	signature, docs, _ := strings.Cut(text, "\n")
	return core.Hover{Signature: signature, Docs: strings.TrimSpace(docs)}
}

func readLines(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	lines := []string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines
}

func fileURI(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}
