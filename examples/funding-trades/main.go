// Command funding-trades prints the most recent public funding trades for one
// currency. It uses only public endpoints and needs no API key.
//
//	go run ./examples/funding-trades -symbol fUSD -limit 20
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	bitfinex "github.com/greypan0815/bitfinex-funding-go"
)

func main() {
	symbol := flag.String("symbol", "fUSD", "funding symbol, for example fUSD or fUST")
	limit := flag.Int("limit", 20, "number of trades to fetch")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := bitfinex.NewClient("https://api-pub.bitfinex.com/v2", "wss://api-pub.bitfinex.com/ws/2")
	trades, err := client.FetchFundingTrades(ctx, *symbol, nil, *limit, -1)
	if bitfinex.IsRateLimitError(err) {
		log.Printf("rate limited, wait %s before retrying", err.(*bitfinex.RateLimitError).RetryAfter)
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%-20s %-8s %-14s %-6s %s\n", "time (UTC)", "side", "daily rate", "days", "amount")
	for _, t := range trades {
		side := "provided" // positive AMOUNT
		if t.IsBid {
			side = "taken" // negative AMOUNT
		}
		ts := time.UnixMilli(t.MTS).UTC().Format("2006-01-02 15:04:05")
		// In our use Rate is consistent with a daily fraction (not documented
		// for this endpoint); multiply by 100 for a daily percentage.
		fmt.Printf("%-20s %-8s %-14.8f %-6d %.2f\n", ts, side, t.Rate, t.Period, t.Amount)
	}
}
