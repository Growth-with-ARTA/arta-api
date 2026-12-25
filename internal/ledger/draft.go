package ledger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"arta-api/internal/ai"
)

// Draft is a transaction that the user still has to look at and save. What was
// not clear is null.
type Draft struct {
	// ID is for the transaction. A correction keeps it, so it can only be saved once.
	ID         string  `json:"id"`
	Type       string  `json:"type"` // income or expense
	Amount     *int64  `json:"amount"`
	AccountID  *string `json:"account_id"`
	CategoryID *string `json:"category_id"`
	OccurredOn string  `json:"occurred_on"`
	Merchant   string  `json:"merchant"`
	Note       string  `json:"note"`
}

// DraftTool is what the model calls to prepare a transaction.
const DraftTool = "draft_transaction"

// DescribeDraft returns the tool, with the categories of the user to choose from.
func (s *Service) DescribeDraft(ctx context.Context, userID string) (ai.Tool, error) {
	rows, err := categories.query(ctx, s.db, "AND archived_at IS NULL ORDER BY sort_order, id", userID)
	if err != nil {
		return ai.Tool{}, err
	}
	names := map[string][]string{}
	for _, r := range rows {
		names[r.Fields.Type] = append(names[r.Fields.Type], r.Fields.Name)
	}
	text := func(description string) map[string]string {
		return map[string]string{"type": "string", "description": description}
	}
	parameters, err := json.Marshal(map[string]any{
		"type": "object", "required": []string{"type", "continues"},
		"properties": map[string]any{
			"type":      map[string]any{"type": "string", "enum": []string{"expense", "income"}},
			"continues": map[string]string{"type": "boolean", "description": "true bila pesan ini meralat atau melengkapi draf sebelumnya, seperti \"eh salah, 21rb\" atau \"pakai OVO\". false bila ini pengeluaran atau pemasukan lain."},
			"amount":    map[string]string{"type": "integer", "description": "Rupiah penuh: 18rb menjadi 18000, 1,5jt menjadi 1500000. Kosongkan bila pengguna tidak menyebutnya."},
			"category": text("Pilih yang paling cocok dengan yang dibeli atau diterima, walau pengguna tidak menyebut kategorinya. Persis salah satu nama ini. Untuk expense: " + strings.Join(names["expense"], ", ") +
				". Untuk income: " + strings.Join(names["income"], ", ") + ". Kosongkan hanya bila tidak ada petunjuk sama sekali."),
			"account":  text("Dompet, bank, atau alat bayar yang disebut pengguna, dengan kata pengguna. Kosongkan bila tidak disebut; jangan memilihkan."),
			"date":     text("YYYY-MM-DD. Kosongkan untuk hari ini."),
			"merchant": text("Nama toko, tempat, atau pemberi uang, hanya bila disebut."),
			"note":     text("Apa yang dibeli atau diterima, dengan kata pengguna. Tanpa nominal."),
		},
	})
	return ai.Tool{Name: DraftTool, Parameters: parameters, Description: "Siapkan draf satu pengeluaran atau pemasukan yang diminta pengguna untuk dicatat. " +
		"Draf ini belum tersimpan: pengguna memeriksa dan menyimpannya sendiri di bawah jawaban. missing menyebut yang masih kosong. " +
		"Dengan continues true, draf sebelumnya diganti."}, err
}

