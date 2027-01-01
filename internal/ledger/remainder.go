package ledger

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"arta-api/internal/ai"
	"arta-api/internal/analysis"
	"arta-api/internal/period"
)

const (
	// RemainderTool is what the model calls to add up what the user says.
	RemainderTool = "calculate_money_left"
	maxCosts      = 20
)

// Remainder describes the tool that works out what is left of the money. The
// amounts come from the user; the model may not make them up (docs/02-domain-rules.md).
var Remainder = ai.Tool{Name: RemainderTool, Description: "Hitung sisa uang sampai akhir periode, lengkap dengan rinciannya. Pakai untuk \"sisa berapa\", \"cukup tidak\", " +
	"gambaran atau rencana satu bulan, dan setiap kali pengguna menyebut biaya yang perlu dijumlahkan atau dikurangkan. " +
	"Uang harian, tagihan, utang yang jatuh tempo, transaksi berulang, dan biaya hidup sudah dihitung dari catatan, jadi tanpa costs pun ada hasilnya. " +
	"costs hanya untuk biaya yang disebut pengguna di percakapan ini, termasuk di pesan sebelumnya: kirim semuanya lagi setiap kali. " +
	"left adalah sisanya dan short kekurangannya. minus adalah rinciannya. mentioned adalah jumlah yang disebut pengguna. Yang ada di already_recorded sudah tercatat, jadi tidak dikurangkan lagi.",
	Parameters: json.RawMessage(`{"type":"object","properties":{
		"period":{"type":"string","enum":["this","next"],"description":"this untuk periode berjalan, next bila yang ditanyakan periode sesudahnya, misalnya bulan depan"},
		"costs":{"type":"array","maxItems":20,"items":{"type":"object","required":["name","amount","per"],"properties":{
			"name":{"type":"string","description":"Nama biayanya, dengan kata pengguna"},
			"amount":{"type":"integer","description":"Rupiah penuh untuk satu kali, persis seperti yang ditulis pengguna. Jangan dikalikan atau dijumlahkan"},
			"times":{"type":"integer","description":"Berapa kali tiap per, misalnya 3 untuk tiga kali seminggu. Bawaannya 1"},
			"per":{"type":"string","enum":["once","day","week","month"]},
			"living":{"type":"boolean","description":"true untuk kebutuhan harian seperti makan dan bensin, karena itu bagian dari biaya hidup"}}}},
		"living_is_all":{"type":"boolean","description":"true hanya bila pengguna mengatakan kebutuhan harian yang disebutnya sudah semuanya"},
		"extra_income":{"type":"array","maxItems":20,"items":{"type":"object","required":["name","amount"],"properties":{
			"name":{"type":"string"},"amount":{"type":"integer"}}},"description":"Uang tambahan yang diandaikan pengguna dan belum tercatat"},
		"use_savings":{"type":"boolean","description":"true hanya bila pengguna mau memakai dompet tabungan, cadangan, atau dana darurat juga"},
		"leave_out":{"type":"array","items":{"type":"string"},"description":"Nama di minus yang tidak jadi dibayar dari uang ini menurut pengguna"}}}`)}

type said struct {
	Name   string
	Amount float64
	Times  int
	Per    string
	Living bool
}

type remainderInput struct {
	Period   string
	Costs    []said
	All      bool     `json:"living_is_all"`
	Extra    []said   `json:"extra_income"`
	Savings  bool     `json:"use_savings"`
	LeaveOut []string `json:"leave_out"`
}

// leftLine is something that the money goes to.
type leftLine struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	From   string `json:"from"`
	Date   string `json:"date,omitempty"` // of the first time, when it has one
	Day    string `json:"day,omitempty"`
	Times  int    `json:"times,omitempty"`

	known string // the name to recognize it by when the user mentions it
	taken bool   // already replaced by what the user said
}

const (
	fromRecords  = "catatan"
	fromUser     = "disebut pengguna"
	fromEstimate = "perkiraan dari catatan atau biaya hidup yang diisi"
)

