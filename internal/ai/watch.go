package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// tellBelow is the part of a budget that is left when the admin hears of it.
const tellBelow = 0.2

// Watch tells the admin once when the AI is about to stop, or has stopped, for
// lack of money, and again only after it recovered in between.
func (s *Service) Watch(ctx context.Context, tell func(ctx context.Context, subject, text string) error) error {
	spent, err := s.spentThisMonth(ctx)
	if err != nil {
		return err
	}
	budget := s.cfg.MonthlyBudget
	failed := s.alert(ctx, "ai_budget", budget-spent <= tellBelow*budget, tell, "Anggaran AI ARTA hampir habis",
		fmt.Sprintf(`Anggaran AI bulan ini sudah terpakai USD %.2f dari USD %.2f.

Setelah habis, Tanya ARTA dan insight berhenti untuk semua pengguna sampai bulan depan. Fitur lain tetap jalan. Batasnya diatur di AI_GLOBAL_MONTHLY_BUDGET_USD.
`, spent, budget))

	limit, left, reset, err := s.client.credit(ctx)
	switch {
	case err != nil:
		s.log.Warn("could not ask what the key may spend", "error", err)
	case limit != nil && left != nil:
		// It comes back by itself when the key says so.
		back := map[string]string{"daily": "besok", "weekly": "Senin depan", "monthly": "bulan depan"}[reset]
		if back == "" {
			back = "batasnya dinaikkan"
		}
		failed = errors.Join(failed, s.alert(ctx, "ai_key", *left <= tellBelow**limit, tell, "Jatah kunci AI ARTA hampir habis",
			fmt.Sprintf(`Jatah kunci OpenRouter tinggal USD %.2f dari USD %.2f.

Setelah habis, Tanya ARTA dan insight berhenti untuk semua pengguna sampai %s. Fitur lain tetap jalan. Batasnya diatur di openrouter.ai, bagian Keys.
`, *left, *limit, back)))
	}

	// Nothing says beforehand that the account itself is running out of credit.
	var refused bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM alerts WHERE name = 'ai_refused' AND sent_at IS NULL)`).
		Scan(&refused); err != nil || !refused {
		return errors.Join(failed, err)
	}
	if err := tell(ctx, "AI ARTA berhenti karena kredit habis",
		`OpenRouter menolak permintaan ARTA karena kreditnya habis. Tanya ARTA dan insight sedang berhenti untuk semua pengguna. Fitur lain tetap jalan.

Periksa saldo akun dan batas kuncinya di openrouter.ai.
`); err != nil {
		return errors.Join(failed, err)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE alerts SET sent_at = now() WHERE name = 'ai_refused'`)
	return errors.Join(failed, err)
}

// alert sends a mail when something starts to hold. What could not be sent is
// tried again next time.
func (s *Service) alert(ctx context.Context, name string, holds bool,
	tell func(ctx context.Context, subject, text string) error, subject, text string) error {
	if !holds {
		_, err := s.db.ExecContext(ctx, `DELETE FROM alerts WHERE name = $1`, name)
		return err
	}
	var told bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM alerts WHERE name = $1)`, name).Scan(&told); err != nil || told {
		return err
	}
	if err := tell(ctx, subject, text); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO alerts (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	return err
}

// credit asks OpenRouter what the key may still spend, in US dollars. Without a
// limit on the key both are nil.
func (c *client) credit(ctx context.Context) (limit, left *float64, reset string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+"/key", nil)
	if err != nil {
		return nil, nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, nil, "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, nil, "", fmt.Errorf("the provider answered %d about the key", res.StatusCode)
	}
	var out struct {
		Data *struct {
			Limit     *float64 `json:"limit"`
			Remaining *float64 `json:"limit_remaining"`
			Reset     string   `json:"limit_reset"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out) != nil || out.Data == nil {
		return nil, nil, "", errors.New("the provider sent something unreadable about the key")
	}
	return out.Data.Limit, out.Data.Remaining, strings.ToLower(out.Data.Reset), nil
}
