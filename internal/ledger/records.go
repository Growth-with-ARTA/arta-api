package ledger

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"arta-api/internal/analysis"
	"arta-api/internal/period"
)

// Record is something of a user in words, for Tanya ARTA to search
// (docs/06-ai-rag.md). The numbers in it are worked out here, not by the model.
type Record struct {
	Kind  string // "note" or "period_summary"
	ID    string // the transaction, or the first day of the period
	Title string
	Text  string
	// What it means, without the day and the amount: the same for every time of
	// a habit.
	Meaning           string
	FirstDay, LastDay time.Time
}

const (
	// shortcut: older notes drop out of search, not out of the records; raise it
	// when someone has more.
	maxNotes   = 5000
	maxPeriods = 24
	maxPieces  = 5
)

// Records returns what of a user can be searched: the transactions with a
// merchant or a note, newest first, and the periods that ended.
func (s *Service) Records(ctx context.Context, userID string) ([]Record, error) {
	var out []Record
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		out = nil
		current, _, zone, err := periodAt(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		names, err := namesOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		rows, err := transactions.query(ctx, tx, "AND deleted_at IS NULL AND (merchant <> '' OR note <> '')"+
			newestFirst+strconv.Itoa(maxNotes), userID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			record, err := noteRecord(r.ID, r.Fields, names, zone)
			if err != nil {
				return err
			}
			out = append(out, record)
		}

		var first sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT min(occurred_at) FROM transactions WHERE user_id = $1 AND deleted_at IS NULL`,
			userID).Scan(&first); err != nil || !first.Valid {
			return err
		}
		since, err := period.DateIn(first.Time, zone)
		if err != nil {
			return err
		}
		began, err := firstRecorded(ctx, tx, userID, zone)
		if err != nil {
			return err
		}
		for p, n := current.Previous(), 0; n < maxPeriods && !p.End.Before(since); p, n = p.Previous(), n+1 {
			recorded, err := within(ctx, tx, userID, p, zone)
			if err != nil {
				return err
			}
			if len(recorded) == 0 {
				continue
			}
			before, err := within(ctx, tx, userID, p.Previous(), zone)
			if err != nil {
				return err
			}
			// Next to part of a period everything would seem to go up.
			if began != nil && begunHalfway(*began, p.Previous()) {
				before = nil
			}
			out = append(out, periodRecord(p, recorded, before, names, began != nil && begunHalfway(*began, p)))
		}
		return nil
	})
	return out, err
}

var monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func dayName(day time.Time) string {
	return fmt.Sprintf("%d %s %d", day.Day(), monthNames[day.Month()-1], day.Year())
}

// rupiah writes 18000 as "Rp18.000".
func rupiah(amount int64) string {
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}
	digits := strconv.FormatInt(amount, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return sign + "Rp" + digits
}

func noteRecord(id string, t transaction, names map[string]string, zone string) (Record, error) {
	at, err := time.Parse(time.RFC3339, t.OccurredAt)
	if err != nil {
		return Record{}, err
	}
	day, err := period.DateIn(at, zone)
	if err != nil {
		return Record{}, err
	}
	kind := map[string]string{"income": "pemasukan", "expense": "pengeluaran", "transfer": "transfer", adjustment: "penyesuaian saldo"}[t.Type]
	wallet := names[t.AccountID]
	if t.ToAccountID != "" {
		wallet += " ke " + names[t.ToAccountID]
	}
	parts := []string{dayName(day), kind + " " + rupiah(t.Amount)}
	if t.Fee > 0 {
		parts = append(parts, "biaya admin "+rupiah(t.Fee))
	}
	if t.CategoryID != "" {
		parts = append(parts, "kategori "+names[t.CategoryID])
	}
	parts = append(parts, "dompet "+wallet)
	if counts, err := time.Parse(time.DateOnly, t.CountsOn); err == nil {
		parts = append(parts, "dihitung mulai "+dayName(counts))
	}
	text := strings.Join(parts, " · ")
	if t.Merchant != "" {
		text += "\nTempat: " + t.Merchant
	}
	if t.Note != "" {
		text += "\nCatatan: " + t.Note
	}
	meaning := kind
	for _, part := range []string{names[t.CategoryID], t.Merchant, t.Note} {
		if part != "" {
			meaning += ". " + part
		}
	}
	return Record{"note", id, "Catatan " + dayName(day), text, meaning, day, day}, nil
}

func pieceName(piece analysis.Piece, names map[string]string) string {
	switch {
	case piece.CategoryID != nil:
		return names[*piece.CategoryID]
	case piece.Kind == "fee":
		return "Biaya admin"
	}
	return "Cicilan utang"
}

// periodRecord describes one period. When it was recorded partly, what is left
// over and the shares of the income would be wrong, so they are left out.
func periodRecord(p period.Period, recorded, before []analysis.Transaction, names map[string]string, partly bool) Record {
	s, unrecorded := analysis.Summarize(recorded)
	share := func(name string, part analysis.Part) string {
		if part.Percent == nil || partly {
			return name + " " + rupiah(part.Amount)
		}
		return fmt.Sprintf("%s %s (%d%% dari pemasukan)", name, rupiah(part.Amount), *part.Percent)
	}
	lines := []string{
		"Periode " + dayName(p.Start) + " sampai " + dayName(p.End) + ".",
		"Pemasukan " + rupiah(s.Income) + ". " + share("Kebutuhan", s.Needs) + ". " + share("Keinginan", s.Wants) + ". " +
			share("Tabungan", s.Savings) + ".",
	}
	if partly {
		lines = append(lines, "Catatan baru dimulai di tengah periode ini, jadi angkanya belum lengkap.")
	} else {
		lines[1] += " " + share("Belum dialokasikan", s.Unallocated) + "."
	}
	if unrecorded.Out > 0 || unrecorded.In > 0 {
		lines = append(lines, "Belum tercatat: keluar "+rupiah(unrecorded.Out)+", masuk "+rupiah(unrecorded.In)+".")
	}

	pieces := analysis.Breakdown(recorded, before)
	name := func(piece analysis.Piece) string { return pieceName(piece, names) }
	var largest []string
	for _, piece := range pieces {
		if piece.Amount > 0 && len(largest) < maxPieces {
			largest = append(largest, name(piece)+" "+rupiah(piece.Amount))
		}
	}
	if largest != nil {
		lines = append(lines, "Pengeluaran terbesar: "+strings.Join(largest, ", ")+".")
	}

	if len(before) > 0 {
		change := func(piece analysis.Piece) int64 {
			if d := piece.Amount - *piece.Previous; d >= 0 {
				return d
			}
			return *piece.Previous - piece.Amount
		}
		slices.SortStableFunc(pieces, func(a, b analysis.Piece) int { return cmp.Compare(change(b), change(a)) })
		var changed []string
		for _, piece := range pieces {
			if change(piece) == 0 || len(changed) == maxPieces {
				break
			}
			word := "naik"
			if piece.Amount < *piece.Previous {
				word = "turun"
			}
			changed = append(changed, name(piece)+" "+word+" "+rupiah(change(piece)))
		}
		if changed != nil {
			lines = append(lines, "Dibanding periode sebelumnya: "+strings.Join(changed, ", ")+".")
		}
	}
	title, text := "Ringkasan "+dayName(p.Start)+" sampai "+dayName(p.End), strings.Join(lines, "\n")
	return Record{"period_summary", p.Start.Format(time.DateOnly), title, text, title + "\n" + text, p.Start, p.End}
}
