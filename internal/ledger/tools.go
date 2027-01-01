package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"arta-api/internal/ai"
	"arta-api/internal/analysis"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

// tool is something the language model may look up. It reads with the function
// behind the screen that shows the same, and names things instead of giving
// their ids.
type tool struct {
	ai.Tool
	run func(ctx context.Context, s *Service, userID string, in toolInput) (any, error)
}

// toolInput has the arguments of all tools. The model wrote them. There is no
// user among them, and one that is sent anyway goes nowhere.
type toolInput struct {
	On       string `json:"on"`
	From     string `json:"from"`
	To       string `json:"to"`
	Type     string `json:"type"`
	Category string `json:"category"`
	Account  string `json:"account"`
	Text     string `json:"text"`

	PerPeriod   int64    `json:"per_period"`
	Order       []string `json:"order"`
	Income      int64    `json:"new_income"`
	Pause       int      `json:"months_without_income"`
	PriceGrowth *float64 `json:"price_growth_percent"`
	compoundingInput
}

const (
	noArguments = `{"type":"object","properties":{}}`
	onArgument  = `{"type":"object","properties":{"on":{"type":"string",
		"description":"Tanggal YYYY-MM-DD di dalam periode yang ditanyakan. Kosongkan untuk periode berjalan."}}}`
	maxFound = 50
)

func newTool(name, description, parameters string,
	run func(ctx context.Context, s *Service, userID string, in toolInput) (any, error)) tool {
	return tool{ai.Tool{Name: name, Description: description, Parameters: json.RawMessage(parameters)}, run}
}