// rule is a recurring cost that the daily money pays for.
type rule struct {
	name, known  string
	amount       int64
	need         bool
	due          []time.Time // up to the end of the period that is asked about
	doneInPeriod bool
}

// situation is all that the sum depends on besides what the user says.
type situation struct {
	current, target period.Period
	today           time.Time
	daily, ahead    int64
	needs           *int64 // of a whole period, null when unknown
	recorded        int64  // needs of the running period so far
	confirmed       int64  // the part of recorded that recurring transactions made
	debts           []leftLine
	settled         []leftLine // debts that were paid in this period
	rules           []rule
	savings         int64
	notDue          []named
	income          int64 // that is expected and not there yet
}

type named struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

type remainder struct {
	Period    period.Period `json:"period"`
	Days      int           `json:"days"` // from today up to its end
	Money     int64         `json:"money_now"`
	Savings   int64         `json:"savings_added,omitempty"`
	Extra     []named       `json:"extra_income,omitempty"`
	Minus     []leftLine    `json:"minus"`
	Total     int64         `json:"total_minus"`
	Left      int64         `json:"left"`
	Short     int64         `json:"short"`
	PerDay    *int64        `json:"left_per_day,omitempty"`
	Mentioned *mentioned    `json:"mentioned,omitempty"`
	Recorded  []string      `json:"already_recorded,omitempty"`
	LeftOut   []string      `json:"left_out,omitempty"`
	Kept      int64         `json:"savings_not_counted,omitempty"`
	NotDue    []named       `json:"debt_not_due_yet,omitempty"`
	Income    int64         `json:"income_not_arrived_yet,omitempty"`
	With      *int64        `json:"left_if_income_arrives,omitempty"`
	Missing   string        `json:"missing,omitempty"`
}

// mentioned adds up the costs of the user alone.
type mentioned struct {
	Total  int64  `json:"total"`
	Living int64  `json:"living_total,omitempty"`
	Note   string `json:"note,omitempty"`
}

// sameThing tells whether two names are about one thing: "kuota" and "Kuota HP".
func sameThing(a, b string) bool { return alike(wordsOf(a), wordsOf(b)) }

func share(amount int64, days, of int) int64 {
	return (amount*int64(days) + int64(of)/2) / int64(of)
}

