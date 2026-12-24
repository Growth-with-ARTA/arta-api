package ledger

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"arta-api/internal/analysis"
	"arta-api/internal/period"
)

// Fact is one figure of a period in words, worked out here and not by the
// language model.
type Fact struct {
	Key  string `json:"key"`  // to point at it: "f1"
	Name string `json:"name"` // "Pemasukan", or a category
	Text string `json:"text"` // "Rp1.500.000, 21% dari pemasukan, naik Rp300.000 dari Rp1.200.000"
}

// Facts is what the records say about a period that ended. The same records
// always give the same Facts.
type Facts struct {
	Items []Fact `json:"items"` // empty when nothing was recorded
	// Limits is what the figures leave out.
	Limits []string `json:"limits"`
}

// The largest pieces, and as many of those that changed most.
const maxFactPieces = 5

// ClosedPeriods returns the periods that ended and have records, the newest
// first, and today where the user lives.
func (s *Service) ClosedPeriods(ctx context.Context, userID string) (closed []period.Period, today time.Time, err error) {
	err = s.snapshot(ctx, func(tx *sql.Tx) error {
		current, day, zone, err := periodAt(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		today = day
		rows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT (occurred_at AT TIME ZONE $2)::date AS day FROM transactions
			WHERE user_id = $1 AND deleted_at IS NULL AND occurred_at < $3::date::timestamp AT TIME ZONE $2
			ORDER BY day DESC`, userID, zone, current.Start.Format(time.DateOnly))
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() && len(closed) <= maxPeriods {
			var recorded time.Time
			if err := rows.Scan(&recorded); err != nil {
				return err
			}
			p := period.Containing(recorded, current.Start.Day())
			if n := len(closed); n == 0 || closed[n-1] != p {
				closed = append(closed, p)
			}
		}
		return rows.Err()
	})
	return closed[:min(len(closed), maxPeriods)], today, err
}

// FactsOf returns the figures of a period, next to the period before it. They
// are the ones of 50/30/20. Balances, budgets and goals stay out: ARTA only
// knows those as they are now.
func (s *Service) FactsOf(ctx context.Context, userID string, p period.Period) (Facts, error) {
	out := Facts{Items: []Fact{}, Limits: []string{}}
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		_, _, zone, err := periodAt(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		names, err := namesOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		recorded, err := within(ctx, tx, userID, p, zone)
		if err != nil || len(recorded) == 0 {
			return err
		}
		before, err := within(ctx, tx, userID, p.Previous(), zone)
		if err != nil {
			return err
		}
		out = factsFrom(recorded, before, names)
		return nil
	})
	return out, err
}

func factsFrom(recorded, before []analysis.Transaction, names map[string]string) Facts {
	now, unrecorded := analysis.Summarize(recorded)
	past, _ := analysis.Summarize(before)
	compared := len(before) > 0
	out := Facts{Items: []Fact{}, Limits: []string{"Hanya membaca yang tercatat di ARTA, tanpa tahu alasannya."}}
	add := func(name, text string) {
		out.Items = append(out.Items, Fact{fmt.Sprintf("f%d", len(out.Items)+1), name, text})
	}
	figure := func(amount int64, percent *int, was int64) string {
		text := rupiah(amount)
		if percent != nil {
			text += fmt.Sprintf(", %d%% dari pemasukan", *percent)
		}
		switch {
		case !compared || amount < 0 || was < 0:
		case amount > was:
			text += ", naik " + rupiah(amount-was) + " dari " + rupiah(was) + " di periode sebelumnya"
		case amount < was:
			text += ", turun " + rupiah(was-amount) + " dari " + rupiah(was) + " di periode sebelumnya"
		default:
			text += ", sama dengan periode sebelumnya"
		}
		return text
	}

	add("Pemasukan", figure(now.Income, nil, past.Income))
	add("Kebutuhan", figure(now.Needs.Amount, now.Needs.Percent, past.Needs.Amount))
	add("Keinginan", figure(now.Wants.Amount, now.Wants.Percent, past.Wants.Amount))
	// In words, because a minus is easily lost in a sentence.
	if now.Savings.Amount < 0 {
		add("Tabungan", "simpanan terpakai atau utang bertambah, bersih "+rupiah(-now.Savings.Amount))
	} else {
		add("Tabungan", figure(now.Savings.Amount, now.Savings.Percent, past.Savings.Amount))
	}
	if now.Unallocated.Amount < 0 {
		add("Belum dialokasikan", "tidak ada; uang harian yang keluar lebih banyak "+rupiah(-now.Unallocated.Amount)+" daripada yang masuk")
	} else {
		add("Belum dialokasikan", figure(now.Unallocated.Amount, now.Unallocated.Percent, past.Unallocated.Amount))
	}

	pieces := analysis.Breakdown(recorded, before)
	chosen := slices.Clone(pieces[:min(len(pieces), maxFactPieces)])
	if compared {
		change := func(p analysis.Piece) int64 { return max(p.Amount-*p.Previous, *p.Previous-p.Amount) }
		rest := slices.Clone(pieces[len(chosen):])
		slices.SortStableFunc(rest, func(a, b analysis.Piece) int { return cmp.Compare(change(b), change(a)) })
		chosen = append(chosen, rest[:min(len(rest), maxFactPieces)]...)
	}
	for _, p := range chosen {
		var was int64
		if p.Previous != nil {
			was = *p.Previous
		}
		if p.Amount == 0 && was == 0 {
			continue
		}
		bucket := map[string]string{"needs": "kebutuhan", "wants": "keinginan"}[p.Bucket]
		add(pieceName(p, names), bucket+", "+figure(p.Amount, p.Percent, was))
	}

	if !compared {
		out.Limits = append(out.Limits, "Belum ada catatan di periode sebelumnya, jadi belum ada pembanding.")
	}
	if now.Income == 0 {
		out.Limits = append(out.Limits, "Tidak ada pemasukan yang tercatat, jadi persentasenya tidak bisa dihitung.")
	}
	if unrecorded.Out > 0 {
		out.Limits = append(out.Limits, "Penyesuaian saldo menunjukkan "+rupiah(unrecorded.Out)+" keluar tanpa rincian.")
	}
	if unrecorded.In > 0 {
		out.Limits = append(out.Limits, "Penyesuaian saldo menunjukkan "+rupiah(unrecorded.In)+" masuk tanpa rincian.")
	}
	return out
}

// DayName writes a date as "24 Des 2026".
func DayName(day time.Time) string { return dayName(day) }
