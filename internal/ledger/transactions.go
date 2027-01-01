package ledger

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

type transactionInput struct {
	Type        *string `json:"type"`
	AccountID   *string `json:"account_id"`
	ToAccountID *string `json:"to_account_id"`
	Amount      *int64  `json:"amount"`
	Fee         *int64  `json:"fee"`
	CategoryID  *string `json:"category_id"`
	OccurredAt  *string `json:"occurred_at"`
	CountsOn    *string `json:"counts_on"`
	Merchant    *string `json:"merchant"`
	Note        *string `json:"note"`
	SkipBalance *bool   `json:"skip_balance"`
	Deleted     *bool   `json:"deleted"`
}

type transaction struct {
	Type, AccountID string
	ToAccountID     string // "" unless it is a transfer
	Amount, Fee     int64
	CategoryID      string // "" for a transfer or an adjustment
	OccurredAt      string // UTC in whole seconds, so that equal moments are equal
	CountsOn        string // the day from which an income counts; "" is the day it arrived
	Merchant, Note  string
	SkipBalance     bool // the balance already includes it
	Deleted         bool
	RecurringID     string // "" unless it confirms a rule; the client cannot set it
}

const adjustment = "adjustment"

// maxAhead is how many days after it arrived an income can begin to count.
const maxAhead = 31

var transactions = table[transactionInput, transaction]{
	name:     "transactions",
	unsorted: true,
	columns: `type, account_id, coalesce(to_account_id::text, ''), amount, fee, coalesce(category_id::text, ''),
		to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), merchant, note, skip_balance,
		deleted_at IS NOT NULL, coalesce(recurring_id::text, ''), coalesce(to_char(counts_on, 'YYYY-MM-DD'), '')`,
	scan: func(t *transaction) []any {
		return []any{&t.Type, &t.AccountID, &t.ToAccountID, &t.Amount, &t.Fee, &t.CategoryID,
			&t.OccurredAt, &t.Merchant, &t.Note, &t.SkipBalance, &t.Deleted, &t.RecurringID, &t.CountsOn}
	},
	apply: func(in transactionInput, t *transaction, _ bool) {
		put(&t.Type, in.Type)
		putID(&t.AccountID, in.AccountID)
		putID(&t.ToAccountID, in.ToAccountID)
		put(&t.Amount, in.Amount)
		put(&t.Fee, in.Fee)
		putID(&t.CategoryID, in.CategoryID)
		was := t.OccurredAt
		put(&t.OccurredAt, in.OccurredAt)
		if at, err := time.Parse(time.RFC3339, t.OccurredAt); err == nil {
			t.OccurredAt = at.UTC().Format(time.RFC3339)
		}
		// It was chosen for the old day.
		if t.OccurredAt != was {
			t.CountsOn = ""
		}
		put(&t.CountsOn, in.CountsOn)
		putTrimmed(&t.Merchant, in.Merchant)
		putTrimmed(&t.Note, in.Note)
		put(&t.SkipBalance, in.SkipBalance)
		put(&t.Deleted, in.Deleted)
	},
	check: checkTransaction,
	link:  linkTransaction,
	values: func(t transaction) ([]string, []any) {
		return []string{"type", "account_id", "to_account_id", "amount", "fee", "category_id", "occurred_at",
				"merchant", "note", "skip_balance", "deleted_at", "recurring_id", "counts_on"},
			[]any{t.Type, t.AccountID, orNull(t.ToAccountID), t.Amount, t.Fee, orNull(t.CategoryID), t.OccurredAt,
				t.Merchant, t.Note, t.SkipBalance, nowIf(t.Deleted), orNull(t.RecurringID), orNull(t.CountsOn)}
	},
	render: func(r row[transaction]) any {
		t := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version,
			"type": t.Type, "account_id": t.AccountID, "to_account_id": orNull(t.ToAccountID),
			"amount": t.Amount, "fee": t.Fee, "category_id": orNull(t.CategoryID),
			"occurred_at": t.OccurredAt, "counts_on": orNull(t.CountsOn), "merchant": t.Merchant, "note": t.Note,
			"skip_balance": t.SkipBalance, "deleted": t.Deleted,
			"recurring_id": orNull(t.RecurringID),
		}
	},
}

// onlyDeletes reports whether nothing else changes. Whatever is wrong with a
// transaction by now, it may go.
func (t transaction) onlyDeletes(before *transaction) bool {
	if before == nil || !t.Deleted {
		return false
	}
	t.Deleted = before.Deleted
	return t == *before
}

