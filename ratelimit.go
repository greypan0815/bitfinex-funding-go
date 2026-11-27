package bitfinex

import (
	"fmt"
	"strings"
	"time"
)

// RateLimitError indicates Bitfinex rejected a request due to rate limiting.
type RateLimitError struct {
	StatusCode int
	RetryAfter time.Duration
	Body       string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("API request failed with status %d: %s (retry after %s)",
		e.StatusCode, e.Body, e.RetryAfter.Round(time.Second))
}

// IsRateLimitError reports whether err is a Bitfinex rate limit error.
func IsRateLimitError(err error) bool {
	_, ok := err.(*RateLimitError)
	return ok
}

func isRateLimitResponse(statusCode int, body string) bool {
	if statusCode != 429 {
		return false
	}
	lower := strings.ToLower(body)
	return strings.Contains(lower, "ratelimit") ||
		strings.Contains(lower, "err_rate_limit") ||
		strings.Contains(lower, "11010")
}