// remain does the sum. Nothing is subtracted twice: what the user calls by the
// name of a bill or a recurring transaction takes its place, and the daily
// needs they name are part of the living cost.
func remain(s situation, in remainderInput) remainder {
	next := s.target.Start.After(s.current.Start)
	days := int(s.target.End.Sub(s.today).Hours()/24) + 1
	span := days
	if next {
		span = s.target.Days()
	}
	out := remainder{Period: s.target, Days: days, Money: s.daily, Minus: []leftLine{}, NotDue: s.notDue}

	lines := slices.Clone(s.debts)
	if s.ahead > 0 && !next {
		lines = append(lines, leftLine{Name: "Pemasukan yang sudah masuk untuk periode berikutnya", Amount: s.ahead, From: fromRecords})
	}
	var dueNow, dueNext int64 // of the needs, by period
	for _, r := range s.rules {
		if len(r.due) == 0 {
			continue
		}
		for _, day := range r.due {
			if !r.need || day.Before(s.current.Start) {
				continue
			}
			if day.After(s.current.End) {
				dueNext += r.amount
			} else {
				dueNow += r.amount
			}
		}
		line := leftLine{Name: r.name, Amount: r.amount * int64(len(r.due)), From: fromRecords,
			Date: r.due[0].Format(time.DateOnly), Day: period.Weekday(r.due[0]), known: r.known}
		if len(r.due) > 1 {
			line.Times = len(r.due)
		}
		lines = append(lines, line)
	}

	// What the user says, each for the time that is asked about.
	var monthly, living int64
	var said, daily []leftLine // daily: the needs of every day
	sum := mentioned{}
	for _, c := range in.Costs {
		each := int64(c.Amount) * int64(max(1, c.Times))
		amount := each
		switch c.Per {
		case "day":
			amount = each * int64(span)
		case "week":
			amount = share(each, span, 7)
		}
		sum.Total += amount
		i := slices.IndexFunc(lines, func(l leftLine) bool { return !l.taken && l.known != "" && sameThing(l.known, c.Name) })
		if i >= 0 {
			lines[i] = leftLine{Name: lines[i].Name, Amount: amount, From: fromUser, Date: lines[i].Date, Day: lines[i].Day, known: lines[i].known, taken: true}
			continue
		}
		done := slices.ContainsFunc(s.rules, func(r rule) bool { return r.doneInPeriod && len(r.due) == 0 && sameThing(r.known, c.Name) }) ||
			slices.ContainsFunc(s.settled, func(l leftLine) bool { return sameThing(l.known, c.Name) && l.Amount >= amount })
		switch {
		case done && !next:
			out.Recorded = append(out.Recorded, c.Name)
		case c.Living:
			if c.Per == "month" {
				monthly += amount
			} else {
				living += amount
			}
			sum.Living += amount
			daily = append(daily, leftLine{Name: c.Name, Amount: amount, From: fromUser})
		default:
			said = append(said, leftLine{Name: c.Name, Amount: amount, From: fromUser})
		}
	}

	// The needs of every day: what is left of them in this period, and all of
	// them in the next.
	named := monthly + living
	hasNamed := named > 0
	if !next {
		// Part of the month is over, and recorded.
		living += max(0, monthly-max(0, s.recorded-s.confirmed))
	} else {
		living = named
	}
	amount, from := living, fromUser
	if s.needs != nil {
		now, later := max(0, max(0, *s.needs-s.recorded)-dueNow), max(0, *s.needs-dueNext)
		estimate := now
		if next {
			estimate = later
		}
		if !hasNamed || !in.All && estimate > living {
			amount, from = estimate, fromEstimate
			if hasNamed {
				sum.Note = "Kebutuhan harian yang disebut sudah termasuk di kebutuhan hidup lainnya, yang lebih besar."
			}
		}
		if next && now > 0 {
			lines = append(lines, leftLine{Name: "Kebutuhan hidup sampai akhir periode ini", Amount: now, From: fromEstimate})
		}
	} else if next && hasNamed {
		if now := share(living, int(s.current.End.Sub(s.today).Hours()/24)+1, span); now > 0 {
			lines = append(lines, leftLine{Name: "Kebutuhan hidup sampai akhir periode ini", Amount: now, From: fromUser})
		}
	}
	switch {
	case from == fromUser && amount == sum.Living:
		lines = append(lines, daily...)
	case from == fromUser && amount > 0: // what is left of them
		var names []string
		for _, l := range daily {
			names = append(names, l.Name)
		}
		lines = append(lines, leftLine{Name: "Sisa kebutuhan harian, yaitu " + strings.Join(names, ", "), Amount: amount, From: from})
	case amount > 0:
		lines = append(lines, leftLine{Name: "Kebutuhan hidup lainnya", Amount: amount, From: from})
	}
	if s.needs == nil && !hasNamed {
		out.Missing = "Biaya hidup sebulan belum diketahui, jadi makan, transportasi, dan kebutuhan harian lain belum dikurangkan."
	}
	lines = append(lines, said...)

	for _, l := range lines {
		if slices.ContainsFunc(in.LeaveOut, func(name string) bool { return sameThing(name, cmp.Or(l.known, l.Name)) }) {
			out.LeftOut = append(out.LeftOut, l.Name)
			continue
		}
		if l.Amount > 0 {
			out.Minus = append(out.Minus, l)
			out.Total += l.Amount
		}
	}
	left := s.daily - out.Total
	for _, c := range in.Extra {
		out.Extra = append(out.Extra, namedOf(c))
		left += int64(c.Amount)
	}
	if in.Savings {
		out.Savings = s.savings
		left += s.savings
	} else {
		out.Kept = s.savings
	}
	out.Left, out.Short = max(0, left), max(0, -left)
	if out.Left > 0 {
		each := out.Left / int64(days)
		out.PerDay = &each
	}
	if s.income > 0 {
		with := left + s.income
		out.Income, out.With = s.income, &with
	}
	if len(in.Costs) > 0 {
		out.Mentioned = &sum
	}
	return out
}