var tools = []tool{
	newTool("get_overview", "Ringkasan satu periode: pendapatan, total pengeluaran, kebutuhan, keinginan, tabungan, yang belum dialokasikan, "+
		"selisih saldo yang belum tercatat, dan yang dicatat dengan \"Saldo tetap\" (not_in_balance). Gaji yang ditandai untuk periode lain dihitung di periode itu, jadi pakai ini untuk pemasukan satu periode. Untuk periode berjalan juga total uang, total utang, dan posisi bersih saat ini.",
		onArgument, toolOverview),
	newTool("get_account_balances", "Saldo tiap dompet dan sisa tiap utang saat ini, beserta totalnya.", noArguments, toolBalances),
	newTool("get_spending_by_category", "Pengeluaran satu periode per kategori, termasuk biaya admin dan cicilan, "+
		"beserta totalnya, angka periode sebelumnya, dan selisihnya (change, negatif berarti turun). Pakai ini untuk pertanyaan pengeluaran per kategori dalam satu periode.",
		onArgument, toolSpending),
	newTool("search_transactions", "Cari transaksi. count dan totals mencakup semua yang cocok; transactions hanya "+
		strconv.Itoa(maxFound)+" yang terbaru. Pakai totals untuk jumlah, jangan menjumlahkan sendiri. "+
		"Tanggalnya tanggal uang masuk atau keluar. counts_from berarti pemasukan itu baru dihitung mulai tanggal tersebut, dan counted_later adalah jumlahnya di totals; untuk pemasukan satu periode pakai get_overview.",
		`{"type":"object","properties":{
			"from":{"type":"string","description":"Mulai tanggal ini, YYYY-MM-DD"},
			"to":{"type":"string","description":"Sampai dan termasuk tanggal ini, YYYY-MM-DD"},
			"type":{"type":"string","enum":["income","expense","transfer","adjustment"]},
			"category":{"type":"string","description":"Nama kategori, boleh sebagian"},
			"account":{"type":"string","description":"Nama dompet atau utang, boleh sebagian"},
			"text":{"type":"string","description":"Kata di merchant atau catatan"}}}`, toolSearch),
	newTool("get_recurring", "Semua transaksi berulang: tagihan, langganan, cicilan, dan pemasukan rutin, dengan nominal, tanggal dan hari berikutnya, dan yang sudah lewat tanggalnya (overdue). "+
		"remaining adalah jumlah yang masih jatuh tempo sampai akhir periode berjalan. Pakai ini sebelum mengatakan sebuah tagihan atau langganan tidak tercatat.", noArguments, toolRecurring),
	newTool("get_budget_status", "Anggaran periode berjalan: batas, terpakai, sisa, dan status.", noArguments, toolBudgets),
	newTool("get_goals", "Tujuan keuangan: terkumpul, target, persentase, tenggat, dan estimasi setoran per periode.", noArguments, toolGoals),
	newTool("get_health_indicators", "Empat indikator: surplus periode berjalan, dana darurat dalam bulan kebutuhan (emergency), "+
		"kewajiban rutin terhadap pendapatan (obligations), dan kelengkapan catatan (completeness). null berarti belum bisa dihitung.",
		noArguments, func(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
			return s.healthAt(ctx, userID, time.Now())
		}),
	newTool("get_ladder", "Posisi pengguna di 7 Tangga Ternak Uang: tangga saat ini, status dan progres tiap tangga.", noArguments, toolLadder),
	newTool("get_allocation_plan", "Saran ARTA untuk membagi pendapatan satu periode: kebutuhan, keinginan, tabungan, dan rinciannya. "+
		"Ini saran, bukan yang sudah terjadi. plan null berarti pemasukan belum ada, atau biaya hidup sebulan belum diisi di Keluarga dan pekerjaan. "+
		"bill_due berarti tagihan kartu atau paylater periode ini yang belum lunas, dan already_paid yang sudah dibayar. Tanpa bill_due, tagihannya sudah lunas dan jangan disuruh dibayar lagi. move_now.suggested adalah yang bisa dipindahkan sekarang; jangan menyarankan lebih dari itu untuk hari ini.", noArguments, toolAllocation),
	newTool("get_decision_plan", "Bahan untuk menyarankan apa yang didahulukan, ditunda, dilepas, atau dikurangi: pemasukan, total uang, semua tujuan yang ingin dicapai atau dibeli, untuk apa (purpose) dan yang dipakai sekarang (has_now) bila diisi, "+
		"beserta harganya dibanding pemasukan sebulan (times_monthly_income), perkiraan kapan tercapai (plan), kebiasaan belanja (spending), cerita pengguna tentang penghasilannya ke depan (income_note), dan berapa bulan uangnya cukup bila pemasukan berhenti. "+
		"plan_this_period adalah pembagian di rencana alokasi. Tagihan di sana (bill_due) dibayar lebih dulu, sebelum cadangan dan semua wants. "+
		"plan berisi tiga kemungkinan, yaitu lebih berat (if_harder), seperti sekarang (if_as_now), dan lebih baik (if_better). when_saving_only_for_this berlaku bila setorannya hanya untuk satu hal itu. "+
		"when_after_all_above_it ada bila order diisi, dan sudah termasuk menunggu semua yang di atasnya.",
		`{"type":"object","properties":{
			"per_period":{"type":"integer","description":"Rupiah yang bisa disisihkan per bulan, hanya bila pengguna menyebutnya"},
			"order":{"type":"array","items":{"type":"string"},"description":"Nama dari wants, yang didahulukan lebih dulu. Yang tidak disebut menyusul di belakang."},
			"new_income":{"type":"integer","description":"Pemasukan per bulan yang diandaikan, hanya bila pengguna menyebutnya, misalnya gaji di pekerjaan baru"},
			"months_without_income":{"type":"integer","description":"Lama tanpa pemasukan yang diandaikan, 0 sampai 36 bulan, misalnya bila kontrak habis"},
			"price_growth_percent":{"type":"number","description":"Kenaikan harga per tahun yang diandaikan, 0 sampai 50. Bawaannya 3"}}}`, toolDecisions),
	newTool("simulate_compounding", "Simulasi compounding. Yang tidak diisi memakai data pengguna atau asumsi bawaan; "+
		"scenario menyebut yang dipakai. Hasilnya simulasi, bukan janji.",
		`{"type":"object","properties":{
			"initial":{"type":"integer","description":"Setoran awal, rupiah"},
			"monthly":{"type":"integer","description":"Setoran per bulan, rupiah"},
			"return_percent":{"type":"number","description":"Imbal hasil per tahun, 0 sampai 30"},
			"years":{"type":"integer","description":"1 sampai 40"},
			"inflation_percent":{"type":"number","description":"Inflasi per tahun, 0 sampai 20"}}}`,
		func(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
			return s.simulate(ctx, userID, in.compoundingInput)
		}),
}

