package bitfinex

import (
	"fmt"
	"strings"
	"time"
)

// RateLimitError indicates Bitfinex rejected a request due to rate limiting.
type RateLimitError struct {
	StatusCode int
	// RetryAfter is this client's own cool-down (60 seconds by default, the
	// block length Bitfinex documents). It is not read from a server header.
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

// isRateLimitResponse decides whether a failed response is a rate-limit reply.
//
// Bitfinex documents the error string ERR_RATE_LIMIT
// (https://docs.bitfinex.com/docs/requirements-and-limitations). The HTTP 429
// status, the "ratelimit" text and the numeric code 11010 are not in the
// documentation: they are what we have observed on public endpoints, so
// treat them as observed behaviour that may change.
func isRateLimitResponse(statusCode int, body string) bool {
	if statusCode != 429 {
		return false
	}
	lower := strings.ToLower(body)
	return strings.Contains(lower, "ratelimit") ||
		strings.Contains(lower, "err_rate_limit") ||
		strings.Contains(lower, "11010")
}
