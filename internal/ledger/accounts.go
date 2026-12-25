package ledger

import (
	"context"
	"database/sql"
	"time"

	"arta-api/internal/analysis"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

// Rupiah amounts stay below this, which JavaScript still counts exactly.
const maxAmount = 1_000_000_000_000_000

type accountInput struct {
	Name           *string `json:"name"`
	Kind           *string `json:"kind"`
	Role           *string `json:"role"`
	DebtType       *string `json:"debt_type"`
	CountsAsNeed   *bool   `json:"counts_as_need"`
	PaidInFull     *bool   `json:"paid_in_full"`
	OpeningBalance *int64  `json:"opening_balance"`
	OpeningDate    *string `json:"opening_date"`
	Archived       *bool   `json:"archived"`
}

type account struct {
	Name, Kind, Role         string
	DebtType                 string // "" unless it is a debt
	CountsAsNeed, PaidInFull bool
	OpeningBalance           int64
	OpeningDate              string
	Archived                 bool

	// Not for the user to set: what the transactions add up to, and when the
	// balance was last compared with the real one, or "".
	Moved        int64
	ReconciledAt string
}

func (a account) isDebt() bool { return a.Kind == "debt" }

func (a account) balance() int64 { return a.OpeningBalance + a.Moved }

// owed is what is left of a debt; one that was paid too much is no debt.
func (a account) owed() int64 { return max(0, -a.balance()) }

var accounts = table[accountInput, account]{
	name: "accounts",
	columns: `name, kind, role, coalesce(debt_type, ''), counts_as_need, paid_in_full, opening_balance,
		to_char(opening_date, 'YYYY-MM-DD'), archived_at IS NOT NULL,
		(SELECT coalesce(sum(CASE
				WHEN t.to_account_id = accounts.id THEN t.amount
				WHEN t.type IN ('income', 'adjustment') THEN t.amount
				ELSE -t.amount - t.fee
			END), 0)::bigint
			FROM transactions t
			WHERE t.user_id = accounts.user_id AND accounts.id IN (t.account_id, t.to_account_id)
				AND t.deleted_at IS NULL AND NOT t.skip_balance),
		-- Not while its adjustment is deleted: then the balances differ again.
		(SELECT coalesce(to_char(max(r.reconciled_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
			FROM reconciliations r
			LEFT JOIN transactions t ON t.user_id = r.user_id AND t.id = r.adjustment_id
			WHERE r.user_id = accounts.user_id AND r.account_id = accounts.id AND t.deleted_at IS NULL)`,
	scan: func(a *account) []any {
		return []any{&a.Name, &a.Kind, &a.Role, &a.DebtType, &a.CountsAsNeed, &a.PaidInFull,
			&a.OpeningBalance, &a.OpeningDate, &a.Archived, &a.Moved, &a.ReconciledAt}
	},
	apply: func(in accountInput, a *account, isNew bool) {
		putTrimmed(&a.Name, in.Name)
		put(&a.Kind, in.Kind)
		put(&a.Role, in.Role)
		put(&a.DebtType, in.DebtType)
		if isNew {
			// What these paid for is not recorded as spending (docs/02).
			a.CountsAsNeed = a.DebtType == "installment" || a.DebtType == "mortgage"
			today, _ := period.DateIn(time.Now(), "Asia/Jakarta")
			a.OpeningDate = today.Format(time.DateOnly)
		}
		put(&a.CountsAsNeed, in.CountsAsNeed)
		put(&a.PaidInFull, in.PaidInFull)
		put(&a.OpeningBalance, in.OpeningBalance)
		put(&a.OpeningDate, in.OpeningDate)
		put(&a.Archived, in.Archived)
	},
	check: checkAccount,
	link:  linkAccount,
	values: func(a account) ([]string, []any) {
		return []string{"name", "kind", "role", "debt_type", "counts_as_need", "paid_in_full",
				"opening_balance", "opening_date", "archived_at"},
			[]any{a.Name, a.Kind, a.Role, orNull(a.DebtType), a.CountsAsNeed, a.PaidInFull,
				a.OpeningBalance, a.OpeningDate, nowIf(a.Archived)}
	},
	render: func(r row[account]) any {
		a := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version, "sort_order": r.SortOrder,
			"name": a.Name, "kind": a.Kind, "role": a.Role, "debt_type": orNull(a.DebtType),
			"counts_as_need": a.CountsAsNeed, "paid_in_full": a.PaidInFull,
			"opening_balance": a.OpeningBalance, "opening_date": a.OpeningDate,
			"archived": a.Archived,
			"balance":  a.balance(), "reconciled_at": orNull(a.ReconciledAt),
		}
	},
}