// Tools describes what RunTool can look up.
func Tools() []ai.Tool {
	out := make([]ai.Tool, len(tools))
	for i, t := range tools {
		out[i] = t.Tool
	}
	return out
}

// RunTool looks something up for the user of the session. What the model did
// wrong is in the answer, so that it can try again; an error means that ARTA
// itself failed.
func (s *Service) RunTool(ctx context.Context, userID, name, arguments string) (string, error) {
	i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == name })
	if i < 0 {
		return problem("Tool ini tidak ada."), nil
	}
	var in toolInput
	if json.Unmarshal([]byte(arguments), &in) != nil {
		return problem("Argumennya tidak bisa dibaca."), nil
	}
	if unknown := unknownArguments(tools[i], arguments); unknown != "" {
		return problem(unknown), nil
	}
	out, err := tools[i].run(ctx, s, userID, in)
	var refused *httpx.Error
	if errors.As(err, &refused) {
		message := refused.Message
		for field, why := range refused.Fields {
			message += " " + field + ": " + why
		}
		return problem(message), nil
	}
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(out)
	return string(raw), err
}

// unknownArguments says which arguments a tool does not have. Leaving out a
// filter in silence would give the model a total of something else.
func unknownArguments(t tool, arguments string) string {
	var known struct {
		Properties map[string]any `json:"properties"`
	}
	given := map[string]any{}
	_ = json.Unmarshal(t.Parameters, &known)
	_ = json.Unmarshal([]byte(arguments), &given)
	delete(given, "user_id") // never read, and no filter
	var wrong []string
	for name := range given {
		if known.Properties[name] == nil {
			wrong = append(wrong, name)
		}
	}
	if len(wrong) == 0 {
		return ""
	}
	slices.Sort(wrong)
	valid := slices.Sorted(maps.Keys(known.Properties))
	return "Argumen tidak dikenal: " + strings.Join(wrong, ", ") + ". Yang ada: " + strings.Join(valid, ", ") + "."
}

func problem(message string) string {
	raw, _ := json.Marshal(map[string]string{"error": message})
	return string(raw)
}

// Today returns the date where the user lives, and the period it is in.
func (s *Service) Today(ctx context.Context, userID string) (time.Time, period.Period, error) {
	p, today, _, err := periodAt(ctx, s.db, userID, time.Now())
	return today, p, err
}

// moment is noon of a day where the user lives, or now without a day.
func (s *Service) moment(ctx context.Context, userID, day string) (at time.Time, running bool, err error) {
	now := time.Now()
	if day == "" {
		return now, true, nil
	}
	current, today, zone, err := periodAt(ctx, s.db, userID, now)
	if err != nil {
		return now, false, err
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return now, false, err
	}
	date, err := time.ParseInLocation(time.DateOnly, day, loc)
	if err != nil {
		return now, false, httpx.Invalid(map[string]string{"on": "Tulis tanggal seperti 2026-12-24."})
	}
	at = date.Add(12 * time.Hour)
	switch asked := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC); {
	case !asked.Before(current.Start) && !asked.After(current.End):
		return now, true, nil
	case asked.After(today):
		return now, false, httpx.Invalid(map[string]string{"on": "Periode itu belum dimulai."})
	}
	return at, false, nil
}