func checkTransaction(t transaction, before *transaction) map[string]string {
	if t.onlyDeletes(before) {
		return nil
	}
	fields := map[string]string{}
	if before != nil && before.Type != t.Type {
		fields["type"] = "Jenis transaksi tidak bisa diubah. Hapus, lalu catat yang baru."
		return fields
	}
	if message := checkText(t.Merchant, 80); message != "" {
		fields["merchant"] = message
	}
	if message := checkText(t.Note, 500); message != "" {
		fields["note"] = message
	}
	switch t.Type {
	case "income", "expense", "transfer":
	case adjustment:
		// Its amount is the difference that was found then.
		if before == nil {
			fields["type"] = "Penyesuaian dibuat lewat cocokkan saldo."
			return fields
		}
		same := *before
		same.Merchant, same.Note, same.Deleted = t.Merchant, t.Note, t.Deleted
		if same != t {
			fields["type"] = "Isi penyesuaian saldo tidak bisa diubah."
		}
		return fields
	default:
		fields["type"] = "Pilih pemasukan, pengeluaran, atau transfer."
		return fields
	}

	if uuid.Validate(t.AccountID) != nil {
		fields["account_id"] = "Pilih dompetnya."
	}
	if t.Type == "transfer" {
		switch {
		case uuid.Validate(t.ToAccountID) != nil:
			fields["to_account_id"] = "Pilih dompet tujuan."
		case t.ToAccountID == t.AccountID:
			fields["to_account_id"] = "Pilih dompet tujuan yang berbeda."
		}
		if t.CategoryID != "" {
			fields["category_id"] = "Transfer tidak memakai kategori."
		}
	} else {
		if t.ToAccountID != "" {
			fields["to_account_id"] = "Dompet tujuan hanya untuk transfer."
		}
		if uuid.Validate(t.CategoryID) != nil {
			fields["category_id"] = "Pilih kategorinya."
		}
	}
	switch {
	case t.Amount <= 0:
		fields["amount"] = "Isi nominalnya."
	case t.Amount >= maxAmount:
		fields["amount"] = "Angkanya terlalu besar."
	}
	switch {
	case t.Fee < 0 || t.Fee >= maxAmount:
		fields["fee"] = "Periksa biaya adminnya."
	case t.Fee > 0 && t.Type == "income":
		fields["fee"] = "Pemasukan tidak memakai biaya admin."
	}
	if t.CountsOn != "" && t.Type != "income" {
		fields["counts_on"] = "Hanya untuk pemasukan."
	}
	at, err := time.Parse(time.RFC3339, t.OccurredAt)
	switch {
	case err != nil:
		fields["occurred_at"] = "Tulis waktu seperti 2026-12-24T09:15:00+07:00."
	// One day of slack for a phone in another time zone.
	case at.After(time.Now().AddDate(0, 0, 1)):
		fields["occurred_at"] = "Tanggalnya tidak boleh di masa depan."
	}
	return fields
}

// linkTransaction checks what the transaction points at, and renews the wallets
// whose balance it changes.
func linkTransaction(ctx context.Context, tx *sql.Tx, userID, id string, t transaction, before *transaction) error {
	if before != nil && before.Amount != t.Amount {
		if err := followTransaction(ctx, tx, userID, id, t.Amount); err != nil {
			return err
		}
	}
	touched := []string{t.AccountID, t.ToAccountID}
	if before != nil {
		touched = append(touched, before.AccountID, before.ToAccountID)
	}
	if !t.onlyDeletes(before) {
		var zone string
		if err := tx.QueryRowContext(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&zone); err != nil {
			return err
		}
		at, err := time.Parse(time.RFC3339, t.OccurredAt)
		if err != nil {
			return err
		}
		day, err := period.DateIn(at, zone)
		if err != nil {
			return err
		}
		fields, err := checkReferences(ctx, tx, userID, t, day)
		if err != nil {
			return err
		}
		if len(fields) > 0 {
			return httpx.Invalid(fields)
		}
	}
	slices.Sort(touched)
	for _, id := range slices.Compact(touched) {
		if id == "" {
			continue
		}
		if err := touchAccount(ctx, tx, userID, id); err != nil {
			return err
		}
	}
	return nil
}

// checkReferences reports what is wrong with the wallets and the category that
// the transaction points at on day.
func checkReferences(ctx context.Context, tx *sql.Tx, userID string, t transaction, day time.Time) (map[string]string, error) {
	fields := map[string]string{}
	for field, id := range map[string]string{"account_id": t.AccountID, "to_account_id": t.ToAccountID} {
		if id == "" {
			continue
		}
		var opened time.Time
		err := tx.QueryRowContext(ctx,
			`SELECT opening_date FROM accounts WHERE user_id = $1 AND id = $2`, userID, id).Scan(&opened)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields[field] = "Dompet ini tidak ditemukan."
		case err != nil:
			return nil, err
		case day.Before(opened) && !t.SkipBalance:
			fields["occurred_at"] = "Tanggalnya sebelum dompet ini mulai dicatat."
		}
	}
	if t.CountsOn != "" {
		from, err := time.Parse(time.DateOnly, t.CountsOn)
		if err != nil || !from.After(day) || from.After(day.AddDate(0, 0, maxAhead)) {
			fields["counts_on"] = "Pilih tanggal sesudah uangnya masuk, paling lama 31 hari."
		}
	}
	if t.CategoryID != "" {
		var kind string
		err := tx.QueryRowContext(ctx,
			`SELECT type FROM categories WHERE user_id = $1 AND id = $2`, userID, t.CategoryID).Scan(&kind)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields["category_id"] = "Kategori ini tidak ditemukan."
		case err != nil:
			return nil, err
		case kind != t.Type:
			fields["category_id"] = "Kategori ini untuk jenis transaksi yang lain."
		}
	}
	return fields, nil
}

