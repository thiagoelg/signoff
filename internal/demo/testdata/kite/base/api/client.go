// Package api talks to the Kite weather service.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// DefaultTimeout limits one request.
const DefaultTimeout = 10 * time.Second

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
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/stations/"+id, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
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