func toolOverview(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
	at, running, err := s.moment(ctx, userID, in.On)
	if err != nil {
		return nil, err
	}
	o, err := s.overviewAt(ctx, userID, at)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"period": o.Period, "still_running": running, "summary": o.Summary, "unrecorded": o.Unrecorded,
		"total_spent": o.Summary.Needs.Amount + o.Summary.Wants.Amount}
	// It counts in the summary but not in the wallets, which explains a surplus
	// that nobody can find.
	var income, spent int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT coalesce(sum(amount) FILTER (WHERE type = 'income'), 0)::bigint, coalesce(sum(amount + fee) FILTER (WHERE type = 'expense'), 0)::bigint
		FROM transactions WHERE user_id = $1 AND deleted_at IS NULL AND skip_balance
			AND `+countedDay+` BETWEEN $3 AND $4`,
		userID, o.zone, o.Period.Start.Format(time.DateOnly), o.Period.End.Format(time.DateOnly)).Scan(&income, &spent); err != nil {
		return nil, err
	}
	if income > 0 || spent > 0 {
		out["not_in_balance"] = map[string]int64{"income": income, "expense": spent}
	}
	if running {
		out["total_money"], out["total_debt"], out["net"] = o.TotalMoney, o.TotalDebt, o.Net
	}
	return out, nil
}

// The same words as in the app.
var roleNames = map[string]string{
	analysis.RoleDaily: "Harian", analysis.RoleBuffer: "Cadangan", analysis.RoleEmergency: "Dana darurat",
	analysis.RoleGoal: "Tabungan tujuan", analysis.RoleInvestment: "Investasi", analysis.RoleDebt: "Utang",
}

func toolBalances(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	type wallet struct {
		Name    string `json:"name"`
		Purpose string `json:"purpose"`
		Balance *int64 `json:"balance,omitempty"`
		Owed    *int64 `json:"owed,omitempty"`
	}
	list := []wallet{}
	var o *overview
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		if o, err = s.overviewIn(ctx, tx, userID, time.Now()); err != nil {
			return err
		}
		rows, err := accounts.query(ctx, tx, "AND archived_at IS NULL ORDER BY sort_order, created_at, id", userID)
		for _, r := range rows {
			w := wallet{Name: r.Fields.Name, Purpose: roleNames[r.Fields.Role]}
			if amount := r.Fields.balance(); r.Fields.isDebt() {
				owed := r.Fields.owed()
				w.Owed = &owed
			} else {
				w.Balance = &amount
			}
			list = append(list, w)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"accounts": list, "total_money": o.TotalMoney, "total_debt": o.TotalDebt, "net": o.Net}, nil
}

func toolSpending(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
	at, running, err := s.moment(ctx, userID, in.On)
	if err != nil {
		return nil, err
	}
	b, err := s.benchmarkAt(ctx, userID, at)
	if err != nil {
		return nil, err
	}
	names, err := namesOf(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	type piece struct {
		Name     string `json:"name"`
		Bucket   string `json:"bucket"` // "needs" or "wants"
		Amount   int64  `json:"amount"`
		Percent  *int   `json:"percent_of_income"`
		Previous *int64 `json:"previous_period"`
		Change   *int64 `json:"change"` // more than in the previous period, or less when negative
	}
	list := make([]piece, len(b.Breakdown))
	for i, p := range b.Breakdown {
		name := map[string]string{"fee": "Biaya admin", "debt": "Cicilan utang yang dihitung sebagai kebutuhan"}[p.Kind]
		if p.CategoryID != nil {
			name = names[*p.CategoryID]
		}
		list[i] = piece{name, p.Bucket, p.Amount, p.Percent, p.Previous, nil}
		if p.Previous != nil {
			change := p.Amount - *p.Previous
			list[i].Change = &change
		}
	}
	total := b.Summary.Needs.Amount + b.Summary.Wants.Amount
	out := map[string]any{"period": b.Period, "still_running": running, "categories": list,
		"total": total, "previous_total": nil, "total_change": nil}
	if b.Previous != nil {
		previous := b.Previous.Summary.Needs.Amount + b.Previous.Summary.Wants.Amount
		out["previous_total"], out["total_change"] = previous, total-previous
	}
	return out, nil
}

// namesOf looks up what the wallets, categories and goals of a user are called.
func namesOf(ctx context.Context, q querier, userID string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := q.QueryContext(ctx, `
		SELECT id::text, name FROM accounts WHERE user_id = $1
		UNION ALL SELECT id::text, name FROM categories WHERE user_id = $1
		UNION ALL SELECT id::text, name FROM goals WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// called finds the rows that wanted names: those called exactly that, or else
