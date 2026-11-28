// Command stream-trades subscribes to the public funding "trades" channel and
// prints raw WebSocket frames until it has seen -count messages or Ctrl+C.
//
//	go run ./examples/stream-trades -symbol fUSD -count 10
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	bitfinex "github.com/greypan0815/bitfinex-funding-go"
)

func main() {
	symbol := flag.String("symbol", "fUSD", "funding symbol")
	count := flag.Int("count", 10, "stop after this many frames")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client := bitfinex.NewClient("https://api-pub.bitfinex.com/v2", "wss://api-pub.bitfinex.com/ws/2")
	if err := client.ConnectWebSocket(ctx); err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	if err := client.SubscribeToTrades(*symbol); err != nil {
		log.Fatal(err)
	}

	messages := make(chan []byte, 256)
	readErr := make(chan error, 1)
	go func() { readErr <- client.ReadMessages(ctx, messages) }()

	for seen := 0; seen < *count; {
		select {
		case <-ctx.Done():
			return
		case err := <-readErr:
			log.Fatal(err)
		case msg := <-messages:
			// Frames are the documented Bitfinex v2 format: an event object,
			// a snapshot array, "hb" heartbeats, or "fte"/"ftu" trade updates.
			fmt.Println(string(msg))
			seen++
		}
	}
}
