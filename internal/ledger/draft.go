package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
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
	ID          string  `json:"id"`
	Type        string  `json:"type"` // income, expense or transfer
	Amount      *int64  `json:"amount"`
	Fee         int64   `json:"fee"`
	AccountID   *string `json:"account_id"`
	ToAccountID *string `json:"to_account_id"` // only of a transfer
	CategoryID  *string `json:"category_id"`
	OccurredOn  string  `json:"occurred_on"`
	Merchant    string  `json:"merchant"`
	Note        string  `json:"note"`
	// Suggested names what the user did not say and ARTA took from what they
	// usually do: account, category or both.
	Suggested []string `json:"suggested"`
}

const (
	// DraftTool is what the model calls to prepare transactions.
	DraftTool = "draft_transaction"
	// maxDrafts is how many fit in one call, which has a limited length.
	maxDrafts = 5
)

// names are what a user has to choose from.
type names struct {
	kinds   []row[category]
	wallets []row[account]
}

func (s *Service) names(ctx context.Context, userID string) (n names, err error) {
	const active = "AND archived_at IS NULL ORDER BY sort_order, id"
	if n.kinds, err = categories.query(ctx, s.db, active, userID); err == nil {
		n.wallets, err = accounts.query(ctx, s.db, active, userID)
	}
	return n, err
}

func (n names) wallet(id *string) string {
	if i := slices.IndexFunc(n.wallets, func(r row[account]) bool { return id != nil && r.ID == *id }); i >= 0 {
		return n.wallets[i].Fields.Name
	}
	return ""
}

func (n names) category(id *string) string {
	if i := slices.IndexFunc(n.kinds, func(r row[category]) bool { return id != nil && r.ID == *id }); i >= 0 {
		return n.kinds[i].Fields.Name
	}
	return ""
}

// see is a draft as the model gets it.
func (n names) see(d Draft) map[string]any {
	out := map[string]any{"type": d.Type, "date": d.OccurredOn, "merchant": d.Merchant, "note": d.Note}
	missing := []string{}
	add := func(field, value string) {
		if value == "" {
			missing = append(missing, field)
		} else {
			out[field] = value
		}
	}
	if d.Amount == nil {
		missing = append(missing, "amount")
	} else {
		out["amount"] = *d.Amount
	}
	if d.Fee > 0 {
		out["fee"] = d.Fee
	}
	add("account", n.wallet(d.AccountID))
	if d.Type == "transfer" {
		add("to_account", n.wallet(d.ToAccountID))
	} else {
		add("category", n.category(d.CategoryID))
	}
	out["missing"] = missing
	if len(d.Suggested) > 0 {
		out["from_habit"] = d.Suggested
	}
	return out
}

