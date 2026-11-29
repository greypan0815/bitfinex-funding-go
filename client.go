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

// Client is a client for the public Bitfinex REST and WebSocket APIs.
type Client struct {
	restHost   string
	wssHost    string
	httpClient *http.Client
	wsConn     *websocket.Conn
	mu         sync.RWMutex
	logger     *logrus.Logger

	// REST request throttling. Bitfinex documents per-endpoint limits and a
	// 60-second IP block when they are exceeded; see
	// https://docs.bitfinex.com/docs/requirements-and-limitations
	rateLimitMu       sync.Mutex
	rateLimitedUntil  time.Time
	lastRESTRequest   time.Time
	minRESTInterval   time.Duration
	rateLimitCooldown time.Duration
}

// NewClient creates a Bitfinex client with a 3-second minimum spacing between
// REST requests. It logs nothing unless you call SetLogger.
func NewClient(restHost, wssHost string) *Client {
	return NewClientWithRESTInterval(restHost, wssHost, 3*time.Second)
}

// NewClientWithRESTInterval creates a client with a custom minimum spacing
// between REST requests. Values <= 0 fall back to 3 seconds.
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
		logger:            newSilentLogger(),
		minRESTInterval:   minRESTInterval,
		rateLimitCooldown: 60 * time.Second,
	}
}

// newSilentLogger returns a logger that discards everything.
func newSilentLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

// SetLogger replaces the client's logger. The default logger discards all
// output. Passing nil restores the silent default. Call it before using the
// client from multiple goroutines.
func (c *Client) SetLogger(l *logrus.Logger) {
	if l == nil {
		l = newSilentLogger()
	}
	c.logger = l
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

// FetchFundingTrades fetches public funding trades for symbol (for example
// "fUSD") from /trades/{symbol}/hist.
// sort: -1 returns newest first, 1 returns oldest first.
//
// Rates and amounts are parsed as float64. A row whose numbers cannot be
// parsed makes the call return an error instead of being turned into zeros.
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

	c.logger.Debugf("Bitfinex API request: %s", req.URL.String())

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

	c.logger.Debugf("Bitfinex API response: %d raw rows", len(rawTrades))

	trades := make([]FundingTrade, 0, len(rawTrades))
	for _, raw := range rawTrades {
		if len(raw) < 5 {
			c.logger.Warnf("skipping malformed row: %v", raw)
			continue
		}

		// Row layout: [ID, MTS, AMOUNT, RATE, PERIOD]
		// https://docs.bitfinex.com/reference/rest-public-trades
		id, err := strconv.ParseInt(fmt.Sprintf("%.0f", raw[0]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid trade ID %v: %w", raw[0], err)
		}
		mts, err := strconv.ParseInt(fmt.Sprintf("%.0f", raw[1]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid MTS %v in trade %d: %w", raw[1], id, err)
		}
		amount, err := strconv.ParseFloat(fmt.Sprintf("%v", raw[2]), 64)
		if err != nil {
			return nil, fmt.Errorf("invalid AMOUNT %v in trade %d: %w", raw[2], id, err)
		}
		rate, err := strconv.ParseFloat(fmt.Sprintf("%v", raw[3]), 64)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE %v in trade %d: %w", raw[3], id, err)
		}
		period, err := strconv.Atoi(fmt.Sprintf("%.0f", raw[4]))
		if err != nil {
			return nil, fmt.Errorf("invalid PERIOD %v in trade %d: %w", raw[4], id, err)
		}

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

	c.logger.Debugf("Bitfinex API: converted %d rows for %s", len(trades), symbol)
	return trades, nil
}

// ConnectWebSocket opens the WebSocket connection, closing any previous one.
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

// SubscribeToTrades subscribes to the "trades" channel for symbol.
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

	c.logger.Debugf("sending subscribe message: %+v", subscribeMsg)
	return c.wsConn.WriteJSON(subscribeMsg)
}

// UnsubscribeByChanID unsubscribes from a channel by its channel ID.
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
	c.logger.Debugf("sending unsubscribe message: %+v", msg)
	return c.wsConn.WriteJSON(msg)
}

// SubscribeToBook subscribes to the raw "book" channel for symbol.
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

// ReadMessages reads raw WebSocket frames into msgChan until ctx is cancelled
// or the connection fails. It also sends keep-alive pings every 30 seconds.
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

	// Keep-alive ping goroutine.
	pingCtx, pingCancel := context.WithCancel(ctx)
	defer pingCancel()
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
			select {
			case msgChan <- message:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// Close closes the WebSocket connection, if any.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.wsConn != nil {
		return c.wsConn.Close()
	}
	return nil
}

// IsConnected reports whether a WebSocket connection has been opened.
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.wsConn != nil
}

// RetryWithBackoff retries operation with exponential backoff and jitter.
func (c *Client) RetryWithBackoff(ctx context.Context, operation func() error, maxRetries int) error {
	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if err := operation(); err == nil {
			return nil
		} else {
			lastErr = err
		}

		if attempt < maxRetries-1 {
			// Exponential backoff: 0.5s, 1s, 2s, 4s...
			backoff := time.Duration(1<<attempt) * 500 * time.Millisecond
			// Add random jitter.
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
