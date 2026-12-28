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
}

type planStep struct {
	Order    int    `json:"order,omitempty"` // only when the plan is in order
	Name     string `json:"name"`
	Left     int64  `json:"left"`
	Duration string `json:"reached_after"` // counted from now; in order, with all before it
	Month    string `json:"reached_in"`
}

type wantPlan struct {
	PerPeriod int64      `json:"per_period"`
	Basis     string     `json:"basis"`
	Counted   string     `json:"counted"`
	Steps     []planStep `json:"steps"`
}

// toolDecisions brings together what a choice depends on. The model weighs what
// comes first; how long it takes is worked out here.
func toolDecisions(ctx context.Context, s *Service, userID string, in toolInput) (any, error) {
	if in.PerPeriod < 0 || in.PerPeriod > maxAmount {
		return nil, httpx.Invalid(map[string]string{"per_period": "Isi rupiah di atas nol, atau kosongkan."})
	}
	now := time.Now()
	var o *overview
	var closed []analysis.Summary
	var names map[string]string
	var days int
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		if o, err = s.overviewIn(ctx, tx, userID, now); err != nil {
			return err
		}
		if closed, err = closedPeriods(ctx, tx, userID, o.Period, o.zone); err != nil {
			return err
		}
		if names, err = namesOf(ctx, tx, userID); err != nil {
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

	income, basis := o.Summary.Income, "pemasukan periode berjalan"
	if average := analysis.AverageIncome(closed); average != nil && *average > 0 {
		income, basis = *average, "rata-rata pemasukan periode yang sudah berakhir"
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
		wants = append(wants, want{Name: firstReserve, From: "tangga 1, bawaannya didahulukan", Left: left, Income: times(left)})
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
				Priority: priorities[g.fields.Priority], Purpose: g.fields.Purpose, Current: g.fields.Current})
		}
	}
	ordered, err := inOrder(wants, in.Order)
	if err != nil {
		return nil, err
	}

	plans, inTurn := []wantPlan{}, len(in.Order) > 0
	if in.PerPeriod > 0 {
		plans = append(plans, planWants(ordered, in.PerPeriod, "kemampuan yang sudah disebut pengguna, jangan ditanyakan lagi", o.Period, inTurn))
	} else if income/5 > 0 {
		plans = append(plans,
			planWants(ordered, income/5, "contoh, 20% pemasukan yaitu porsi tabungan di 50/30/20", o.Period, inTurn),
			planWants(ordered, income/2, "contoh, 50% pemasukan yaitu porsi tabungan ditambah seluruh porsi keinginan", o.Period, inTurn))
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
		"income": income, "income_basis": basis, "total_money": o.TotalMoney, "total_debt": o.TotalDebt,
		"reserve_saved": reserve, "wants": ordered, "target_unknown": unknown, "plans": plans,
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

// planWants fills the wants with the same amount every period, from the next one
// on: one after the other, or each as if it were the only one. Without an order
// from the model the dates must not suggest that there is one.
func planWants(wants []want, each int64, basis string, current period.Period, inTurn bool) wantPlan {
	plan := wantPlan{each, basis, "berurutan, waktunya sudah termasuk semua yang di atasnya", []planStep{}}
	if !inTurn {
		plan.Counted = "sendiri-sendiri, seolah seluruh setoran hanya untuk satu hal itu; panggil lagi dengan order untuk waktu yang berurutan"
	}
	var sum int64
	for i, w := range wants {
		if !inTurn {
			sum = 0
		}
		sum += w.Left
		n := int((sum + each - 1) / each)
		month := "lebih dari 100 tahun lagi"
		if n <= 1200 {
			_, month, _ = strings.Cut(dayName(current.Start.AddDate(0, n, 0)), " ")
		}
		step := planStep{0, w.Name, w.Left, duration(n), month}
		if inTurn {
			step.Order = i + 1
		}
		plan.Steps = append(plan.Steps, step)
	}
	return plan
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
