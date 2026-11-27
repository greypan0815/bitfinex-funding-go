package bitfinex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsRateLimitResponse(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   bool
	}{
		{429, `["error",11010,"ratelimit: error"]`, true},
		{429, `{"error":"ERR_RATE_LIMIT"}`, true},
		{500, `["error",11010,"ratelimit: error"]`, false},
		{200, `[]`, false},
	}

	for _, tt := range tests {
		if got := isRateLimitResponse(tt.status, tt.body); got != tt.want {
			t.Fatalf("isRateLimitResponse(%d, %q) = %v, want %v", tt.status, tt.body, got, tt.want)
		}
	}
}

func TestClientRESTThrottle(t *testing.T) {
	var requestCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requestCount, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	client := NewClientWithRESTInterval(server.URL, "ws://unused", 50*time.Millisecond)
	ctx := context.Background()

	if _, err := client.FetchFundingTrades(ctx, "fUSD", nil, 10, -1); err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	if _, err := client.FetchFundingTrades(ctx, "fUSD", nil, 10, -1); err != nil {
		t.Fatalf("second request failed: %v", err)
	}

	if got := atomic.LoadInt32(&requestCount); got != 2 {
		t.Fatalf("expected 2 requests, got %d", got)
	}
}

func TestClientRateLimitCooldown(t *testing.T) {
	var requestCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requestCount, 1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`["error",11010,"ratelimit: error"]`))
	}))
	defer server.Close()

	client := NewClientWithRESTInterval(server.URL, "ws://unused", time.Millisecond)
	client.rateLimitCooldown = 100 * time.Millisecond
	ctx := context.Background()

	_, err := client.FetchFundingTrades(ctx, "fUSD", nil, 10, -1)
	if !IsRateLimitError(err) {
		t.Fatalf("expected rate limit error, got %v", err)
	}

	start := time.Now()
	_, err = client.FetchFundingTrades(ctx, "fUSD", nil, 10, -1)
	if !IsRateLimitError(err) {
		t.Fatalf("expected cooldown rate limit error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond {
		t.Fatalf("expected cooldown wait >= 90ms, got %v", elapsed)
	}

	if got := atomic.LoadInt32(&requestCount); got != 2 {
		t.Fatalf("expected 2 upstream requests after cooldown, got %d", got)
	}
}
