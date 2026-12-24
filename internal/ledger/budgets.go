package ledger

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/analysis"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
)

type budgetInput struct {
	CategoryID *string `json:"category_id"`
	Amount     *int64  `json:"amount"`
	Deleted    *bool   `json:"deleted"`
}

type budget struct {
	CategoryID string // "" for all spending together
	Amount     int64
	Deleted    bool
}

var budgets = table[budgetInput, budget]{
	name:     "budgets",
	unsorted: true,
	columns:  `coalesce(category_id::text, ''), amount, deleted_at IS NOT NULL`,
	scan:     func(b *budget) []any { return []any{&b.CategoryID, &b.Amount, &b.Deleted} },
	apply: func(in budgetInput, b *budget, _ bool) {
		putID(&b.CategoryID, in.CategoryID)
		put(&b.Amount, in.Amount)
		put(&b.Deleted, in.Deleted)
	},
	check: func(b budget, before *budget) map[string]string {
		fields := map[string]string{}
		if before != nil && before.CategoryID != b.CategoryID {
			fields["category_id"] = "Kategorinya tidak bisa diubah. Hapus, lalu buat yang baru."
		} else if b.CategoryID != "" && uuid.Validate(b.CategoryID) != nil {
			fields["category_id"] = "Pilih kategorinya."
		}
		checkAmount(fields, "amount", b.Amount)
		return fields
	},
	link: func(ctx context.Context, tx *sql.Tx, userID, _ string, b budget, before *budget) error {
		if before != nil || b.CategoryID == "" {
			return nil
		}
		var kind string
		err := tx.QueryRowContext(ctx,
			`SELECT type FROM categories WHERE user_id = $1 AND id = $2`, userID, b.CategoryID).Scan(&kind)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.Invalid(map[string]string{"category_id": "Kategori ini tidak ditemukan."})
		}
		if err == nil && kind != "expense" {
			return httpx.Invalid(map[string]string{"category_id": "Anggaran hanya untuk kategori pengeluaran."})
		}
		return err
	},
	values: func(b budget) ([]string, []any) {
		return []string{"category_id", "amount", "deleted_at"}, []any{orNull(b.CategoryID), b.Amount, nowIf(b.Deleted)}
	},
	render: func(r row[budget]) any {
		b := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version,
			"category_id": orNull(b.CategoryID), "amount": b.Amount, "deleted": b.Deleted,
		}
	},
}

func checkAmount(fields map[string]string, field string, amount int64) {
	switch {
	case amount <= 0:
		fields[field] = "Isi nominalnya."
	case amount >= maxAmount:
		fields[field] = "Angkanya terlalu besar."
	}
}

// budgetFigures is how a budget is doing in the current period.
type budgetFigures struct {
	BudgetID string `json:"budget_id"`
	Spent    int64  `json:"spent"`
	Left     int64  `json:"left"` // negative once it is over
	Percent  *int   `json:"percent"`
	Status   string `json:"status"` // "safe", "near" or "over"
}

// budgetsIn compares each budget with the transactions of a period. The total
// is all needs and wants; one category leaves out the admin fees, which are
// reported on their own.
func budgetsIn(ctx context.Context, q querier, userID string, recorded []analysis.Transaction, s analysis.Summary) ([]budgetFigures, error) {
	rows, err := budgets.query(ctx, q, "AND deleted_at IS NULL ORDER BY category_id NULLS FIRST, id", userID)
	if err != nil {
		return nil, err
	}
	spent := map[string]int64{"": s.Needs.Amount + s.Wants.Amount}
	for _, t := range recorded {
		if t.Type == "expense" {
			spent[t.CategoryID] += t.Amount
		}
	}
	out := make([]budgetFigures, len(rows))
	for i, r := range rows {
		n := spent[r.Fields.CategoryID]
		out[i] = budgetFigures{BudgetID: r.ID, Spent: n, Left: r.Fields.Amount - n, Percent: analysis.Used(n, r.Fields.Amount),
			Status: analysis.BudgetStatus(n, r.Fields.Amount)}
	}
	return out, nil
}

func (s *Service) listBudgets(c *gin.Context) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	items := []any{}
	now, err := s.overviewAt(ctx, userID, time.Now())
	if err == nil {
		for _, f := range now.Budgets {
			var item any
			if item, err = get(ctx, s, budgets, userID, f.BudgetID); err != nil {
				break
			}
			out := item.(map[string]any)
			out["spent"], out["left"], out["percent"], out["status"] = f.Spent, f.Left, f.Percent, f.Status
			items = append(items, out)
		}
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}
