package api

import (
	"math/rand/v2"
	"net/http"
	"time"
)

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
