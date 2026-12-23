// Package api talks to the Kite weather service.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"
)

const (
	// DefaultTimeout limits one attempt.
	DefaultTimeout = 5 * time.Second
	// MaxAttempts is how often a request is sent before giving up.
	MaxAttempts = 4
)

// ErrNotFound is returned when a station does not exist.
var ErrNotFound = errors.New("station not found")

// Client loads weather data. The zero value is not usable; call New.
type Client struct {
	baseURL string
	http    *http.Client
	token   string
}

// New returns a client for the service at baseURL.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: DefaultTimeout},
		token:   token,
	}
}

// Station is a place that measures the wind.
type Station struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Wind  float64 `json:"wind"`
	Gusts float64 `json:"gusts"`
}

// Station loads one station by its ID.
func (c *Client) Station(id string) (*Station, error) {
	res, err := c.get("/stations/" + id)
	if err != nil {
		return nil, fmt.Errorf("load station %s: %w", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("load station %s: unexpected status %s", id, res.Status)
	}
	var s Station
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

// get sends the request again when the service is temporarily unavailable.
func (c *Client) get(path string) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		time.Sleep(backoff(attempt))
		req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		res, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if !isTemporary(res.StatusCode) {
			return res, nil
		}
		lastErr = fmt.Errorf("unexpected status %s", res.Status)
	}
	return nil, lastErr
}

func backoff(attempt int) time.Duration {
	if attempt == 0 {
		return 0
	}
	delay := 100 * time.Millisecond << attempt
	return clampDuration(delay+rand.N(delay), 0, 5*time.Second)
}

func isTemporary(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable:
		return true
	}
	return false
}

func clampDuration(value, lower, upper time.Duration) time.Duration {
	if value < lower {
		return lower
	}
	if value > upper {
		return upper
	}
	return value
}