// DescribeDrafts returns the tool, with the categories of the user to choose
// from, and what the model has to know of the drafts made earlier.
func (s *Service) DescribeDrafts(ctx context.Context, userID string, earlier []Draft) (tool ai.Tool, list string, err error) {
	n, err := s.names(ctx, userID)
	if err != nil {
		return ai.Tool{}, "", err
	}
	kinds := map[string][]string{}
	for _, r := range n.kinds {
		kinds[r.Fields.Type] = append(kinds[r.Fields.Type], r.Fields.Name)
	}
	text := func(description string) map[string]string {
		return map[string]string{"type": "string", "description": description}
	}
	item := map[string]any{
		"type": "object", "required": []string{"text", "type", "continues"},
		"properties": map[string]any{
			"text": text("Potongan pesan terakhir pengguna tentang transaksi ini, disalin persis: nominal, barang, dan dompetnya."),
			"type": map[string]any{"type": "string", "enum": []string{"expense", "income", "transfer"},
				"description": "transfer hanya untuk uang yang pindah antar dompet milik pengguna sendiri, seperti isi saldo, tarik tunai, menabung, atau membayar kartu kredit. Mengirim uang ke orang lain adalah expense."},
			"continues": map[string]string{"type": "integer", "description": "Nomor draf sebelumnya yang diralat atau dilengkapi, seperti \"eh salah, 21rb\" atau \"pakai OVO\". 0 bila ini transaksi lain."},
			"amount":    map[string]string{"type": "integer", "description": "Rupiah penuh: 18rb menjadi 18000, 1,5jt menjadi 1500000. Kosongkan bila pengguna tidak menyebutnya."},
			"fee":       map[string]string{"type": "integer", "description": "Biaya admin di luar nominal, hanya bila disebut."},
			"category": text("Pilih yang paling cocok dengan yang dibeli atau diterima, walau pengguna tidak menyebut kategorinya. Persis salah satu nama ini. Untuk expense: " + strings.Join(kinds["expense"], ", ") +
				". Untuk income: " + strings.Join(kinds["income"], ", ") + ". Kosongkan untuk transfer, atau bila tidak ada petunjuk sama sekali."),
			"account":    text("Dompet, bank, atau alat bayar yang disebut pengguna, dengan kata pengguna. Untuk transfer: asal uangnya. Kosongkan bila tidak disebut; jangan memilihkan."),
			"to_account": text("Hanya untuk transfer: dompet tujuannya, dengan kata pengguna."),
			"date":       text("YYYY-MM-DD. Kosongkan untuk hari ini."),
			"merchant":   text("Nama toko, tempat, atau pemberi uang, hanya bila disebut."),
			"note":       text("Apa yang dibeli atau diterima, dengan kata pengguna. Tanpa nominal."),
		},
	}
	parameters, err := json.Marshal(map[string]any{
		"type": "object", "required": []string{"transactions"},
		"properties": map[string]any{"transactions": map[string]any{"type": "array", "minItems": 1, "maxItems": maxDrafts, "items": item}},
	})
	if err != nil {
		return ai.Tool{}, "", err
	}
	for i, d := range earlier {
		saved, err := s.saved(ctx, userID, d.ID)
		if err != nil {
			return ai.Tool{}, "", err
		}
		seen := n.see(d)
		seen["number"], seen["saved"] = i+1, saved
		raw, err := json.Marshal(seen)
		if err != nil {
			return ai.Tool{}, "", err
		}
		list += "\n" + string(raw)
	}
	return ai.Tool{Name: DraftTool, Parameters: parameters, Description: "Siapkan draf pengeluaran, pemasukan, atau transfer yang diminta pengguna untuk dicatat, semuanya dalam satu panggilan. " +
		"Draf belum tersimpan: pengguna memeriksa dan menyimpannya sendiri di bawah jawaban. missing menyebut yang masih kosong, from_habit yang diisi ARTA dari kebiasaan pengguna."}, list, nil
}

