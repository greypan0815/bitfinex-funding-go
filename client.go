package bitfinex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

// Client Bitfinex API 客戶端
type Client struct {
	restHost   string
	wssHost    string
	httpClient *http.Client
	wsConn     *websocket.Conn
	mu         sync.RWMutex
	logger     *logrus.Logger

	// REST 請求節流（Bitfinex 公開 API 約 10–90 req/min，超限會封鎖 60s）
	rateLimitMu       sync.Mutex
	rateLimitedUntil  time.Time
	lastRESTRequest   time.Time
	minRESTInterval   time.Duration
	rateLimitCooldown time.Duration
}

// NewClient 創建新的 Bitfinex 客戶端
func NewClient(restHost, wssHost string) *Client {
	return NewClientWithRESTInterval(restHost, wssHost, 3*time.Second)
}

// NewClientWithRESTInterval 創建 Bitfinex 客戶端並設定 REST 最小請求間隔
func NewClientWithRESTInterval(restHost, wssHost string, minRESTInterval time.Duration) *Client {
	if minRESTInterval <= 0 {
		minRESTInterval = 3 * time.Second
	}
	return &Client{
		restHost: restHost,
		wssHost:  wssHost,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger:            logrus.New(),
		minRESTInterval:   minRESTInterval,
		rateLimitCooldown: 60 * time.Second,
	}
}

func (c *Client) waitForRESTSlot(ctx context.Context) error {
	for {
		c.rateLimitMu.Lock()
		now := time.Now()

		if now.Before(c.rateLimitedUntil) {
			wait := c.rateLimitedUntil.Sub(now)
			c.rateLimitMu.Unlock()
			if err := sleepWithContext(ctx, wait); err != nil {
				return err
			}
			continue
		}

		wait := time.Duration(0)
		if !c.lastRESTRequest.IsZero() {
			wait = c.minRESTInterval - now.Sub(c.lastRESTRequest)
		}
		if wait <= 0 {
			c.lastRESTRequest = now
			c.rateLimitMu.Unlock()
			return nil
		}

		c.rateLimitMu.Unlock()
		if err := sleepWithContext(ctx, wait); err != nil {
			return err
		}
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) markRateLimited() {
	c.rateLimitMu.Lock()
	defer c.rateLimitMu.Unlock()
	c.rateLimitedUntil = time.Now().Add(c.rateLimitCooldown)
}

// FetchFundingTrades 獲取資金交易數據
// sort: -1 由新到舊（首次抓最新片段），1 由舊到新（後續嚴格遞增）
func (c *Client) FetchFundingTrades(ctx context.Context, symbol string, startTS *int64, limit int, sort int) ([]FundingTrade, error) {
	url := fmt.Sprintf("%s/trades/%s/hist", c.restHost, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	q := req.URL.Query()
	if startTS != nil {
		q.Add("start", strconv.FormatInt(*startTS, 10))
	}
	q.Add("limit", strconv.Itoa(limit))
	q.Add("sort", strconv.Itoa(sort))
	req.URL.RawQuery = q.Encode()

	if err := c.waitForRESTSlot(ctx); err != nil {
		return nil, err
	}

	c.logger.Infof("Bitfinex API 請求: %s", req.URL.String())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		bodyStr := string(body)
		if isRateLimitResponse(resp.StatusCode, bodyStr) {
			c.markRateLimited()
			return nil, &RateLimitError{
				StatusCode: resp.StatusCode,
				RetryAfter: c.rateLimitCooldown,
				Body:       bodyStr,
			}
		}
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, bodyStr)
	}

	var rawTrades [][]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&rawTrades); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	c.logger.Infof("Bitfinex API 回應: 收到 %d 筆原始數據", len(rawTrades))

	trades := make([]FundingTrade, 0, len(rawTrades))
	for _, raw := range rawTrades {
		if len(raw) < 5 {
			c.logger.Warnf("跳過格式不正確的數據: %v", raw)
			continue
		}

		// Bitfinex API 返回格式: [ID, MTS, AMOUNT, RATE, PERIOD]
		id, _ := strconv.ParseInt(fmt.Sprintf("%.0f", raw[0]), 10, 64)
		mts, _ := strconv.ParseInt(fmt.Sprintf("%.0f", raw[1]), 10, 64)
		amount, _ := strconv.ParseFloat(fmt.Sprintf("%v", raw[2]), 64)
		rate, _ := strconv.ParseFloat(fmt.Sprintf("%v", raw[3]), 64)
		period, _ := strconv.Atoi(fmt.Sprintf("%.0f", raw[4]))

		trade := FundingTrade{
			ID:     id,
			Symbol: symbol,
			MTS:    mts,
			Rate:   rate,
			Period: period,
			Amount: amount,
			IsBid:  amount < 0,
		}
		trades = append(trades, trade)
	}

	c.logger.Infof("Bitfinex API 處理完成: %s 轉換為 %d 筆交易", symbol, len(trades))
	return trades, nil
}

