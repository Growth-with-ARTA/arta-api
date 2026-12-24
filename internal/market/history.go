package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/httpx"
)

// Price history comes from the chart data of Yahoo Finance: the only free
// source with both hours and five years of all three. It is not an official
// API, so it can stop at any time. Only the server asks, and it sends nothing
// about users.
const chartAddress = "https://query1.finance.yahoo.com/v8/finance/chart/"

// The dollar is the price of everything else, so gold and bitcoin need it too.
var symbols = map[string]string{"usd": "IDR=X", "gold": "GC=F", "btc": "BTC-USD"}

// window says what to ask for, and how much of it to keep.
type window struct {
	rang, interval string // of the asset
	// The dollar rate is asked over a longer time, so that there is one at or
	// before the first price of the asset.
	fxRange, fxInterval string
	keep                time.Duration // back from the newest price; 0 keeps all
	fresh               time.Duration // how long an answer stays good
}

const day = 24 * time.Hour

// How long one price of an interval stands for.
var barLengths = map[string]time.Duration{"15m": 15 * time.Minute, "60m": time.Hour, "1d": day, "1wk": 7 * day}

var windows = map[string]window{
	"1d": {"5d", "15m", "1mo", "60m", day, 5 * time.Minute},
	"1w": {"1mo", "60m", "3mo", "60m", 7 * day, 15 * time.Minute},
	"1m": {"3mo", "1d", "6mo", "1d", 31 * day, time.Hour},
	"1y": {"1y", "1d", "2y", "1d", 0, 6 * time.Hour},
	"5y": {"5y", "1wk", "10y", "1wk", 0, 12 * time.Hour},
}

// Point is what one unit cost at a moment, in whole rupiah.
type Point struct {
	At    time.Time `json:"at"`
	Price int64     `json:"price"`
}

// History is how a price moved. Change and ChangePercent are of the newest
// price against the oldest.
type History struct {
	Asset         string  `json:"asset"`
	Range         string  `json:"range"`
	Points        []Point `json:"points"`
	Change        int64   `json:"change"`
	ChangePercent float64 `json:"change_percent"`
	Low           int64   `json:"low"`
	High          int64   `json:"high"`
}

// cached is the last answer for one asset and window. Its lock also keeps two
// requests from fetching the same thing.
type cached struct {
	mu    sync.Mutex
	value *History
	until time.Time // ask again after this
}

var errNoHistory = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "market_unavailable",
	Message: "Grafik harga belum bisa diambil. Coba lagi sebentar lagi."}

// retryAfter keeps a source that fails from being asked on every request.
const retryAfter = time.Minute

func (s *Source) entry(asset, rang string) *cached {
	v, _ := s.histories.LoadOrStore(asset+" "+rang, &cached{})
	return v.(*cached)
}

// History returns the prices of asset over rang. When the source fails, an older
// answer is better than none.
func (s *Source) History(ctx context.Context, asset, rang string) (*History, error) {
	symbol, known := symbols[asset]
	w, ok := windows[rang]
	if !known || !ok {
		fields := map[string]string{}
		if !known {
			fields["asset"] = "Pilih usd, gold, atau btc."
		}
		if !ok {
			fields["range"] = "Pilih 1d, 1w, 1m, 1y, atau 5y."
		}
		return nil, httpx.Invalid(fields)
	}
	e := s.entry(asset, rang)
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Now().Before(e.until) {
		if e.value == nil {
			return nil, errNoHistory
		}
		return e.value, nil
	}
	// The answer is kept, so a user who leaves does not cancel it.
	fetched, err := s.history(context.WithoutCancel(ctx), asset, symbol, rang, w)
	if err != nil {
		e.until = time.Now().Add(retryAfter)
		if e.value != nil {
			return e.value, nil
		}
		return nil, fmt.Errorf("%w: %w", errNoHistory, err)
	}
	e.value, e.until = fetched, time.Now().Add(w.fresh)
	return fetched, nil
}

type quote struct {
	at    int64
	value *big.Rat
}

