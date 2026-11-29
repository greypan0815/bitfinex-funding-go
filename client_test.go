package bitfinex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTradesServer(body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
}

func TestFetchFundingTradesParsesRow(t *testing.T) {
	server := newTradesServer(`[[42,1700000000000,-100.5,0.0002,2]]`)
	defer server.Close()

	client := NewClientWithRESTInterval(server.URL, "ws://unused", time.Millisecond)
	trades, err := client.FetchFundingTrades(context.Background(), "fUSD", nil, 10, -1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(trades))
	}
	got := trades[0]
	if got.ID != 42 || got.MTS != 1700000000000 || got.Amount != -100.5 || got.Rate != 0.0002 || got.Period != 2 || !got.IsBid {
		t.Fatalf("unexpected trade: %+v", got)
	}
}

func TestFetchFundingTradesRejectsUnparseableRow(t *testing.T) {
	server := newTradesServer(`[[42,1700000000000,"abc",0.0002,2]]`)
	defer server.Close()

	client := NewClientWithRESTInterval(server.URL, "ws://unused", time.Millisecond)
	trades, err := client.FetchFundingTrades(context.Background(), "fUSD", nil, 10, -1)
	if err == nil {
		t.Fatalf("expected an error for an unparseable AMOUNT, got trades %+v", trades)
	}
}
