package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const file = `{"date":"2026-12-24","usd":{"1inch":19.9,"btc":0.00002,"idr":18000.5,"xau":0.00025}}`

func TestParse(t *testing.T) {
	got, err := parse([]byte(file))
	// 18000.5 / 0.00025 / 31.1034768 = 2,314,918.6
	if want := (Prices{Date: "2026-12-24", USD: 18001, GoldGram: 2314918, BTC: 900025000}); err != nil || *got != want {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
	for _, bad := range []string{
		``, `{}`, `{"date":"x","usd":{"btc":1,"idr":1,"xau":1}}`,
		`{"date":"2026-12-24","usd":{"btc":0,"idr":1,"xau":1}}`, `{"date":"2026-12-24","usd":{"btc":1,"idr":1}}`,
	} {
		if got, err := parse([]byte(bad)); err == nil {
			t.Errorf("%s gives %+v", bad, got)
		}
	}
}

func TestRefresh(t *testing.T) {
	answer := ""
	first := httptest.NewServer(http.NotFoundHandler())
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }))
	defer first.Close()
	defer second.Close()
	s := NewSource()
	s.addresses = []string{first.URL, second.URL}

	if s.Latest() != nil || s.Refresh(context.Background()) == nil || s.Latest() != nil {
		t.Fatal("prices out of nothing")
	}
	answer = file
	if err := s.Refresh(context.Background()); err != nil || s.Latest().Date != "2026-12-24" {
		t.Fatalf("after the second address: %v, %+v", err, s.Latest())
	}
	for _, later := range []string{`{}`, `{"date":"2026-12-23","usd":{"btc":1,"idr":1,"xau":1}}`} {
		answer = later
		_ = s.Refresh(context.Background())
		if s.Latest().USD != 18001 {
			t.Fatalf("%s replaced newer prices", later)
		}
	}
}
