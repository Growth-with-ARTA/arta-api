package market

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func chartOf(points ...[2]any) string {
	var at, closes []string
	for _, p := range points {
		at, closes = append(at, fmt.Sprint(p[0])), append(closes, fmt.Sprint(p[1]))
	}
	return fmt.Sprintf(`{"chart":{"result":[{"timestamp":[%s],"indicators":{"quote":[{"close":[%s]}]}}],"error":null}}`,
		strings.Join(at, ","), strings.Join(closes, ","))
}

func fake(t *testing.T, charts map[string]string, asked *[]string) *Source {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		symbol := strings.TrimPrefix(r.URL.Path, "/")
		*asked = append(*asked, symbol+" "+r.URL.Query().Get("range")+" "+r.URL.Query().Get("interval"))
		if body, ok := charts[symbol]; ok {
			_, _ = w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	s := NewSource()
	s.charts = server.URL + "/"
	return s
}

func TestHistory(t *testing.T) {
	const hour = 3600
	var asked []string
	s := fake(t, map[string]string{
		"IDR=X": chartOf([2]any{10 * hour, 16000}, [2]any{12 * hour, "null"}, [2]any{13 * hour, 17000}),
		// The first price has no rate yet, the null no price.
		"GC=F": chartOf([2]any{9 * hour, 3000}, [2]any{11 * hour, 3110.34768}, [2]any{12 * hour, "null"},
			[2]any{14 * hour, 3110.34768}),
		"BTC-USD": chartOf([2]any{11 * hour, 50000}, [2]any{40 * hour, 40000}, [2]any{41 * hour, 50000}),
	}, &asked)
	ctx := context.Background()

	got, err := s.History(ctx, "gold", "1m")
	if err != nil {
		t.Fatal(err)
	}
	// 3110.34768 dollars an ounce is 100 dollars a gram.
	want := []Point{{got.Points[0].At, 1_600_000}, {got.Points[1].At, 1_700_000}}
	if len(got.Points) != 2 || got.Points[0] != want[0] || got.Points[1] != want[1] ||
		got.Points[0].At.Unix() != 11*hour || got.Change != 100_000 || got.ChangePercent != 6.25 ||
		got.Low != 1_600_000 || got.High != 1_700_000 {
		t.Fatalf("gold: %+v", got)
	}

	// A day keeps the last 24 hours of the newest price.
	got, err = s.History(ctx, "btc", "1d")
	if err != nil || len(got.Points) != 2 || got.Points[0].At.Unix() != 40*hour ||
		got.Points[1].Price != 850_000_000 || got.ChangePercent != 25 {
		t.Fatalf("btc: %v %+v", err, got)
	}

	// The second time nobody asks the source again.
	before := len(asked)
	if _, err := s.History(ctx, "btc", "1d"); err != nil || len(asked) != before {
		t.Fatalf("not from memory: %v %v", err, asked[before:])
	}
	if asked[0] != "GC=F 3mo 1d" || asked[1] != "IDR=X 6mo 1d" {
		t.Fatalf("asked %v", asked)
	}

	got, err = s.History(ctx, "usd", "5y")
	if err != nil || len(got.Points) != 2 || got.Points[1].Price != 17000 || math.Abs(got.ChangePercent-6.25) > 0 {
		t.Fatalf("usd: %v %+v", err, got)
	}

	for _, bad := range [][2]string{{"silver", "1d"}, {"usd", "2d"}, {"", ""}} {
		if _, err := s.History(ctx, bad[0], bad[1]); err == nil || errors.Is(err, errNoHistory) {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

// The closes can lag behind the latest price, which then ends the list.
func TestParseChartBehindTheLatestPrice(t *testing.T) {
	chart := func(last string, at int) []byte {
		return []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"regularMarketPrice":3650.5,"regularMarketTime":%d},`+
			`"timestamp":[900,1800,2700],"indicators":{"quote":[{"close":[3600,3610,%s]}]}}]}}`, at, last))
	}
	for name, c := range map[string]struct {
		body   []byte
		points int
		end    int64
	}{
		"no close for the running moment": {chart("null", 2000), 3, 2000},
		"closes that stopped long ago":    {chart("3620", 40000), 4, 40000},
		"within the running moment":       {chart("3620", 3000), 3, 2700},
		"a price that is not newer":       {chart("3620", 2000), 3, 2700},
	} {
		got, err := parseChart(c.body, 15*time.Minute)
		if err != nil || len(got) != c.points || got[len(got)-1].at != c.end {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}

// A source that fails must not lose what was already shown.
func TestHistoryWhenTheSourceFails(t *testing.T) {
	var asked []string
	charts := map[string]string{}
	s := fake(t, charts, &asked)
	ctx := context.Background()

	if _, err := s.History(ctx, "usd", "1y"); !errors.Is(err, errNoHistory) {
		t.Fatalf("out of nothing: %v", err)
	}
	before := len(asked)
	if _, err := s.History(ctx, "usd", "1y"); !errors.Is(err, errNoHistory) || len(asked) != before {
		t.Fatalf("asked again at once: %v %v", err, asked[before:])
	}

	charts["IDR=X"] = chartOf([2]any{1, 16000}, [2]any{2, 16100})
	s.entry("usd", "1y").until = s.entry("usd", "1y").until.Add(-2 * retryAfter)
	if got, err := s.History(ctx, "usd", "1y"); err != nil || got.High != 16100 {
		t.Fatalf("after it came back: %v %+v", err, got)
	}

	delete(charts, "IDR=X")
	s.entry("usd", "1y").until = s.entry("usd", "1y").until.Add(-24 * 365 * retryAfter)
	if got, err := s.History(ctx, "usd", "1y"); err != nil || got.High != 16100 {
		t.Fatalf("stale: %v %+v", err, got)
	}
}