// ConnectWebSocket 連接到 WebSocket
func (c *Client) ConnectWebSocket(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.wsConn != nil {
		c.wsConn.Close()
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}

	conn, _, err := dialer.DialContext(ctx, c.wssHost, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to WebSocket: %w", err)
	}

	c.wsConn = conn
	return nil
}

// SubscribeToTrades 訂閱交易數據
func (c *Client) SubscribeToTrades(symbol string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.wsConn == nil {
		return fmt.Errorf("WebSocket not connected")
	}

	subscribeMsg := map[string]interface{}{
		"event":   "subscribe",
		"channel": "trades",
		"symbol":  symbol,
	}

	c.logger.Infof("發送訂閱消息: %+v", subscribeMsg)
	return c.wsConn.WriteJSON(subscribeMsg)
}

// UnsubscribeByChanID 透過 channelId 退訂指定頻道
func (c *Client) UnsubscribeByChanID(chanID int) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.wsConn == nil {
		return fmt.Errorf("WebSocket not connected")
	}

	msg := map[string]interface{}{
		"event":  "unsubscribe",
		"chanId": chanID,
	}
	c.logger.Infof("發送退訂消息: %+v", msg)
	return c.wsConn.WriteJSON(msg)
}

// SubscribeToBook 訂閱訂單簿數據
func (c *Client) SubscribeToBook(symbol string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.wsConn == nil {
		return fmt.Errorf("WebSocket not connected")
	}

	subscribeMsg := map[string]interface{}{
		"event":   "subscribe",
		"channel": "book",
		"symbol":  symbol,
	}

	return c.wsConn.WriteJSON(subscribeMsg)
}

// ReadMessages 讀取 WebSocket 消息
func (c *Client) ReadMessages(ctx context.Context, msgChan chan<- []byte) error {
	c.mu.RLock()
	conn := c.wsConn
	c.mu.RUnlock()

	if conn == nil {
		return fmt.Errorf("WebSocket not connected")
	}

	conn.SetReadLimit(1 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(appData string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})

	// 啟動 ping goroutine
	pingCtx, pingCancel := context.WithCancel(ctx)
	defer pingCancel() // ← 移到這裡
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-pingCtx.Done():
				return
			case <-ticker.C:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteControl(websocket.PingMessage, []byte("keepalive"), time.Now().Add(10*time.Second)); err != nil {
					return
				}
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			_, message, err := conn.ReadMessage()
			if err != nil {
				return fmt.Errorf("failed to read message: %w", err)
			}
			msgChan <- message
		}
	}
	// 刪掉這行：defer pingCancel()
}

// Close 關閉連接
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.wsConn != nil {
		return c.wsConn.Close()
	}
	return nil
}

// IsConnected 檢查是否已連接
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.wsConn != nil
}

// RetryWithBackoff 帶指數退避的重試機制（修復版本）
func (c *Client) RetryWithBackoff(ctx context.Context, operation func() error, maxRetries int) error {
	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if err := operation(); err == nil {
			return nil
		} else {
			lastErr = err
		}

		if attempt < maxRetries-1 {
			// 指數退避：0.5s, 1s, 2s, 4s...
			backoff := time.Duration(1<<attempt) * 500 * time.Millisecond
			// 添加隨機抖動
			jitter := time.Duration(rand.Intn(100)) * time.Millisecond
			sleepTime := backoff + jitter

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleepTime):
				continue
			}
		}
	}
	return fmt.Errorf("operation failed after %d attempts: %w", maxRetries, lastErr)
}