func (s *Service) saved(ctx context.Context, userID, id string) (saved bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM transactions WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL)`,
		userID, id).Scan(&saved)
	return saved, err
}

// understood is one transaction as the model read it.
type understood struct {
	Text, Type, Category, Account, Date, Merchant, Note string
	ToAccount                                           string `json:"to_account"`
	Amount, Fee                                         float64
	Continues                                           int
}

// DraftTransactions turns what the model understood into drafts, and says so to
// the model in result. said is what the user wrote last, and wrote whether an
// amount is in a text: the model does not get to choose an amount or a wallet
// itself. earlier are the drafts by the numbers that DescribeDrafts gave them.
func (s *Service) DraftTransactions(ctx context.Context, userID, arguments, said string, earlier []Draft,
	wrote func(int64, string) bool) (drafts []Draft, result string, err error) {
	var in struct{ Transactions []understood }
	if json.Unmarshal([]byte(arguments), &in) != nil || len(in.Transactions) == 0 {
		return nil, problem("Isi transactions dengan daftar transaksi."), nil
	}
	n, err := s.names(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	_, today, _, err := periodAt(ctx, s.db, userID, time.Now())
	if err != nil {
		return nil, "", err
	}
	past, err := s.recorded(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	out := map[string]any{"saved": false}
	seen := []any{}
	used := map[int]bool{}
	for i, u := range in.Transactions {
		if i == maxDrafts {
			out["error"] = fmt.Sprintf("Paling banyak %d transaksi per pesan. Minta pengguna mengirim sisanya di pesan berikutnya.", maxDrafts)
			break
		}
		var old *Draft
		if u.Continues > 0 && u.Continues <= len(earlier) && !used[u.Continues] {
			old, used[u.Continues] = &earlier[u.Continues-1], true
			saved, err := s.saved(ctx, userID, old.ID)
			if err != nil {
				return nil, "", err
			}
			if saved {
				seen = append(seen, map[string]string{"error": "Draf itu sudah disimpan pengguna. Minta pengguna mengetuk Buka transaksi di bawah draf tadi, lalu Ubah. " +
					"Bila ini transaksi lain, panggil lagi dengan continues 0."})
				continue
			}
		}
		d, wrong := n.draft(u, old, said, len(in.Transactions) == 1, today, past, wrote)
		if wrong != "" {
			seen = append(seen, map[string]string{"error": wrong})
			continue
		}
		drafts = append(drafts, d)
		seen = append(seen, n.see(d))
	}
	out["drafts"] = seen
	raw, err := json.Marshal(out)
	return drafts, string(raw), err
}

// draft checks what the model understood against what the user wrote. old is the
// draft that this corrects, or nil; alone is whether the message is about
// nothing else.
func (n names) draft(u understood, old *Draft, said string, alone bool, today time.Time, past []habit,
	wrote func(int64, string) bool) (d Draft, wrong string) {
	if u.Type != "income" && u.Type != "expense" && u.Type != "transfer" {
		return d, "Isi type dengan expense, income, atau transfer."
	}
	d = Draft{ID: uuid.NewString(), OccurredOn: today.Format(time.DateOnly)}
	if old != nil {
		d = *old
		if (d.Type == "transfer") != (u.Type == "transfer") {
			d.ToAccountID = nil
		}
		if d.Type != u.Type {
			d.CategoryID = nil
		}
	}
	d.Type, d.Suggested = u.Type, slices.Clone(d.Suggested)
	if u.Date != "" {
		day, err := time.Parse(time.DateOnly, u.Date)
		if err != nil {
			return d, "Tulis tanggal seperti 2026-12-24."
		}
		if day.After(today) || day.Year() < 2000 {
			return d, "Tanggalnya di masa depan atau terlalu lama. Hari ini " + today.Format(time.DateOnly) + "."
		}
		if old == nil || old.OccurredOn != u.Date {
			day = lately(day, today, said)
		}
		d.OccurredOn = day.Format(time.DateOnly)
	}
	if text := tidy(u.Merchant, 80); text != "" {
		d.Merchant = text
	}
	if d.Type == "transfer" {
		d.Merchant = "" // It has none.
	}
	if text := tidy(u.Note, 500); text != "" {
		d.Note = text
	}

	// The part about this transaction, when that is really in the message.
	part := said
	if !alone && len(wordsOf(u.Text)) > 0 && strings.Contains(squeezed(said), squeezed(u.Text)) {
		part = u.Text
	}
	sum := func(value float64) (int64, bool) {
		amount := int64(value)
		return amount, amount > 0 && amount < maxAmount && float64(amount) == value &&
			(wrote(amount, part) || !hasDigit(part) && wrote(amount, said))
	}
	if amount, ok := sum(u.Amount); ok {
		d.Amount = &amount
	}
	if fee, ok := sum(u.Fee); ok {
		d.Fee = fee
	}
	if d.Type == "income" {
		d.Fee = 0
	}

	if d.Type == "transfer" {
		d.CategoryID = nil
		from, to := sides(part)
		d.AccountID = n.side(d.AccountID, u.Account, from, part)
		d.ToAccountID = n.side(d.ToAccountID, u.ToAccount, to, part)
		if d.ToAccountID == nil && d.AccountID != nil && from != "" && to == "" {
			d.ToAccountID = n.paid(part)
		}
		if d.AccountID != nil && d.ToAccountID != nil && *d.AccountID == *d.ToAccountID {
			d.ToAccountID = nil
		}
		d.Suggested = []string{}
		return d, ""
	}

	usual := habitsFor(past, d)
	named := false // whether the category is what the user calls it
	if i := slices.IndexFunc(n.kinds, func(r row[category]) bool {
		return r.Fields.Type == d.Type && strings.EqualFold(r.Fields.Name, strings.TrimSpace(u.Category))
	}); i >= 0 && (d.CategoryID == nil || *d.CategoryID != n.kinds[i].ID) {
		d.CategoryID = &n.kinds[i].ID
		d.forget("category")
	}
	if d.CategoryID != nil {
		words, _ := overlap(n.category(d.CategoryID), spansOf(part))
		named = words != ""
	}
	if id := usual("category"); id != "" && !named && n.category(&id) != "" && (d.CategoryID == nil || old == nil && *d.CategoryID != id) {
		d.CategoryID = &id
		d.Suggested = append(d.Suggested, "category")
	}

	i, mentioned := n.meant(u.Account, part)
	if i < 0 && !mentioned && part != said {
		// "Kopi 18rb dan roti 12rb, pakai GoPay": one wallet for all of them.
		if j, _ := n.meant(u.Account, said); j >= 0 && n.only(j, said) {
			i = j
		}
	}
	switch {
	case i >= 0:
		d.AccountID = &n.wallets[i].ID
		d.forget("account")
	case mentioned:
		d.AccountID = nil // It is unclear which one.
		d.forget("account")
	case d.AccountID != nil || strings.TrimSpace(u.Account) != "":
	case len(n.wallets) == 1:
		d.AccountID = &n.wallets[0].ID
	default:
		if id := usual("account"); id != "" && n.wallet(&id) != "" {
			d.AccountID = &id
			d.Suggested = append(d.Suggested, "account")
		}
	}
	if d.Suggested == nil {
		d.Suggested = []string{}
	}
	return d, ""
}

// aYear finds a year in what the user wrote, or a time ago that can be longer.
var aYear = regexp.MustCompile(`(?i)\b(19|20)\d\d\b|\d[/.-]\d{1,2}[/.-]\d\d\b|tahun|\bthn\b|\d+ ?(bulan|bln)\b|belas bulan`)

// lately moves a day to the last time it was that date, unless the user wrote
// about a year: the model sometimes takes "kemarin" for a day of last year.
func lately(day, today time.Time, said string) time.Time {
	if aYear.MatchString(said) {
		return day
	}
	for year := today.Year(); year > day.Year(); year-- {
		last := time.Date(year, day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		if last.Day() == day.Day() && last.Format(time.DateOnly) <= today.Format(time.DateOnly) {
			return last
		}
	}
	return day
}

func (d *Draft) forget(field string) {
	d.Suggested = slices.DeleteFunc(d.Suggested, func(f string) bool { return f == field })
}

// habit is a transaction from before, to learn from.
type habit struct{ kind, account, category, merchant, note string }

// recorded returns what the user wrote down lately, the newest first.
func (s *Service) recorded(ctx context.Context, userID string) (out []habit, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT type, account_id, category_id, lower(merchant), lower(note) FROM transactions
		WHERE user_id = $1 AND deleted_at IS NULL AND type IN ('income', 'expense') AND merchant || note <> ''
			AND occurred_at > now() - interval '180 days'
		ORDER BY occurred_at DESC LIMIT 1000`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var h habit
		if err := rows.Scan(&h.kind, &h.account, &h.category, &h.merchant, &h.note); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// habitsFor looks at the last ten transactions like d. A field is a habit when