// touchAccount lets /sync hand out a wallet again, with its new balance. That
// is no edit of the wallet, so the version stays.
func touchAccount(ctx context.Context, tx *sql.Tx, userID, id string) error {
	seq, err := nextSeq(ctx, tx, userID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE accounts SET change_seq = $3 WHERE user_id = $1 AND id = $2`, userID, id, seq)
	return err
}

const (
	defaultList = 50
	maxList     = 200
)

// filter narrows down the transactions of a user. What is empty is not asked for.
type filter struct {
	from, to, kind        string // the days are those of the user
	accounts, categories  []string
	text                  string // in the merchant or the note
	beforeTime, beforeRow string // go on after this one
}

// where is the condition for table.query, whose $1 is the user.
func (f filter) where(userID string) (condition string, args []any, invalid map[string]string) {
	invalid = map[string]string{}
	condition, args = "AND deleted_at IS NULL", []any{userID}
	add := func(part string, values ...any) {
		for _, value := range values {
			args = append(args, value)
			part = strings.Replace(part, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		condition += " AND " + part
	}

	const localDay = `(occurred_at AT TIME ZONE (SELECT timezone FROM users WHERE id = $1))::date`
	for _, day := range []struct{ name, value, part string }{
		{"from", f.from, localDay + " >= ?"}, {"to", f.to, localDay + " <= ?"},
	} {
		if day.value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, day.value); err != nil {
			invalid[day.name] = "Tulis tanggal seperti 2026-12-24."
			continue
		}
		add(day.part, day.value)
	}
	if f.kind != "" {
		add("type = ?", f.kind)
	}
	if f.accounts != nil {
		add("(account_id = ANY(?::uuid[]) OR to_account_id = ANY(?::uuid[]))", f.accounts, f.accounts)
	}
	if f.categories != nil {
		add("category_id = ANY(?::uuid[])", f.categories)
	}
	if text := strings.TrimSpace(f.text); text != "" {
		if !utf8.ValidString(text) || checkText(text, 80) != "" {
			invalid["q"] = "Tulis kata yang dicari, maksimal 80 karakter."
		}
		add("position(lower(?) IN lower(merchant || ' ' || note)) > 0", text)
	}
	if f.beforeRow != "" {
		add("(occurred_at, id) < (?, ?)", f.beforeTime, f.beforeRow)
	}
	return condition, args, invalid
}

const newestFirst = " ORDER BY occurred_at DESC, id DESC LIMIT "

// listTransactions answers newest first, with the filters of the query.
func (s *Service) listTransactions(c *gin.Context) {
	f := filter{from: c.Query("from"), to: c.Query("to"), kind: c.Query("type"), text: c.Query("q")}
	fields := map[string]string{}
	for name, ids := range map[string]*[]string{"account_id": &f.accounts, "category_id": &f.categories} {
		value := c.Query(name)
		if value == "" {
			continue
		}
		id, err := uuid.Parse(value)
		if err != nil {
			fields[name] = "Isi dengan UUID."
			continue
		}
		*ids = []string{id.String()}
	}
	if value := c.Query("cursor"); value != "" {
		at, id, _ := strings.Cut(value, "_")
		_, err := time.Parse(time.RFC3339, at)
		if err != nil || uuid.Validate(id) != nil {
			fields["cursor"] = "Pakai cursor dari jawaban sebelumnya."
		} else {
			f.beforeTime, f.beforeRow = at, id
		}
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultList)))
	if err != nil || limit < 1 || limit > maxList {
		fields["limit"] = "Pakai 1 sampai " + strconv.Itoa(maxList) + "."
	}
	where, args, invalid := f.where(auth.UserID(c))
	maps.Copy(fields, invalid)
	if len(fields) > 0 {
		httpx.Answer(c, s.log, 0, nil, httpx.Invalid(fields))
		return
	}

	rows, err := transactions.query(c.Request.Context(), s.db, where+newestFirst+strconv.Itoa(limit+1), args...)
	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next = last.Fields.OccurredAt + "_" + last.ID
	}
	items := make([]any, len(rows))
	for i, r := range rows {
		items[i] = transactions.render(r)
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items, "next_cursor": next}, err)
}

// checkText accepts an empty text; line breaks are fine.
func checkText(text string, longest int) string {
	switch {
	case utf8.RuneCountInString(text) > longest:
		return "Maksimal " + strconv.Itoa(longest) + " karakter."
	case strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }):
		return "Berisi karakter yang tidak didukung."
	}
	return ""
}

// putID copies an id that was sent, in the form the database gives it back.
func putID(target *string, sent *string) {
	if sent == nil {
		return
	}
	*target = *sent
	if id, err := uuid.Parse(*sent); err == nil {
		*target = id.String()
	}
}