func (s *Source) history(ctx context.Context, asset, symbol, rang string, w window) (*History, error) {
	prices, err := s.chart(ctx, symbol, w.rang, w.interval)
	if err != nil {
		return nil, err
	}
	if asset != "usd" {
		rates, err := s.chart(ctx, symbols["usd"], w.fxRange, w.fxInterval)
		if err != nil {
			return nil, err
		}
		prices = inRupiah(asset, prices, rates)
	}
	if w.keep > 0 && len(prices) > 0 {
		oldest := prices[len(prices)-1].at - int64(w.keep/time.Second)
		prices = slices.DeleteFunc(prices, func(q quote) bool { return q.at < oldest })
	}
	if len(prices) < 2 {
		return nil, fmt.Errorf("too few prices of %s over %s", asset, rang)
	}
	out := &History{Asset: asset, Range: rang, Points: make([]Point, len(prices))}
	for i, q := range prices {
		p := rounded(q.value)
		out.Points[i] = Point{time.Unix(q.at, 0).UTC(), p}
		if i == 0 || p < out.Low {
			out.Low = p
		}
		out.High = max(out.High, p)
	}
	first, last := out.Points[0].Price, out.Points[len(out.Points)-1].Price
	out.Change = last - first
	if first > 0 {
		out.ChangePercent = math.Round(float64(out.Change)/float64(first)*10_000) / 100
	}
	return out, nil
}

// inRupiah turns dollar prices into rupiah, each with the last dollar rate at
// or before its moment. Gold is quoted per troy ounce and shown per gram.
func inRupiah(asset string, dollars, rates []quote) []quote {
	per := big.NewRat(1, 1)
	if asset == "gold" {
		per = big.NewRat(311_034_768, 10_000_000) // grams in a troy ounce
	}
	var out []quote
	next := 0
	for _, q := range dollars {
		for next < len(rates) && rates[next].at <= q.at {
			next++
		}
		if next == 0 {
			continue // No rate yet at this moment.
		}
		value := new(big.Rat).Mul(q.value, rates[next-1].value)
		out = append(out, quote{q.at, value.Quo(value, per)})
	}
	return out
}

// chart returns the closing prices of symbol, oldest first.
func (s *Source) chart(ctx context.Context, symbol, rang, interval string) ([]quote, error) {
	address := s.charts + url.PathEscape(symbol) + "?" + url.Values{"range": {rang}, "interval": {interval}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	// Without a browser-like name the source answers 429.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; price-history)")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s of %s answered %s", rang, symbol, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<21))
	if err != nil {
		return nil, err
	}
	return parseChart(body, barLengths[interval])
}

// parseChart reads the closing prices with exact fractions, because the results
// are money. Hours without a trade have null and are left out. The closes can
// lag behind: a running day has none yet, and the hours of gold can stop long
// before now. The latest price, which meta gives, then ends the list.
func parseChart(body []byte, bar time.Duration) ([]quote, error) {
	var file struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Price *json.Number `json:"regularMarketPrice"`
					At    int64        `json:"regularMarketTime"`
				} `json:"meta"`
				Timestamp  []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Close []*json.Number `json:"close"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, err
	}
	if len(file.Chart.Result) != 1 || len(file.Chart.Result[0].Indicators.Quote) != 1 {
		return nil, errors.New("the chart has no prices")
	}
	r := file.Chart.Result[0]
	closes := r.Indicators.Quote[0].Close
	if len(closes) != len(r.Timestamp) {
		return nil, errors.New("the chart does not add up")
	}
	var out []quote
	add := func(at int64, n *json.Number) {
		if n == nil {
			return
		}
		if value, ok := new(big.Rat).SetString(n.String()); ok && value.Sign() > 0 {
			out = append(out, quote{at, value})
		}
	}
	for i, n := range closes {
		add(r.Timestamp[i], n)
	}
	slices.SortStableFunc(out, func(a, b quote) int { return int(a.at - b.at) })
	if len(out) > 0 {
		behind := r.Meta.At - out[len(out)-1].at
		if behind > 0 && (closes[len(closes)-1] == nil || behind > int64(bar/time.Second)) {
			add(r.Meta.At, r.Meta.Price)
		}
	}
	return out, nil
}

// Register adds the history endpoint; authenticate runs before it.
func (s *Source) Register(api *gin.RouterGroup, authenticate gin.HandlerFunc, log *slog.Logger) {
	api.GET("/market/history", authenticate, func(c *gin.Context) {
		out, err := s.History(c.Request.Context(), c.Query("asset"), c.Query("range"))
		if errors.Is(err, errNoHistory) {
			log.Warn("no price history", "error", err)
		}
		httpx.Answer(c, log, http.StatusOK, out, err)
	})
}