// those with it in their name. Two categories can share a name, one for income
// and one for spending.
func called[In any, F comparable](ctx context.Context, q querier, t table[In, F], userID, field, wanted string, name func(F) string) ([]string, error) {
	rows, err := t.query(ctx, q, "ORDER BY sort_order, id", userID)
	if err != nil {
		return nil, err
	}
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	var exact, partly, all []string
	for _, r := range rows {
		n := strings.ToLower(name(r.Fields))
		if n == wanted {
			exact = append(exact, r.ID)
		}
		if strings.Contains(n, wanted) {
			partly = append(partly, r.ID)
		}
		all = append(all, name(r.Fields))
	}
	if exact != nil {
		return exact, nil
	}
	if partly == nil {
		return nil, httpx.Invalid(map[string]string{field: "Tidak ditemukan. Yang ada: " + strings.Join(all, ", ") + "."})
	}
	return partly, nil
}

func toolSearch(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
	type total struct {
		Type   string `json:"type"`
		Count  int    `json:"count"`
		Amount int64  `json:"amount"`
		Fee    int64  `json:"fee"`
		Later  int64  `json:"counted_later,omitempty"`
	}
	type found struct {
		Date     string `json:"date"`
		Day      string `json:"day"`
		Type     string `json:"type"`
		Amount   int64  `json:"amount"`
		Fee      int64  `json:"fee,omitempty"`
		Category string `json:"category,omitempty"`
		Account  string `json:"account"`
		To       string `json:"to_account,omitempty"`
		Merchant string `json:"merchant,omitempty"`
		Note     string `json:"note,omitempty"`
		Skips    bool   `json:"not_in_balance,omitempty"`
		Counts   string `json:"counts_from,omitempty"`
	}
	if in.Type != "" && !slices.Contains([]string{"income", "expense", "transfer", adjustment}, in.Type) {
		return nil, httpx.Invalid(map[string]string{"type": "Pakai income, expense, transfer, atau adjustment."})
	}
	count, totals, list := 0, []total{}, []found{}
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		f := filter{from: in.From, to: in.To, kind: in.Type, text: in.Text}
		if in.Category != "" {
			if f.categories, err = called(ctx, tx, categories, userID, "category", in.Category, func(c category) string { return c.Name }); err != nil {
				return err
			}
		}
		if in.Account != "" {
			if f.accounts, err = called(ctx, tx, accounts, userID, "account", in.Account, func(a account) string { return a.Name }); err != nil {
				return err
			}
		}
		where, args, invalid := f.where(userID)
		if len(invalid) > 0 {
			return httpx.Invalid(invalid)
		}

		sums, err := tx.QueryContext(ctx, `SELECT type, count(*), sum(amount)::bigint, sum(fee)::bigint,
				coalesce(sum(amount) FILTER (WHERE counts_on IS NOT NULL), 0)::bigint
			FROM transactions WHERE user_id = $1 `+where+` GROUP BY type ORDER BY type`, args...)
		if err != nil {
			return err
		}
		defer func() { _ = sums.Close() }()
		for sums.Next() {
			var t total
			if err := sums.Scan(&t.Type, &t.Count, &t.Amount, &t.Fee, &t.Later); err != nil {
				return err
			}
			count += t.Count
			totals = append(totals, t)
		}
		if err := sums.Err(); err != nil {
			return err
		}

		names, err := namesOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		_, _, zone, err := periodAt(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		rows, err := transactions.query(ctx, tx, where+newestFirst+strconv.Itoa(maxFound), args...)
		if err != nil {
			return err
		}
		for _, r := range rows {
			t := r.Fields
			at, err := time.Parse(time.RFC3339, t.OccurredAt)
			if err != nil {
				return err
			}
			day, err := period.DateIn(at, zone)
			if err != nil {
				return err
			}
			list = append(list, found{day.Format(time.DateOnly), period.Weekday(day), t.Type, t.Amount, t.Fee, names[t.CategoryID],
				names[t.AccountID], names[t.ToAccountID], t.Merchant, t.Note, t.SkipBalance, t.CountsOn})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"count": count, "totals": totals, "transactions": list}, nil
}

func toolRecurring(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	type item struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Amount  int64  `json:"amount"`
		Fee     int64  `json:"fee,omitempty"`
		Account string `json:"account"`
		To      string `json:"to_account,omitempty"`
		Unit    string `json:"unit"`
		Every   int    `json:"every"`
		Next    string `json:"next_due"`
		Day     string `json:"day"`
		Today   bool   `json:"due_today,omitempty"`
		Overdue bool   `json:"overdue,omitempty"`
	}
	list, remaining := []item{}, map[string]int64{"income": 0, "expense": 0, "transfer": 0}
	var p period.Period
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		var today time.Time
		var err error
		if p, today, _, err = periodAt(ctx, tx, userID, time.Now()); err != nil {
			return err
		}
		names, err := namesOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		rows, err := recurrings.query(ctx, tx, "AND deleted_at IS NULL ORDER BY next_due, created_at, id", userID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			f := r.Fields
			due, err := time.Parse(time.DateOnly, f.NextDue)
			if err != nil {
				return err
			}
			list = append(list, item{recurringName(f.Merchant, f.Note, names[f.CategoryID], names[f.ToAccountID]), f.Type, f.Amount, f.Fee,
				names[f.AccountID], names[f.ToAccountID], f.Unit, f.Every, f.NextDue, period.Weekday(due), due.Equal(today), due.Before(today)})
			for ; !due.After(p.End); due = period.Next(due, f.Unit, f.Every, f.AnchorDay) {
				remaining[f.Type] += f.Amount + f.Fee
			}
		}
		return nil
	})
	return map[string]any{"period": p, "recurring": list, "remaining": remaining}, err
}