// it was the same in at least three of them, and in four of every five.
func habitsFor(past []habit, d Draft) func(field string) string {
	words, merchant := wordsOf(d.Note), strings.ToLower(d.Merchant)
	var like []habit
	for _, h := range past {
		if h.kind == d.Type && (merchant != "" && h.merchant == merchant || alike(words, wordsOf(h.note))) && len(like) < 10 {
			like = append(like, h)
		}
	}
	return func(field string) string {
		count := map[string]int{}
		for _, h := range like {
			value := h.account
			if field == "category" {
				value = h.category
			}
			if count[value]++; count[value] >= 3 && 5*count[value] >= 4*len(like) {
				return value
			}
		}
		return ""
	}
}

// alike tells whether all words of one note are in the other: "kopi" and
// "kopi susu" are alike, "beli sabun" and "beli makan" are not.
func alike(a, b []string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) > 0 && !slices.ContainsFunc(a, func(word string) bool { return !slices.Contains(b, word) })
}

func hasDigit(text string) bool { return strings.ContainsFunc(text, unicode.IsDigit) }

func squeezed(text string) string { return " " + strings.Join(wordsOf(text), " ") + " " }

// tidy makes the text of the model fit for a field of one line.
func tidy(text string, longest int) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(text); len(runes) > longest {
		text = strings.TrimSpace(string(runes[:longest]))
	}
	return text
}

