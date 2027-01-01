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

// ClosedPeriods returns the weeks, months or years that ended and have records,
// the newest first, and today where the user lives.
func (s *Service) ClosedPeriods(ctx context.Context, userID string, kind period.Kind) (closed []period.Period, today time.Time, err error) {
	err = s.snapshot(ctx, func(tx *sql.Tx) error {
		month, day, zone, err := periodAt(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		today = day
		current := kind.Around(day, month.Start.Day())
		rows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT `+countedDay+` AS day FROM transactions
			WHERE user_id = $1 AND deleted_at IS NULL AND `+countedDay+` < $3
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
			p := kind.Around(recorded, month.Start.Day())
			if n := len(closed); n == 0 || closed[n-1] != p {
				closed = append(closed, p)
			}
		}
		return rows.Err()
	})
	return closed[:min(len(closed), maxPeriods)], today, err
}

// FactsOf returns the figures of a period, next to the one before it. They are
// the ones of 50/30/20. Balances, budgets and goals stay out: ARTA only
// knows those as they are now.
func (s *Service) FactsOf(ctx context.Context, userID string, kind period.Kind, p period.Period) (Facts, error) {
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
		earlier := kind.Before(p)
		before, err := within(ctx, tx, userID, earlier, zone)
		if err != nil {
			return err
		}
		// Someone who began recording halfway would seem to spend far more now,
		// also when something older was added later.
		var first time.Time
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(min(`+countedDay+`) FILTER (WHERE NOT skip_balance), min(`+countedDay+`))
			FROM transactions WHERE user_id = $1 AND deleted_at IS NULL`, userID, zone).Scan(&first); err != nil {
			return err
		}
		partly := len(before) > 0 && begunHalfway(first, earlier)
		if partly {
			before = nil
		}
		out = factsFrom(recorded, before, names, kind, p.Days(), !begunHalfway(first, p))
		if partly {
			out.Limits[slices.Index(out.Limits, noComparison(kind))] = fmt.Sprintf(
				"Catatan Anda baru dimulai %s, jadi belum dibandingkan dengan %s.", dayName(first), earlierName(kind))
		} else if len(before) > 0 && kind == period.Custom {
			out.Limits = append(out.Limits, fmt.Sprintf("Dibandingkan dengan %s sampai %s, yang sama panjangnya.",
				dayName(earlier.Start), dayName(earlier.End)))
		}
		if begunHalfway(first, p) && p.Days() >= shortest {
			out.Limits = append(out.Limits, fmt.Sprintf(
				"Catatan Anda baru dimulai %s, jadi angkanya belum menggambarkan seluruh periode ini dan tidak dibandingkan dengan pemasukan.", dayName(first)))
		}
		return nil
	})
	return out, err
}

// An income comes once a month for most people, so next to fewer days than the
// shortest month it says nothing.
const shortest = 28

func earlierName(kind period.Kind) string {
	return map[period.Kind]string{period.Week: "minggu", period.Month: "periode", period.Year: "tahun", period.Custom: "rentang"}[kind] + " sebelumnya"
}

func noComparison(kind period.Kind) string {
	return "Belum ada catatan di " + earlierName(kind) + ", jadi belum ada pembanding."
}

// factsFrom puts the figures in words. Without the whole period they are not
// compared with the income: most of what it paid for was never written down.
func factsFrom(recorded, before []analysis.Transaction, names map[string]string, kind period.Kind, days int, whole bool) Facts {
	short, earlier := days < shortest, " di "+earlierName(kind)

	now, unrecorded := analysis.Summarize(recorded)
	past, _ := analysis.Summarize(before)
	compared := len(before) > 0
	out := Facts{Items: []Fact{}, Limits: []string{"Hanya membaca yang tercatat di ARTA, tanpa tahu alasannya."}}
	add := func(name, text string) {
		out.Items = append(out.Items, Fact{fmt.Sprintf("f%d", len(out.Items)+1), name, text})
	}
	figure := func(amount int64, percent *int, was int64) string {
		text := rupiah(amount)
		if percent != nil && !short && whole {
			text += fmt.Sprintf(", %d%% dari pemasukan", *percent)
		}
		switch {
		case !compared || amount < 0 || was < 0:
		case amount > was:
			text += ", naik " + rupiah(amount-was) + " dari " + rupiah(was) + earlier
		case amount < was:
			text += ", turun " + rupiah(was-amount) + " dari " + rupiah(was) + earlier
		default:
			text += ", sama dengan " + earlierName(kind)
		}
		return text
	}

	switch {
	case !short:
		add("Pemasukan", figure(now.Income, nil, past.Income))
	case now.Income > 0:
		add("Pemasukan", rupiah(now.Income))
	}
	add("Kebutuhan", figure(now.Needs.Amount, now.Needs.Percent, past.Needs.Amount))
	add("Keinginan", figure(now.Wants.Amount, now.Wants.Percent, past.Wants.Amount))
	// In words, because a minus is easily lost in a sentence.
	if now.Savings.Amount < 0 {
		add("Tabungan", "simpanan terpakai atau utang bertambah, bersih "+rupiah(-now.Savings.Amount))
	} else {
		add("Tabungan", figure(now.Savings.Amount, now.Savings.Percent, past.Savings.Amount))
	}
	if short {
		out.Limits = append(out.Limits, "Kurang dari satu bulan, jadi pengeluaran tidak dibandingkan dengan pemasukan.")
	} else if !whole {
		// Nothing to say: what is left over was mostly never written down.
	} else if now.Unallocated.Amount < 0 {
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
		out.Limits = append(out.Limits, noComparison(kind))
	}
	if now.Income == 0 && !short {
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