func toolBudgets(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	type status struct {
		Name   string `json:"name"`
		Amount int64  `json:"amount"`
		budgetFigures
		ID string `json:"budget_id,omitempty"` // hides the one of budgetFigures
	}
	list := []status{}
	var p period.Period
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		o, err := s.overviewIn(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		p = o.Period
		names, err := namesOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		for _, f := range o.Budgets {
			name := "Semua pengeluaran"
			var categoryID sql.NullString
			var amount int64
			if err := tx.QueryRowContext(ctx, `SELECT category_id::text, amount FROM budgets WHERE user_id = $1 AND id = $2`,
				userID, f.BudgetID).Scan(&categoryID, &amount); err != nil {
				return err
			}
			if categoryID.Valid {
				name = names[categoryID.String]
			}
			list = append(list, status{Name: name, Amount: amount, budgetFigures: f})
		}
		return nil
	})
	return map[string]any{"period": p, "budgets": list}, err
}

func toolGoals(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	o, err := s.overviewAt(ctx, userID, time.Now())
	if err != nil {
		return nil, err
	}
	type status struct {
		Name     string `json:"name"`
		Status   string `json:"status"`
		Priority int    `json:"priority"` // 1 comes first
		Deadline any    `json:"deadline"`
		Purpose  string `json:"purpose,omitempty"`
		Current  string `json:"has_now,omitempty"`
		analysis.Progress
	}
	list := make([]status, len(o.Goals))
	for i, g := range o.Goals {
		list[i] = status{g.fields.Name, g.fields.Status, g.fields.Priority, orNull(g.fields.Deadline), g.fields.Purpose, g.fields.Current, g.Progress}
	}
	return map[string]any{"goals": list}, nil
}