var direction = regexp.MustCompile(`(?i)\b(dari|ke)\b`)

// sides cuts "dari Mandiri ke GoPay" in two. A side is "" when the word for it
// is not there.
func sides(text string) (from, to string) {
	found := direction.FindAllStringIndex(text, -1)
	for i, at := range found {
		end := len(text)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		if strings.EqualFold(text[at[0]:at[1]], "ke") {
			to += text[at[1]:end] + " "
		} else {
			from += text[at[1]:end] + " "
		}
	}
	return from, to
}

// side returns one end of a transfer. before is what the draft had, segment
// what the user wrote about this end, if they used a word for it.
func (n names) side(before *string, account, segment, part string) *string {
	if strings.TrimSpace(account) == "" {
		return before
	}
	for _, text := range []string{segment, part} {
		i, mentioned := n.meant(account, text)
		if i >= 0 {
			return &n.wallets[i].ID
		}
		if mentioned && text == segment {
			return nil
		}
	}
	return before
}

// paid returns the wallet in "bayar kartu kredit 500rb dari mandiri", which the
// model sometimes leaves out: the one named in full before "dari".
func (n names) paid(part string) *string {
	before := part[:direction.FindStringIndex(part)[0]]
	i, _ := n.meant(before, before)
	if i < 0 {
		return nil
	}
	if _, whole := overlap(n.wallets[i].Fields.Name, spansOf(before)); !whole {
		return nil
	}
	return &n.wallets[i].ID
}

// only tells whether a text names no wallet but wallet i.
func (n names) only(i int, text string) bool {
	spans := spansOf(text)
	mine, _ := overlap(n.wallets[i].Fields.Name, spans)
	return !slices.ContainsFunc(n.wallets, func(w row[account]) bool {
		words, _ := overlap(w.Fields.Name, spans)
		return !strings.Contains(mine, words)
	})
}

func (n names) meant(account, text string) (i int, mentioned bool) {
	list := make([]string, len(n.wallets))
	for i, w := range n.wallets {
		list[i] = w.Fields.Name
	}
	return walletMeant(list, account, text)
}

// walletMeant returns which of names a text is about, or -1 when that is not
// one for certain, and whether there is any of them in it. account is what the
// model made of it; both have to agree.
func walletMeant(names []string, account, text string) (found int, mentioned bool) {
	spans, wanted := spansOf(text), spansOf(account)
	type match struct {
		name     int
		words    string // of the name, in the text
		whole    bool
		asked    int // how much of the name is in account
		askedAll bool
	}
	var best []match
	for i, name := range names {
		words, whole := overlap(name, spans)
		if words == "" {
			continue
		}
		mentioned = true
		asked, all := overlap(name, wanted)
		if asked == "" {
			continue
		}
		m := match{i, words, whole, len(asked), all}
		switch {
		case len(best) == 0 || m.whole && !best[0].whole || m.whole == best[0].whole && len(m.words) > len(best[0].words) && strings.Contains(m.words, best[0].words):
			best = []match{m}
		case m.whole != best[0].whole || len(m.words) < len(best[0].words) && strings.Contains(best[0].words, m.words):
		default:
			best = append(best, m)
		}
	}
	if len(best) > 1 {
		// Both are in the text by names of their own, so the model may tell which.
		apart := !slices.ContainsFunc(best[1:], func(m match) bool { return m.words == best[0].words })
		asked := slices.DeleteFunc(slices.Clone(best), func(m match) bool { return !m.askedAll })
		if !apart || len(asked) != 1 {
			return -1, true
		}
		best = asked
	}
	if len(best) == 0 {
		return -1, mentioned
	}
	return best[0].name, true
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

// overlap returns the most words of a name, next to each other and written as
// one, that are in a text, and whether that is all of them.
func overlap(name string, spans map[string]bool) (most string, all bool) {
	words, count := wordsOf(name), 0
	for i := range words {
		for j := i + 1; j <= len(words); j++ {
			if text := strings.Join(words[i:j], ""); j-i > count && spans[text] {
				most, count = text, j-i
			}
		}
	}
	return most, count > 0 && count == len(words)
}