func namedOf(c said) named { return named{c.Name, int64(c.Amount)} }

// MoneyLeft runs the tool. known tells whether an amount is from the user or
// from their records: the model does not get to choose one itself.
func (s *Service) MoneyLeft(ctx context.Context, userID, arguments string, known func(int64) bool) (string, error) {
	return s.moneyLeftAt(ctx, userID, arguments, known, time.Now())
}

func (s *Service) moneyLeftAt(ctx context.Context, userID, arguments string, known func(int64) bool, now time.Time) (string, error) {
	var in remainderInput
	if json.Unmarshal([]byte(arguments), &in) != nil {
		return problem("Argumennya tidak bisa dibaca."), nil
	}
	if unknown := unknownArguments(tool{Tool: Remainder}, arguments); unknown != "" {
		return problem(unknown), nil
	}
	if wrong := in.check(known); wrong != "" {
		return problem(wrong), nil
	}
	var at *situation
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		at, err = situationAt(ctx, tx, userID, in.Period == "next", now)
		return err
	})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(remain(*at, in))
	return string(raw), err
}

var amountInName = regexp.MustCompile(`\d[.,]?\d{2}`)

func (in *remainderInput) check(known func(int64) bool) string {
	if in.Period != "" && in.Period != "this" && in.Period != "next" {
		return "Isi period dengan this atau next."
	}
	if len(in.Costs) > maxCosts || len(in.Extra) > maxCosts {
		return fmt.Sprintf("Paling banyak %d biaya.", maxCosts)
	}
	var strange []string
	for _, list := range [][]said{in.Costs, in.Extra} {
		for i := range list {
			c := &list[i]
			amount := int64(c.Amount)
			c.Name = tidy(c.Name, 80)
			switch {
			case len(wordsOf(c.Name)) == 0 || amountInName.MatchString(c.Name):
				// What is in a result counts as a figure with a source.
				return "Isi name untuk setiap biaya, tanpa nominal."
			case amount <= 0 || amount >= maxAmount/1000 || float64(amount) != c.Amount:
				return "Isi amount " + c.Name + " dengan rupiah bulat di atas nol."
			case c.Times < 0 || c.Times > 100:
				return "Isi times 1 sampai 100."
			case c.Per != "" && !slices.Contains([]string{"once", "day", "week", "month"}, c.Per):
				return "Isi per dengan once, day, week, atau month."
			case !known(amount):
				strange = append(strange, c.Name)
			}
		}
	}
	if len(strange) > 0 {
		return "Nominal untuk ini tidak ditulis pengguna: " + strings.Join(strange, ", ") +
			". Salin nominalnya persis dari pesan pengguna tanpa dijumlahkan atau dikalikan, atau tanyakan."
	}
	return ""
}

