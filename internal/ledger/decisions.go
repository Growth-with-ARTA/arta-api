package ledger

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"arta-api/internal/analysis"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

// firstReserve is what the first step of the 7 Tangga is called in a plan.
const firstReserve = "Cadangan Rp10 juta"

var priorities = map[int]string{1: "keamanan", 2: "penting", 3: "keinginan"}

// want is something the user is saving for. The wishes of Jeda beli stay out:
// they are never sent to AI.
type want struct {
	Name     string   `json:"name"`
	From     string   `json:"from"`
	Left     int64    `json:"left"`
	Deadline string   `json:"deadline,omitempty"`
	Income   *float64 `json:"times_monthly_income,omitempty"`
	Priority string   `json:"priority,omitempty"`
	Purpose  string   `json:"purpose,omitempty"`
	Current  string   `json:"has_now,omitempty"`
	aim      analysis.Aim
}

// outlook is when something is reached in the three ways things can go.
type outlook struct {
	Harder   string `json:"if_harder"`
	Expected string `json:"if_as_now"`
	Better   string `json:"if_better"`
}

type planStep struct {
	Order int    `json:"order,omitempty"` // only when the plan is in order
	Name  string `json:"name"`
	Left  int64  `json:"left"`
	// The same want twice, so that the time of one is not told as the other.
	Alone  outlook  `json:"when_saving_only_for_this"`
	InTurn *outlook `json:"when_after_all_above_it,omitempty"`
}

type wantPlan struct {
	Basis    string          `json:"basis"`
	Note     string          `json:"note"`
	Harder   analysis.Course `json:"if_harder"`
	Expected analysis.Course `json:"if_as_now"`
	Better   analysis.Course `json:"if_better"`
	Steps    []planStep      `json:"steps"`
}

