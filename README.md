# bitfinex-funding-go

[English](#english) · [繁體中文](#繁體中文)

## English

A small Go client for **public Bitfinex Funding data**: funding trade history over REST and the `trades` / `book` channels over WebSocket, with rate-limit handling that keeps you from getting blocked.

It was extracted from [Bit-Riches](https://www.bit-riches.com/?utm_source=github&utm_medium=referral&utm_campaign=oss&utm_content=bitfinex-funding-go), a non-custodial Bitfinex Funding automation service, where it feeds public market data.

### Why another client

Bitfinex publishes official SDKs. This one does less on purpose:

- **Funding only.** `FundingTrade` maps `[ID, MTS, AMOUNT, RATE, PERIOD]` directly. A negative amount is the borrower (bid) side, and `RATE` is a daily fraction, not an annual percentage.
- **Public endpoints only.** No API key, no signing, no order placement.
- **Rate limits handled.** REST calls are spaced by a minimum interval (3 seconds by default). A rate-limit reply (HTTP 429 carrying Bitfinex's rate-limit error) returns a `RateLimitError` with a cool-down, so callers back off instead of retrying into a 60-second block.

### Install

```sh
go get github.com/greypan0815/bitfinex-funding-go
```

Requires Go 1.21 or newer. The package name is `bitfinex`.

### Usage

```go
import bitfinex "github.com/greypan0815/bitfinex-funding-go"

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

`NewClientWithRESTInterval` sets a custom minimum spacing between REST calls. `RetryWithBackoff` wraps any operation with exponential backoff. `SubscribeToBook` subscribes to the raw funding book channel; if you need a sequence-checked book with snapshots, see [bitfinex-funding-book](https://github.com/greypan0815/bitfinex-funding-book).

### Examples

| Example | What it does |
| --- | --- |
| [`examples/funding-trades`](examples/funding-trades/main.go) | Prints the latest public funding trades for one currency. `go run ./examples/funding-trades -symbol fUSD -limit 20` |
| [`examples/stream-trades`](examples/stream-trades/main.go) | Subscribes to the funding `trades` channel and prints raw frames. `go run ./examples/stream-trades -symbol fUSD -count 10` |

### Tests

```sh
go test ./...
```

Tests run against local `httptest` servers, not the live API.

### Scope

This library reads public data only. It does not place, cancel or manage offers, and it does not handle API keys. Rates it returns are raw market data, not a forecast or a recommendation.

## 繁體中文

一個小型的 Go 套件，專門讀取 **Bitfinex Funding（放貸）公開資料**：用 REST 取得 Funding 成交歷史，用 WebSocket 訂閱 `trades` / `book` 頻道，並內建速率限制處理，避免被 Bitfinex 暫時封鎖。

這個套件取自 [Bit-Riches](https://www.bit-riches.com/?utm_source=github&utm_medium=referral&utm_campaign=oss&utm_content=bitfinex-funding-go) 的公開行情模組。Bit-Riches 是一個不託管資金的 Bitfinex Funding 自動放貸服務。

### 特色

- **只做 Funding。** `FundingTrade` 直接對應 `[ID, MTS, AMOUNT, RATE, PERIOD]`。AMOUNT 為負數代表借款方（bid），`RATE` 是日利率的小數形式，不是年化百分比。
- **只用公開端點。** 不需要 API 金鑰，不簽章，也不下單。
- **處理速率限制。** REST 請求之間預設至少間隔 3 秒；收到速率限制回應（HTTP 429 加上 Bitfinex 的 rate-limit 錯誤）時會回傳帶冷卻時間的 `RateLimitError`，呼叫端可以等待後再試，而不是一路重試到被封鎖 60 秒。

### 安裝

```sh
go get github.com/greypan0815/bitfinex-funding-go
```

需要 Go 1.21 以上，套件名稱為 `bitfinex`。

### 使用方式與範例

程式碼範例請見上方 English 的 Usage 段落。`examples/` 目錄有兩個可以直接執行的範例：

- `go run ./examples/funding-trades -symbol fUSD -limit 20`：列出最近的 Funding 成交。
- `go run ./examples/stream-trades -symbol fUSD -count 10`：訂閱 `trades` 頻道並印出原始訊息。

如果需要有序號檢查、會自動重建的 Funding Book，請參考 [bitfinex-funding-book](https://github.com/greypan0815/bitfinex-funding-book)。

### 範圍

本套件只讀取公開資料，不會建立、取消或管理 offer，也不處理 API 金鑰。回傳的利率是原始市場資料，不是預測，也不構成投資建議。

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE) © 2026 Bit-Riches and Grey Pan