// situationAt reads the same numbers as the plan of the running period.
func situationAt(ctx context.Context, tx *sql.Tx, userID string, next bool, now time.Time) (*situation, error) {
	m, err := meansAt(ctx, tx, userID, now)
	if err != nil {
		return nil, err
	}
	s := &situation{current: m.period, target: m.period, today: m.today, daily: m.daily, ahead: m.ahead, recorded: m.Now.Needs.Amount}
	if next {
		s.target = period.Containing(m.period.End.AddDate(0, 0, 1), m.period.Start.Day())
	}
	if m.Needs != nil {
		s.needs = &m.Needs.Amount
	}
	if m.Income.Basis == "average" {
		s.income = m.Income.Amount - m.Income.Recorded
	}
	if next && m.ahead == 0 {
		s.income += m.Income.Amount
	}
	debts := map[string]analysis.Debt{}
	for _, d := range m.Debts {
		debts[d.ID] = d
	}
	for _, w := range m.wallets {
		a := w.Fields
		switch a.Role {
		case analysis.RoleBuffer, analysis.RoleEmergency, analysis.RoleGoal:
			s.savings += max(0, a.balance())
		}
		if !a.isDebt() {
			continue
		}
		d, planned := debts[w.ID]
		due := a.owed()
		if planned { // not a card that is always paid in full
			bill := slices.Contains(billed, a.DebtType) && d.Installment == 0 && !a.CountsAsNeed
			switch {
			case !bill:
				due = 0
			case !next:
				due = min(due, d.Bill-min(d.Paid, d.Bill))
			}
			if d.Bill > 0 && d.Paid >= d.Bill {
				s.settled = append(s.settled, leftLine{Name: a.Name, Amount: d.Bill, known: a.Name})
			}
		}
		if due > 0 {
			s.debts = append(s.debts, leftLine{Name: "Bayar " + a.Name, Amount: due, From: fromRecords, known: a.Name})
		}
		if rest := a.owed() - due; rest > 0 {
			s.notDue = append(s.notDue, named{a.Name, rest})
		}
	}
	if s.rules, s.confirmed, err = rulesFor(ctx, tx, userID, m, s.target.End); err != nil {
		return nil, err
	}
	return s, nil
}

// rulesFor lists what comes back and has to be paid up to last, and how much of
// the needs of the running period such transactions already made.
func rulesFor(ctx context.Context, q querier, userID string, m *means, last time.Time) (out []rule, confirmed int64, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.amount + r.fee, r.merchant, r.note, coalesce(c.name, ''), coalesce(c.bucket, ''), coalesce(a.name, ''), coalesce(a.counts_as_need, false),
			r.unit, r.every, r.anchor_day, r.next_due,
			coalesce((SELECT sum(t.amount + t.fee) FROM transactions t WHERE t.user_id = r.user_id AND t.recurring_id = r.id AND t.deleted_at IS NULL
				AND (t.occurred_at AT TIME ZONE $2)::date BETWEEN $3 AND $4), 0)::bigint
		FROM recurring r
		LEFT JOIN categories c ON c.user_id = r.user_id AND c.id = r.category_id
		LEFT JOIN accounts a ON a.user_id = r.user_id AND a.id = r.to_account_id
		WHERE r.user_id = $1 AND r.deleted_at IS NULL
			AND (r.type = 'expense' OR (a.kind = 'debt' AND NOT a.paid_in_full))
		ORDER BY r.next_due, r.created_at, r.id`,
		userID, m.zone, m.period.Start.Format(time.DateOnly), m.period.End.Format(time.DateOnly))
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var merchant, note, kind, bucket, debt, unit string
		var every, anchor int
		var asNeed bool
		var due time.Time
		var made int64
		var r rule
		if err := rows.Scan(&r.amount, &merchant, &note, &kind, &bucket, &debt, &asNeed, &unit, &every, &anchor, &due, &made); err != nil {
			return nil, 0, err
		}
		r.known = cmp.Or(strings.TrimSpace(merchant+" "+note), debt)
		r.name = recurringName(merchant, note, kind, debt)
		r.need = bucket == "needs" || asNeed
		r.doneInPeriod = made > 0
		if r.need {
			confirmed += made
		}
		for ; !due.After(last); due = period.Next(due, unit, every, anchor) {
			r.due = append(r.due, due)
		}
		out = append(out, r)
	}
	return out, confirmed, rows.Err()
}

// recurringName is what the user would call it.
func recurringName(merchant, note, kind, to string) string {
	if to != "" {
		return "Bayar " + to
	}
	return cmp.Or(merchant, note, kind)
}