func checkAccount(a account, before *account) map[string]string {
	fields := map[string]string{}
	set := func(field, message string) {
		if message != "" {
			fields[field] = message
		}
	}
	set("name", checkName(a.Name))
	switch a.Kind {
	case "bank", "ewallet", "emoney", "cash", "investment", "debt":
	default:
		set("kind", "Pilih jenis dompet.")
	}
	switch a.Role {
	case analysis.RoleDaily, analysis.RoleBuffer, analysis.RoleEmergency, analysis.RoleGoal, analysis.RoleInvestment, analysis.RoleDebt:
		if (a.Role == analysis.RoleDebt) != a.isDebt() {
			set("role", "Peran utang hanya untuk dompet utang.")
		}
	default:
		set("role", "Pilih peran dompet.")
	}
	if before != nil && before.isDebt() != a.isDebt() {
		set("kind", "Dompet utang dan dompet biasa tidak bisa saling diubah. Buat dompet baru.")
	}
	if !a.isDebt() {
		if a.DebtType != "" {
			set("debt_type", "Hanya untuk dompet utang.")
		}
		if a.CountsAsNeed {
			set("counts_as_need", "Hanya untuk dompet utang.")
		}
	} else {
		switch a.DebtType {
		case "credit_card", "paylater", "online_loan", "installment", "loan", "mortgage":
		default:
			set("debt_type", "Pilih jenis utang.")
		}
		if a.OpeningBalance > 0 {
			set("opening_balance", "Saldo utang ditulis sebagai angka negatif.")
		}
	}
	if a.PaidInFull && a.DebtType != "credit_card" && a.DebtType != "paylater" {
		set("paid_in_full", "Hanya untuk kartu kredit dan paylater.")
	}
	if a.OpeningBalance <= -maxAmount || a.OpeningBalance >= maxAmount {
		set("opening_balance", "Angkanya terlalu besar.")
	}
	day, err := time.Parse(time.DateOnly, a.OpeningDate)
	switch {
	case err != nil || day.Year() < 2000:
		set("opening_date", "Tulis tanggal seperti 2026-12-24, paling awal tahun 2000.")
	// One day of slack for a phone in another time zone.
	case day.After(time.Now().AddDate(0, 0, 1)):
		set("opening_date", "Tanggal saldo awal tidak boleh di masa depan.")
	}
	return fields
}

// linkAccount keeps the opening date from passing what is already recorded.
func linkAccount(ctx context.Context, tx *sql.Tx, userID, id string, a account, before *account) error {
	if before == nil || a.OpeningDate <= before.OpeningDate {
		return nil
	}
	var earlier bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM transactions t JOIN users u ON u.id = t.user_id
		WHERE t.user_id = $1 AND $2 IN (t.account_id, t.to_account_id) AND t.deleted_at IS NULL
			AND NOT t.skip_balance AND (t.occurred_at AT TIME ZONE u.timezone)::date < $3)`, userID, id, a.OpeningDate).Scan(&earlier)
	if err == nil && earlier {
		return httpx.Invalid(map[string]string{"opening_date": "Ada transaksi sebelum tanggal ini."})
	}
	return err
}

// orNull keeps "" out of the database and the JSON.
func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nowIf is the value of a column such as archived_at.
func nowIf(set bool) any {
	if !set {
		return nil
	}
	return time.Now()
}