// DraftTransaction turns what the model understood into a draft, and says so to
// the model in result. The draft is nil when nothing could be made of it. said
// is what the user wrote, the newest last, and wrote whether an amount is in
// there: the model does not get to choose an amount or a wallet itself.
// previous is the id of the last draft in the conversation, or "".
func (s *Service) DraftTransaction(ctx context.Context, userID, arguments string, said []string, previous string,
	wrote func(int64, []string) bool) (draft *Draft, result string, err error) {
	var in struct {
		Type, Category, Account, Date, Merchant, Note string
		Amount                                        float64
		Continues                                     bool
	}
	if json.Unmarshal([]byte(arguments), &in) != nil {
		return nil, problem("Argumennya tidak bisa dibaca."), nil
	}
	if in.Type != "income" && in.Type != "expense" {
		return nil, problem("Hanya expense atau income. Transfer dicatat di layar Transaksi."), nil
	}
	id := uuid.NewString()
	if !in.Continues {
		// Nothing carries over from what was bought before.
		said = said[len(said)-1:]
	} else if previous != "" {
		id = previous
		var saved bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM transactions WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL)`,
			userID, previous).Scan(&saved); err != nil {
			return nil, "", err
		}
		if saved {
			return nil, problem("Draf itu sudah disimpan pengguna. Minta pengguna mengetuk Buka transaksi di bawah draf tadi, lalu Ubah. " +
				"Bila ini transaksi lain, panggil lagi dengan continues false."), nil
		}
	}
	_, today, _, err := periodAt(ctx, s.db, userID, time.Now())
	if err != nil {
		return nil, "", err
	}
	day := today
	if in.Date != "" {
		if day, err = time.Parse(time.DateOnly, in.Date); err != nil {
			return nil, problem("Tulis tanggal seperti 2026-12-24."), nil
		}
		if day.After(today) || day.Year() < 2000 {
			return nil, problem("Tanggalnya di masa depan atau terlalu lama. Hari ini " + today.Format(time.DateOnly) + "."), nil
		}
	}

	d := &Draft{ID: id, Type: in.Type, OccurredOn: day.Format(time.DateOnly), Merchant: tidy(in.Merchant, 80), Note: tidy(in.Note, 500)}
	seen := map[string]any{"saved": false, "type": d.Type, "date": d.OccurredOn, "merchant": d.Merchant, "note": d.Note}
	missing := []string{}

	if amount := int64(in.Amount); amount > 0 && amount < maxAmount && float64(amount) == in.Amount && wrote(amount, said) {
		d.Amount, seen["amount"] = &amount, amount
	} else {
		missing = append(missing, "amount")
	}

	kinds, err := categories.query(ctx, s.db, "AND archived_at IS NULL ORDER BY sort_order, id", userID)
	if err != nil {
		return nil, "", err
	}
	if i := slices.IndexFunc(kinds, func(r row[category]) bool {
		return r.Fields.Type == in.Type && strings.EqualFold(r.Fields.Name, strings.TrimSpace(in.Category))
	}); i >= 0 {
		d.CategoryID, seen["category"] = &kinds[i].ID, kinds[i].Fields.Name
	} else {
		missing = append(missing, "category")
	}

	wallets, err := accounts.query(ctx, s.db, "AND archived_at IS NULL ORDER BY sort_order, id", userID)
	if err != nil {
		return nil, "", err
	}
	names := make([]string, len(wallets))
	for i, w := range wallets {
		names[i] = w.Fields.Name
	}
	if i := walletMeant(names, in.Account, said); i >= 0 {
		d.AccountID, seen["account"] = &wallets[i].ID, names[i]
	} else {
		missing = append(missing, "account")
		seen["accounts"] = names
	}

	seen["missing"] = missing
	raw, err := json.Marshal(seen)
	return d, string(raw), err
}

// tidy makes the text of the model fit for a field of one line.
func tidy(text string, longest int) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(text); len(runes) > longest {
		text = strings.TrimSpace(string(runes[:longest]))
	}
	return text
}

// walletMeant returns which of names the user wrote, or -1 when that is not one
// for certain. account is what the model made of it; both have to agree.
func walletMeant(names []string, account string, said []string) int {
	if strings.TrimSpace(account) == "" {
		if len(names) == 1 {
			return 0
		}
		return -1
	}
	for _, text := range slices.Backward(said) {
		spans := spansOf(text)
		best, whole, found := 0, false, []int{}
		for i, name := range names {
			n, all := overlap(name, spans)
			if n == 0 || n < best || n == best && whole && !all {
				continue
			}
			if n > best || all && !whole {
				found = nil
			}
			best, whole, found = n, all, append(found, i)
		}
		if len(found) == 0 {
			continue // nothing about a wallet here, so perhaps earlier
		}
		if len(found) > 1 {
			return -1
		}
		if n, _ := overlap(names[found[0]], spansOf(account)); n == 0 {
			return -1
		}
		return found[0]
	}
	return -1
}

func wordsOf(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// spansOf returns the words of a text, and neighbours written as one: "go pay"
// is GoPay too.
func spansOf(text string) map[string]bool {
	out, words := map[string]bool{}, wordsOf(text)
	for i := range words {
		for j := i + 1; j <= min(i+6, len(words)); j++ {
			out[strings.Join(words[i:j], "")] = true
		}
	}
	return out
}

// overlap returns how many words of a name, next to each other, are in a text,
// and whether that is all of them.
func overlap(name string, spans map[string]bool) (most int, all bool) {
	words := wordsOf(name)
	for i := range words {
		for j := i + 1; j <= len(words); j++ {
			if j-i > most && spans[strings.Join(words[i:j], "")] {
				most = j - i
			}
		}
	}
	return most, most > 0 && most == len(words)
}
