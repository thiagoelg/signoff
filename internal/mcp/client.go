package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/launch"
)

// Connect returns the running Signoff and starts one when needed.
type Connect func(ctx context.Context) (*launch.Instance, error)

// client talks to the running Signoff in the name of an agent.
type client struct {
	connect Connect
	http    http.Client

	mu       sync.Mutex
	instance *launch.Instance
}

func (c *client) current(ctx context.Context) (*launch.Instance, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.instance == nil {
		i, err := c.connect(ctx)
		if err != nil {
			return nil, err
		}
		c.instance = i
	}
	return c.instance, nil
}

func (c *client) forget(i *launch.Instance) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.instance == i {
		c.instance = nil
	}
}

func pullPath(ref core.PRRef, rest string) string {
	return fmt.Sprintf("/api/pulls/%s/%s/%s/%d%s", url.PathEscape(ref.Host), url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), ref.Number, rest)
}

func (c *client) get(ctx context.Context, path string, query url.Values, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return c.send(ctx, "", http.MethodGet, path, nil, out)
}

// send tries again once, because Signoff exits when nobody used it for a while.
func (c *client) send(ctx context.Context, agent, method, path string, body, out any) error {
	for attempt := 0; ; attempt++ {
		i, err := c.current(ctx)
		if err != nil {
			return err
		}
		err = c.request(ctx, i, agent, method, path, body, out)
		var unreachable *url.Error
		if attempt == 0 && ctx.Err() == nil && (errors.As(err, &unreachable) || errors.Is(err, errRestarted)) {
			c.forget(i)
			continue
		}
		return err
	}
}

var errRestarted = errors.New("Signoff was restarted")

func (c *client) request(ctx context.Context, i *launch.Instance, agent, method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, i.URL+path, payload)
	if err != nil {
		return err
	}
	if agent == "" {
		agent = "an agent"
	}
	req.Header.Set("Authorization", "Bearer "+i.Token)
	req.Header.Set(core.ClientHeader, "1")
	req.Header.Set(core.AgentHeader, agent)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= http.StatusBadRequest {
		var failure struct{ Error string }
		if json.Unmarshal(data, &failure) != nil || failure.Error == "" {
			// Only the guard answers in plain text, when the token is from an earlier run.
			if res.StatusCode == http.StatusForbidden {
				return errRestarted
			}
			failure.Error = strings.TrimSpace(string(data))
		}
		return errors.New(failure.Error)
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.Unmarshal(data, out)
}

func newClient(connect Connect) *client {
	return &client{connect: connect, http: http.Client{Timeout: 2 * time.Minute}}
}
