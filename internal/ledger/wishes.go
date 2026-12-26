package ledger

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/analysis"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

type wishInput struct {
	Name       *string `json:"name"`
	Price      *int64  `json:"price"`
	Current    *string `json:"current"`
	RepairCost *int64  `json:"repair_cost"` // 0 clears it
	Reason     *string `json:"reason"`
	WaitUntil  *string `json:"wait_until"`
	Status     *string `json:"status"`
	Deleted    *bool   `json:"deleted"`
}

type wish struct {
	Name       string
	Price      int64
	Current    string
	RepairCost int64 // 0 when unknown
	Reason     string
	WaitUntil  string
	Status     string
	Deleted    bool
}

var wishes = table[wishInput, wish]{
	name:     "wishes",
	unsorted: true,
	columns: `name, price, current, coalesce(repair_cost, 0), reason, to_char(wait_until, 'YYYY-MM-DD'), status,
		deleted_at IS NOT NULL`,
	scan: func(w *wish) []any {
		return []any{&w.Name, &w.Price, &w.Current, &w.RepairCost, &w.Reason, &w.WaitUntil, &w.Status, &w.Deleted}
	},
	apply: func(in wishInput, w *wish, isNew bool) {
		if isNew {
			w.Status = "waiting"
		}
		putTrimmed(&w.Name, in.Name)
		put(&w.Price, in.Price)
		putTrimmed(&w.Current, in.Current)
		put(&w.RepairCost, in.RepairCost)
		putTrimmed(&w.Reason, in.Reason)
		put(&w.WaitUntil, in.WaitUntil)
		put(&w.Status, in.Status)
		put(&w.Deleted, in.Deleted)
	},
	check: func(w wish, _ *wish) map[string]string {
		fields := map[string]string{}
		if message := checkName(w.Name); message != "" {
			fields["name"] = message
		}
		checkAmount(fields, "price", w.Price)
		if message := checkText(w.Current, 80); message != "" {
			fields["current"] = message
		}
		if w.RepairCost != 0 {
			checkAmount(fields, "repair_cost", w.RepairCost)
		}
		if message := checkText(w.Reason, 500); message != "" {
			fields["reason"] = message
		}
		if day, err := time.Parse(time.DateOnly, w.WaitUntil); err != nil || day.Year() < 2000 || day.Year() > 2100 {
			fields["wait_until"] = "Tulis tanggal seperti 2027-01-15."
		}
		switch w.Status {
		case "waiting", "bought", "saved", "cancelled":
		default:
			fields["status"] = "Pilih menunggu, dibeli, ditabung, atau dibatalkan."
		}
		return fields
	},
	values: func(w wish) ([]string, []any) {
		var repair any
		if w.RepairCost != 0 {
			repair = w.RepairCost
		}
		return []string{"name", "price", "current", "repair_cost", "reason", "wait_until", "status", "deleted_at"},
			[]any{w.Name, w.Price, w.Current, repair, w.Reason, w.WaitUntil, w.Status, nowIf(w.Deleted)}
	},
	render: func(r row[wish]) any {
		w := r.Fields
		out := map[string]any{
			"id": r.ID, "version": r.Version, "name": w.Name, "price": w.Price, "current": w.Current,
			"repair_cost": nil, "reason": w.Reason, "wait_until": w.WaitUntil, "status": w.Status, "deleted": w.Deleted,
		}
		if w.RepairCost != 0 {
			out["repair_cost"] = w.RepairCost
		}
		return out
	},
}

// wishFigures compares the wishes with the income. Nothing of it is part of
// any other number: this money may not exist.
type wishFigures struct {
	LongWaitFrom   *int64      `json:"long_wait_from"`  // null without a closed period with income
	CancelledTotal int64       `json:"cancelled_total"` // what the cancelled ones would have cost
	Waiting        []wishShare `json:"waiting"`         // the one to decide on first comes first
}

type wishShare struct {
	WishID  string `json:"wish_id"`
	Percent *int   `json:"percent"` // the price in percent of the average income

	due bool
}

func wishesAt(ctx context.Context, q querier, userID string, today time.Time, current period.Period, zone string) (*wishFigures, error) {
	closed, err := closedPeriods(ctx, q, userID, current, zone)
	if err != nil {
		return nil, err
	}
	rows, err := wishes.query(ctx, q, "AND deleted_at IS NULL ORDER BY wait_until, created_at, id", userID)
	if err != nil {
		return nil, err
	}
	out := &wishFigures{LongWaitFrom: analysis.LongWaitFrom(closed), Waiting: []wishShare{}}
	day := today.Format(time.DateOnly)
	for _, r := range rows {
		switch r.Fields.Status {
		case "waiting":
			out.Waiting = append(out.Waiting, wishShare{WishID: r.ID,
				Percent: analysis.PriceShare(r.Fields.Price, closed), due: r.Fields.WaitUntil <= day})
		case "cancelled":
			out.CancelledTotal += r.Fields.Price
		}
	}
	return out, nil
}

func (s *Service) listWishes(c *gin.Context) {
	items := []any{}
	rows, err := wishes.query(c.Request.Context(), s.db,
		"AND deleted_at IS NULL ORDER BY status <> 'waiting', wait_until, created_at, id", auth.UserID(c))
	for _, r := range rows {
		items = append(items, wishes.render(r))
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}
