# Contributing

Thanks for helping. Issues and pull requests are welcome in English or Traditional Chinese.

## Before you open a pull request

1. Keep the change small and focused on one topic.
2. Run `gofmt -l .`, `go vet ./...` and `go test ./...`. All three must be clean.
3. Add or update a test when behaviour changes. Tests must not call the live Bitfinex API; use `httptest` servers.
4. If the change depends on Bitfinex API behaviour, link the [Bitfinex documentation](https://docs.bitfinex.com/) that supports it.

## Scope

This library stays focused on **public** Funding data. Pull requests that add authenticated endpoints, API key handling, order placement or trading strategies are out of scope.

Please never include API keys, account data or screenshots of account balances in issues or pull requests.

## 貢獻指南（繁中）

歡迎用中文或英文開 Issue 或 PR。送 PR 前請保持變更單一主題，並確認 `gofmt -l .`、`go vet ./...`、`go test ./...` 都通過；行為改變時請補測試，測試不可連線到真正的 Bitfinex API。本套件只處理公開的 Funding 資料，需要 API 金鑰、下單或交易策略的功能不在範圍內。請勿在 Issue 或 PR 中貼出 API 金鑰、帳戶資料或餘額截圖。
