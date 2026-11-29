package bitfinex

// FundingTrade is one public funding trade from /v2/trades/f<CCY>/hist or the
// "trades" WebSocket channel. Bitfinex sends [ID, MTS, AMOUNT, RATE, PERIOD]
// (https://docs.bitfinex.com/reference/rest-public-trades). The WebSocket
// reference describes AMOUNT as the amount of funding provided (positive) or
// taken (negative), and PERIOD in days
// (https://docs.bitfinex.com/reference/ws-public-trades). IsBid is true when
// AMOUNT is negative.
//
// The trades pages state no unit for RATE. In our use the values are
// consistent with a daily rate as a plain decimal fraction (the submit-offer
// reference calls the offer rate a "Daily rate"); that is our observation, not
// documented. Rate and Amount are float64: keep the raw values or use a decimal
// library if you sum or compare them exactly.
type FundingTrade struct {
	ID     int64   `json:"id" db:"trade_id"`
	Symbol string  `json:"symbol" db:"symbol"`
	MTS    int64   `json:"mts" db:"mts"`
	Rate   float64 `json:"rate" db:"rate"`
	Period int     `json:"period" db:"period"`
	Amount float64 `json:"amount" db:"amount"`
	IsBid  bool    `json:"is_bid" db:"is_bid"`
}
