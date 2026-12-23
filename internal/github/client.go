// Package github talks to the REST and GraphQL APIs of one GitHub host.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/thiagoelg/signoff/internal/ghauth"
)

var ErrReadOnly error = &APIError{Status: http.StatusForbidden, Message: "Signoff is running with --read-only, so nothing was sent to GitHub"}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

func (e *APIError) HTTPStatus() int { return e.Status }

type Client struct {
	Host     *ghauth.Host
	ReadOnly bool
	http     *http.Client
}

func NewClient(h *ghauth.Host, readOnly bool) *Client {
	return &Client{
		Host:     h,
		ReadOnly: readOnly,
		http: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConnsPerHost:   16,
				IdleConnTimeout:       5 * time.Minute,
				TLSHandshakeTimeout:   8 * time.Second,
				ResponseHeaderTimeout: 45 * time.Second,
			},
		},
	}
}

func (c *Client) send(ctx context.Context, method, url string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		token, err := c.Host.Token(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "signoff")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.http.Do(req)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return fmt.Errorf("%s did not answer in time; is a VPN needed?", c.Host.Name)
			}
			return fmt.Errorf("cannot reach %s: %w", c.Host.Name, err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.Host.ForgetToken()
			continue
		}
		if res.StatusCode >= 300 {
			return apiError(c.Host.Name, res.StatusCode, data)
		}
		if raw, ok := out.(*[]byte); ok {
			*raw = data
			return nil
		}
		if out == nil || len(data) == 0 {
			return nil
		}
		return json.Unmarshal(data, out)
	}
}

func apiError(host string, status int, data []byte) error {
	var e struct {
		Message string `json:"message"`
		Errors  []any  `json:"errors"`
	}
	if json.Unmarshal(data, &e) != nil || e.Message == "" {
		e.Message = http.StatusText(status)
	}
	details := make([]string, 0, len(e.Errors))
	for _, item := range e.Errors {
		switch v := item.(type) {
		case string:
			details = append(details, v)
		case map[string]any:
			if m, ok := v["message"].(string); ok {
				details = append(details, m)
			}
		}
	}
	msg := fmt.Sprintf("%s: %s", host, e.Message)
	if len(details) > 0 {
		msg += " (" + strings.Join(details, "; ") + ")"
	}
	return &APIError{Status: status, Message: msg}
}

func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.send(ctx, http.MethodGet, c.Host.API+path, nil, out)
}

// Write performs a REST call that changes something on GitHub.
func (c *Client) Write(ctx context.Context, method, path string, body, out any) error {
	if c.ReadOnly {
		return ErrReadOnly
	}
	return c.send(ctx, method, c.Host.API+path, body, out)
}

func (c *Client) RenderMarkdown(ctx context.Context, text, repo string) (string, error) {
	var html []byte
	err := c.send(ctx, http.MethodPost, c.Host.API+"/markdown", map[string]string{"text": text, "mode": "gfm", "context": repo}, &html)
	return string(html), err
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func (c *Client) graphql(ctx context.Context, query string, vars map[string]any, out any) (*gqlResponse, error) {
	var res gqlResponse
	if err := c.send(ctx, http.MethodPost, c.Host.GraphQL, map[string]any{"query": query, "variables": vars}, &res); err != nil {
		return nil, err
	}
	if len(res.Data) == 0 || string(res.Data) == "null" {
		if len(res.Errors) > 0 {
			return nil, &APIError{Status: http.StatusBadGateway, Message: c.Host.Name + ": " + res.Errors[0].Message}
		}
		return nil, &APIError{Status: http.StatusBadGateway, Message: c.Host.Name + " returned no data"}
	}
	if out != nil {
		if err := json.Unmarshal(res.Data, out); err != nil {
			return nil, err
		}
	}
	return &res, nil
}

// Query tolerates partial errors, because one repository behind SSO must not
// hide the results from all the others.
func (c *Client) Query(ctx context.Context, query string, vars map[string]any, out any) error {
	if !strings.HasPrefix(strings.TrimSpace(query), "query") {
		return errors.New("Query accepts only GraphQL queries")
	}
	_, err := c.graphql(ctx, query, vars, out)
	return err
}

func (c *Client) Mutate(ctx context.Context, query string, vars map[string]any, out any) error {
	if c.ReadOnly {
		return ErrReadOnly
	}
	res, err := c.graphql(ctx, query, vars, out)
	if err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		return &APIError{Status: http.StatusUnprocessableEntity, Message: c.Host.Name + ": " + res.Errors[0].Message}
	}
	return nil
}