// The names are those of the source (docs/02-domain-rules.md).
var stepNames = [...]string{"Pegang setidaknya Rp10 juta sebagai aset likuid", "Lunasi semua utang kecil, kecuali KPR",
	"Dana darurat 3 sampai 6 kali", "Investasikan minimal 20% pendapatan", "Siapkan dana pendidikan anak",
	"Lunasi KPR secepat mungkin", "Kekayaan abadi dan berbagi"}

func toolLadder(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	l, err := s.ladderAt(ctx, userID, time.Now())
	if err != nil {
		return nil, err
	}
	type step struct {
		Number   int                    `json:"number"`
		Name     string                 `json:"name"`
		Status   string                 `json:"status"`
		Progress *analysis.StepProgress `json:"progress"`
	}
	list := make([]step, len(l.Steps))
	for i, st := range l.Steps {
		status := "belum bisa dinilai"
		switch {
		case !st.Applicable:
			status = "tidak berlaku"
		case st.Met != nil && *st.Met:
			status = "terpenuhi"
		case st.Met != nil:
			status = "belum terpenuhi"
		}
		list[i] = step{st.Number, stepNames[i], status, st.Progress}
	}
	return map[string]any{"current_step": l.CurrentStep, "steps": list, "emergency_target": l.Emergency, "source": l.Attribution}, nil
}

func toolAllocation(ctx context.Context, s *Service, userID string, _ toolInput) (any, error) {
	return planOf(ctx, s, userID)
}

// planOf is the plan of the running period with names instead of ids.
func planOf(ctx context.Context, s *Service, userID string) (map[string]any, error) {
	a, err := s.allocationAt(ctx, userID, time.Now())
	if err != nil {
		return nil, err
	}
	names, err := namesOf(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"period": a.Period, "recorded_so_far": a.Summary, "plan": nil}
	if a.Plan == nil {
		return out, nil
	}
	type line struct {
		From   string `json:"from"` // "savings" or "wants"
		For    string `json:"for"`
		Reason string `json:"reason"`
		Amount int64  `json:"amount"`
		Needed int64  `json:"needed"`
		Bill   bool   `json:"bill_due,omitempty"`
		Paid   int64  `json:"already_paid,omitempty"`
	}
	list := make([]line, len(a.Plan.Rows))
	for i, r := range a.Plan.Rows {
		name := map[string]string{"buffer": "Dompet cadangan", "emergency": "Dana darurat", "investment": "Investasi", "free": "Sisa"}[r.Kind]
		if r.AccountID != nil {
			name = "Bayar " + names[*r.AccountID]
		}
		if r.GoalID != nil {
			name = "Tujuan " + names[*r.GoalID]
		}
		list[i] = line{r.From, name, r.Reason, r.Amount, r.Needed, r.Bill && r.Paid < r.Needed, r.Paid}
	}
	out["plan"] = map[string]any{"income_estimate": a.Plan.Income, "needs": a.Plan.Needs, "wants": a.Plan.Wants, "savings": a.Plan.Savings,
		"needs_short": a.Plan.NeedsShort, "installments_short": a.Plan.InstallmentsShort, "rows": list, "move_now": a.Plan.Now}
	return out, nil
}
