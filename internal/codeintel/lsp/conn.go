package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

var errClosed = errors.New("the language server stopped")

const maxMessage = 256 << 20

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type message struct {
	ID     *json.RawMessage `json:"id,omitempty"`
	Method string           `json:"method,omitempty"`
	Params json.RawMessage  `json:"params,omitempty"`
	Result json.RawMessage  `json:"result,omitempty"`
	Error  *rpcError        `json:"error,omitempty"`
}

// conn is a JSON-RPC connection with LSP's Content-Length framing.
type conn struct {
	w       io.Writer
	writeMu sync.Mutex
	answer  func(method string, params json.RawMessage) any

	mu      sync.Mutex
	nextID  int
	pending map[int]chan message
	closed  chan struct{}
}

// newConn starts reading. answer replies to the requests the server sends.
func newConn(r io.Reader, w io.Writer, answer func(string, json.RawMessage) any) *conn {
	c := &conn{w: w, answer: answer, pending: map[int]chan message{}, closed: make(chan struct{})}
	go c.read(bufio.NewReaderSize(r, 1<<16))
	return c
}

func (c *conn) read(r *bufio.Reader) {
	defer close(c.closed)
	for {
		size := -1
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			if name, value, _ := strings.Cut(line, ":"); strings.EqualFold(name, "Content-Length") {
				size, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		if size < 0 || size > maxMessage {
			return
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(r, body); err != nil {
			return
		}
		var m message
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		c.dispatch(m)
	}
}

func (c *conn) dispatch(m message) {
	if m.ID == nil {
		return
	}
	if m.Method != "" {
		// Replying here could deadlock when both pipes are full.
		go func() {
			_ = c.write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": c.answer(m.Method, m.Params)})
		}()
		return
	}
	id, err := strconv.Atoi(string(*m.ID))
	if err != nil {
		return
	}
	c.mu.Lock()
	ch := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if ch != nil {
		ch <- m
	}
}

func (c *conn) write(v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

func (c *conn) notify(method string, params any) error {
	return c.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (c *conn) call(ctx context.Context, method string, params, out any) error {
	ch := make(chan message, 1)
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()
	if err := c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return errors.New(m.Error.Message)
		}
		if out == nil || len(m.Result) == 0 {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	case <-ctx.Done():
		_ = c.notify("$/cancelRequest", map[string]any{"id": id})
		return ctx.Err()
	case <-c.closed:
		return errClosed
	}
}
