// Package market keeps public prices of a few things in rupiah: the latest ones,
// and how they moved.
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Prices are whole rupiah, as they were at the end of Date.
type Prices struct {
	Date     string `json:"date"`
	USD      int64  `json:"usd"`       // one US dollar
	GoldGram int64  `json:"gold_gram"` // one gram on the world market
	BTC      int64  `json:"btc"`       // one bitcoin
}

// addresses serve the same daily file, in the public domain (CC0):
// https://github.com/fawazahmed0/exchange-api. The second is for when the first
// does not answer. Only the server asks, so nobody there sees who uses ARTA.
var addresses = []string{
	"https://latest.currency-api.pages.dev/v1/currencies/usd.min.json",
	"https://cdn.jsdelivr.net/npm/@fawazahmed0/currency-api@latest/v1/currencies/usd.min.json",
}

// Source remembers the latest prices it got.
type Source struct {
	addresses []string
	client    http.Client
	latest    atomic.Pointer[Prices]
	charts    string   // where the history comes from, ending in a slash
	histories sync.Map // "gold 1d" to *cached
}

// NewSource has no prices until the first Refresh.
func NewSource() *Source {
	return &Source{addresses: addresses, client: http.Client{Timeout: 15 * time.Second}, charts: chartAddress}
}

// Latest is null until there are prices. It never waits.
func (s *Source) Latest() *Prices { return s.latest.Load() }

// Refresh asks for new prices. When that fails, the old ones stay.
func (s *Source) Refresh(ctx context.Context) error {
	var failed error
	for _, address := range s.addresses {
		prices, err := s.fetch(ctx, address)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		// The two do not change at the same moment.
		if old := s.Latest(); old == nil || prices.Date >= old.Date {
			s.latest.Store(prices)
		}
		return nil
	}
	return failed
}

func (s *Source) fetch(ctx context.Context, address string) (*Prices, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parse(body)
}

// parse reads how much of each one dollar buys. It works with exact fractions,
// because the results are money.
func parse(body []byte) (*Prices, error) {
	var file struct {
		Date string `json:"date"`
		USD  struct {
			IDR, BTC, XAU json.Number
		} `json:"usd"`
	}
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, err
	}
	if _, err := time.Parse(time.DateOnly, file.Date); err != nil {
		return nil, err
	}
	var rates [3]*big.Rat
	for i, n := range []json.Number{file.USD.IDR, file.USD.BTC, file.USD.XAU} {
		rate, ok := new(big.Rat).SetString(n.String())
		if !ok || rate.Sign() <= 0 {
			return nil, fmt.Errorf("prices of %s: %q is not a rate", file.Date, n)
		}
		rates[i] = rate
	}
	idr, btc, xau := rates[0], rates[1], rates[2]
	ounce := big.NewRat(311_034_768, 10_000_000) // grams in a troy ounce
	return &Prices{
		Date:     file.Date,
		USD:      rounded(idr),
		GoldGram: rounded(new(big.Rat).Quo(idr, new(big.Rat).Mul(xau, ounce))),
		BTC:      rounded(new(big.Rat).Quo(idr, btc)),
	}, nil
}

func rounded(r *big.Rat) int64 {
	r = new(big.Rat).Add(r, big.NewRat(1, 2))
	return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
}
