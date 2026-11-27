# bitfinex-funding-go

A small Go client for **public Bitfinex Funding data**: funding trade history over REST and the `trades` / `book` channels over WebSocket, with rate-limit handling that keeps you from getting blocked.

Extracted from [Bit-Riches](https://www.bit-riches.com/), a non-custodial Bitfinex Funding automation service, where it feeds public market data.

## Why another client

Bitfinex publishes official SDKs. This one does less on purpose:

- **Funding only.** `FundingTrade` maps `[ID, MTS, AMOUNT, RATE, PERIOD]` directly; a negative amount is the borrower (bid) side and `RATE` is a daily fraction, not an annual percentage.
- **Public endpoints only.** No API key, no signing, no order placement.
- **Rate limits handled.** REST calls are spaced by a minimum interval (3 seconds by default), and a rate-limit reply (HTTP 429 carrying Bitfinex's rate-limit error) returns a `RateLimitError` with a cool-down, so callers back off instead of retrying into a 60-second block.

## Usage

```go
client := bitfinex.NewClient("https://api-pub.bitfinex.com/v2", "wss://api-pub.bitfinex.com/ws/2")

trades, err := client.FetchFundingTrades(ctx, "fUSD", nil, 250, -1) // newest first
if bitfinex.IsRateLimitError(err) {
    // wait err.(*bitfinex.RateLimitError).RetryAfter before the next call
}

if err := client.ConnectWebSocket(ctx); err != nil { /* handle */ }
_ = client.SubscribeToTrades("fUSD")
messages := make(chan []byte, 256)
go func() { _ = client.ReadMessages(ctx, messages) }()
```

`NewClientWithRESTInterval` sets a custom minimum spacing between REST calls. `RetryWithBackoff` wraps any operation with exponential backoff.

## Tests

```sh
go test ./...
```

Tests run against local `httptest` servers, not the live API.

## License

MIT
