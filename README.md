# bitfinex-funding-go

[English](#english) · [繁體中文](#繁體中文)

## English

A small Go client for **public Bitfinex Funding data**: funding trade history over REST and the `trades` / `book` channels over WebSocket, with a client that spaces out REST requests and backs off after a rate-limit error.

It was extracted from [Bit-Riches](https://www.bit-riches.com/?utm_source=github&utm_medium=referral&utm_campaign=oss&utm_content=bitfinex-funding-go), a non-custodial Bitfinex Funding automation service, where it feeds public market data.

### Why another client

Bitfinex's documentation lists open source libraries. This one does less on purpose:

- **Funding only.** `FundingTrade` maps the documented trade row `[ID, MTS, AMOUNT, RATE, PERIOD]` ([REST reference](https://docs.bitfinex.com/reference/rest-public-trades)). The [WebSocket reference](https://docs.bitfinex.com/reference/ws-public-trades) describes AMOUNT as funding provided (positive) or taken (negative). The trades pages give no unit for `RATE`; in our use the values are consistent with a daily rate as a plain fraction, but that is our observation, not documented.
- **Public endpoints only.** No API key, no signing, no order placement.
- **Spaced requests and back-off.** Bitfinex documents per-endpoint request limits and a 60-second block for an IP that exceeds them, with the error string `ERR_RATE_LIMIT` ([requirements and limitations](https://docs.bitfinex.com/docs/requirements-and-limitations)). This client spaces REST calls by a minimum interval (3 seconds by default). When a reply looks like a rate-limit error it returns a `RateLimitError` and refuses further REST calls for its own cool-down (`RetryAfter`, 60 seconds by default; the client's setting, not a server header), so callers can back off. This lowers the chance of being blocked; it does not guarantee it.
- **Quiet by default.** The client logs nothing unless you pass a `*logrus.Logger` to `SetLogger`.

Rates and amounts are parsed as `float64`. If you sum or compare them exactly, keep the raw strings from the API or use a decimal library. A row with a number that cannot be parsed makes `FetchFundingTrades` return an error.

### Install

```sh
go get github.com/greypan0815/bitfinex-funding-go
```

```go
import bitfinex "github.com/greypan0815/bitfinex-funding-go"
```

The import path is `github.com/greypan0815/bitfinex-funding-go`; the package name is `bitfinex`. Requires Go 1.21 or newer.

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

一個小型的 Go 套件，專門讀取 **Bitfinex Funding（放貸）公開資料**：用 REST 取得 Funding 成交歷史，用 WebSocket 訂閱 `trades` / `book` 頻道，並內建請求間隔與速率限制後的退避處理。

這個套件取自 [Bit-Riches](https://www.bit-riches.com/?utm_source=github&utm_medium=referral&utm_campaign=oss&utm_content=bitfinex-funding-go) 的公開行情模組。Bit-Riches 是一個不託管資金的 Bitfinex Funding 自動放貸服務。

### 特色

- **只做 Funding。** `FundingTrade` 直接對應官方文件的成交列 `[ID, MTS, AMOUNT, RATE, PERIOD]`（[REST 文件](https://docs.bitfinex.com/reference/rest-public-trades)）。[WebSocket 文件](https://docs.bitfinex.com/reference/ws-public-trades)把 AMOUNT 描述為提供（正數）或借入（負數）的資金量。成交頁面沒有標示 `RATE` 的單位；在我們的使用中，數值與日利率的小數形式一致，但這是我們的觀察，不是官方文件的說明。
- **只用公開端點。** 不需要 API 金鑰，不簽章，也不下單。
- **請求間隔與退避。** Bitfinex 文件載明各端點的請求頻率限制，超過的 IP 會被封鎖 60 秒，錯誤字串為 `ERR_RATE_LIMIT`（[requirements and limitations](https://docs.bitfinex.com/docs/requirements-and-limitations)）。本客戶端的 REST 請求之間預設至少間隔 3 秒；回應看起來像速率限制錯誤時，會回傳 `RateLimitError`，並在自己的冷卻時間（`RetryAfter`，預設 60 秒，是客戶端自己的設定，不是伺服器標頭）內不再送出 REST 請求，讓呼叫端可以退避。這只能降低被封鎖的機率，不保證不會被封鎖。
- **預設不輸出日誌。** 除非用 `SetLogger` 傳入 `*logrus.Logger`，否則客戶端不會記錄任何訊息。

利率與金額以 `float64` 解析。若要精確加總或比較，請保留 API 回傳的原始字串，或改用十進位函式庫。若有數字無法解析，`FetchFundingTrades` 會回傳錯誤。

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