// toolDecisions brings together what a choice depends on. The model weighs what
// comes first; how long it takes is worked out here.
func toolDecisions(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
	if in.PerPeriod < 0 || in.PerPeriod > maxAmount {
		return nil, httpx.Invalid(map[string]string{"per_period": "Isi rupiah di atas nol, atau kosongkan."})
	}
	growth := analysis.ExpectedPriceGrowth
	if in.PriceGrowth != nil {
		growth = *in.PriceGrowth
	}
	switch {
	case in.Income < 0 || in.Income > maxAmount:
		return nil, httpx.Invalid(map[string]string{"new_income": "Isi rupiah di atas nol, atau kosongkan."})
	case in.Pause < 0 || in.Pause > 36:
		return nil, httpx.Invalid(map[string]string{"months_without_income": "Isi 0 sampai 36."})
	case growth < 0 || growth > 50:
		return nil, httpx.Invalid(map[string]string{"price_growth_percent": "Isi 0 sampai 50."})
	}
	now := time.Now()
	var o *overview
	var names map[string]string
	var days int
	var note string
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		if o, err = s.overviewIn(ctx, tx, userID, now); err != nil {
			return err
		}
		if names, err = namesOf(ctx, tx, userID); err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, `SELECT income_note FROM users WHERE id = $1`, userID).Scan(&note); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT count(DISTINCT (occurred_at AT TIME ZONE $2)::date) FROM transactions
			WHERE user_id = $1 AND deleted_at IS NULL AND type = 'expense' AND occurred_at > now() - interval '30 days'`,
			userID, o.zone).Scan(&days)
	})
	if err != nil {
		return nil, err
	}
	spent, err := s.spendingAt(ctx, userID, now)
	if err != nil {
		return nil, err
	}

	income, basis := o.base.income.Amount, "pemasukan periode berjalan, sama dengan di rencana alokasi"
	if o.base.income.Basis == "average" {
		basis = "rata-rata pemasukan periode yang sudah berakhir, karena gaji periode ini belum tercatat"
	}
	recorded := append([]int64{}, o.base.incomes...)
	if in.Income > 0 {
		income, basis = in.Income, "pengandaian pemasukan yang disebut pengguna, bukan catatan"
	}
	times := func(amount int64) *float64 {
		if income <= 0 {
			return nil
		}
		n := float64((amount*10+income/2)/income) / 10
		return &n
	}

	wants, unknown := []want{}, []string{}
	reserve := o.perRole[analysis.RoleBuffer] + o.perRole[analysis.RoleEmergency]
	if left := analysis.FirstStep - reserve; left > 0 {
		wants = append(wants, want{Name: firstReserve, From: "tangga 1, bawaannya didahulukan", Left: left, Income: times(left),
			aim: analysis.Aim{Target: analysis.FirstStep, Saved: reserve, Fixed: true}})
	}
	for _, g := range o.Goals {
		if g.fields.Status != "active" {
			continue
		}
		if g.Target == nil {
			unknown = append(unknown, g.fields.Name)
			continue
		}
		if left := *g.Target - g.Saved; left > 0 {
			wants = append(wants, want{Name: g.fields.Name, From: "tujuan", Left: left, Deadline: g.fields.Deadline, Income: times(left),
				Priority: priorities[g.fields.Priority], Purpose: g.fields.Purpose, Current: g.fields.Current,
				aim: analysis.Aim{Target: *g.Target, Saved: g.Saved}})
		}
	}
	ordered, err := inOrder(wants, in.Order)
	if err != nil {
		return nil, err
	}

	var plan *wantPlan
	course := analysis.Course{PerPeriod: in.PerPeriod, Pause: in.Pause, PriceGrowth: growth}
	saving := "kemampuan yang sudah disebut pengguna, jangan ditanyakan lagi"
	if course.PerPeriod == 0 {
		course.PerPeriod, saving = income/5, "contoh, 20% pemasukan yaitu porsi tabungan di 50/30/20"
	}
	if course.PerPeriod > 0 {
		plan = planWants(ordered, course, saving, o.Period, len(in.Order) > 0)
	}

	// The same lines as on the screen of the plan, so that the two agree.
	thisPeriod, err := planOf(ctx, s, userID)
	if err != nil {
		return nil, err
	}

	// How long the money lasts without income, by the needs of a period.
	health, err := s.healthAt(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	var lasts *float64
	if needs := health.Emergency.Average; needs != nil {
		n := float64(10*max(o.TotalMoney, 0) / *needs) / 10
		lasts = &n
	}

	type habit struct {
		Name   string `json:"name"`
		Count  int    `json:"count"`
		Amount int64  `json:"amount"`
	}
	type spentIn struct {
		Period     period.Period `json:"period"`
		Total      int64         `json:"total"`
		Categories []habit       `json:"categories"`
		SmallLimit int64         `json:"small_limit"`
		SmallCount int           `json:"small_count"`
		SmallTotal int64         `json:"small_total"`
		Often      []habit       `json:"small_and_often"`
	}
	spending := []spentIn{}
	for _, p := range spent {
		item := spentIn{p.Period, p.Total, []habit{}, p.Small.Limit, p.Small.Count, p.Small.Total, []habit{}}
		for _, piece := range p.Pieces {
			if piece.Amount > 0 {
				item.Categories = append(item.Categories, habit{pieceName(piece, names), piece.Count, piece.Amount})
			}
		}
		for _, h := range p.Small.Often {
			name := h.Merchant
			if name == "" {
				name = names[h.CategoryID]
			}
			item.Often = append(item.Often, habit{name, h.Count, h.Amount})
		}
		spending = append(spending, item)
	}
	return map[string]any{
		"income": income, "income_basis": basis, "income_of_ended_periods": recorded, "income_note": note,
		"months_money_lasts_without_income": lasts, "total_money": o.TotalMoney, "total_debt": o.TotalDebt,
		"plan_this_period": thisPeriod, "reserve_saved": reserve, "wants": ordered, "target_unknown": unknown, "plan": plan,
		"spending": spending, "days_with_expenses_in_last_30": days,
	}, nil
}

// inOrder puts the wants that are named first, in that order. The reserve comes
// before all when it is not named, and the rest keeps the order of the app.
func inOrder(wants []want, order []string) ([]want, error) {
	left, out := slices.Clone(wants), []want{}
	take := func(i int) {
		out = append(out, left[i])
		left = slices.Delete(left, i, i+1)
	}
	find := func(name string) int {
		name = strings.ToLower(strings.TrimSpace(name))
		i := slices.IndexFunc(left, func(w want) bool { return strings.ToLower(w.Name) == name })
		if i < 0 && name != "" {
			i = slices.IndexFunc(left, func(w want) bool { return strings.Contains(strings.ToLower(w.Name), name) })
		}
		return i
	}
	if i := find(firstReserve); i >= 0 && !slices.ContainsFunc(order, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), firstReserve) }) {
		take(i)
	}
	for _, name := range order {
		i := find(name)
		if i < 0 {
			all := make([]string, len(wants))
			for j, w := range wants {
				all[j] = w.Name
			}
			return nil, httpx.Invalid(map[string]string{"order": "Tidak ada atau dua kali: " + name + ". Yang ada: " + strings.Join(all, ", ") + "."})
		}
		take(i)
	}
	return append(out, left...), nil
}

// planWants works out when the wants are reached, each on its own and, when
// the model gave an order, one after the other.
func planWants(wants []want, c analysis.Course, basis string, current period.Period, ordered bool) *wantPlan {
	plan := &wantPlan{basis, "", c.Harder(), c, c.Better(), []planStep{}}
	plan.Note = fmt.Sprintf("Pengandaian, bukan ramalan. if_harder berarti %d bulan pertama tanpa setoran, lalu setorannya tinggal tiga perempat, dan harga naik %g persen setahun. if_better berarti setorannya satu setengah kali.",
		plan.Harder.Pause, plan.Harder.PriceGrowth)
	if !ordered {
		plan.Note += " Waktu di sini tidak berurutan. Sebelum menulis urutan atau menyebut mana yang sesudahnya, panggil lagi dengan order."
	}
	aims := make([]analysis.Aim, len(wants))
	for i, w := range wants {
		aims[i] = w.aim
	}
	see := func(aims []analysis.Aim) []outlook {
		harder, expected, better := analysis.Reach(aims, plan.Harder), analysis.Reach(aims, plan.Expected), analysis.Reach(aims, plan.Better)
		out := make([]outlook, len(aims))
		for i := range aims {
			out[i] = outlook{reached(harder[i], current), reached(expected[i], current), reached(better[i], current)}
		}
		return out
	}
	inTurn := see(aims)
	for i, w := range wants {
		step := planStep{Name: w.Name, Left: w.Left, Alone: see(aims[i : i+1])[0]}
		if ordered {
			step.Order, step.InTurn = i+1, &inTurn[i]
		}
		plan.Steps = append(plan.Steps, step)
	}
	return plan
}

// reached names a month only when it is near: a date far away would sound
// more certain than it is.
func reached(months int, current period.Period) string {
	switch {
	case months == 0:
		return "lebih dari 10 tahun, atau tidak terkejar"
	case months > 60:
		return "5 sampai 10 tahun"
	}
	_, month, _ := strings.Cut(dayName(current.Start.AddDate(0, months, 0)), " ")
	return duration(months) + ", sekitar " + month
}

func duration(months int) string {
	switch years, rest := months/12, months%12; {
	case years == 0:
		return fmt.Sprintf("%d bulan", rest)
	case rest == 0:
		return fmt.Sprintf("%d tahun", years)
	default:
		return fmt.Sprintf("%d tahun %d bulan", years, rest)
	}
}
