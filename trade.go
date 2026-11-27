package bitfinex

// FundingTrade is one public funding trade from /v2/trades/f<CCY>/hist or the
// "trades" WebSocket channel. Bitfinex sends [ID, MTS, AMOUNT, RATE, PERIOD];
// a negative AMOUNT is the borrower (bid) side. RATE is a daily rate as a plain
// decimal fraction, not an annual percentage.
type FundingTrade struct {
	ID     int64   `json:"id" db:"trade_id"`
	Symbol string  `json:"symbol" db:"symbol"`
	MTS    int64   `json:"mts" db:"mts"`
	Rate   float64 `json:"rate" db:"rate"`
	Period int     `json:"period" db:"period"`
	Amount float64 `json:"amount" db:"amount"`
	IsBid  bool    `json:"is_bid" db:"is_bid"`
}
