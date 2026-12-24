package ledger

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
)

type reconcileInput struct {
	ID              string `json:"id"`
	ActualBalance   *int64 `json:"actual_balance"`
	RecordedBalance *int64 `json:"recorded_balance"`
}

type reconciliation struct {
	RecordedBalance int64   `json:"recorded_balance"`
	ActualBalance   int64   `json:"actual_balance"`
	Difference      int64   `json:"difference"`
	ReconciledAt    *string `json:"reconciled_at"` // null while nothing is stored
	AdjustmentID    *string `json:"adjustment_id"`
}

// reconcile compares the real balance of a wallet with the recorded one.
// Without recorded_balance it only answers with the difference. With it, the
// user has seen that difference, and it becomes an adjustment.
func (s *Service) reconcile(c *gin.Context, in reconcileInput) (int, any, error) {
	account, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return 0, nil, httpx.ErrNotFound
	}
	if in.ActualBalance == nil {
		return 0, nil, httpx.Invalid(map[string]string{"actual_balance": "Isi saldo aslinya."})
	}
	if *in.ActualBalance <= -maxAmount || *in.ActualBalance >= maxAmount {
		return 0, nil, httpx.Invalid(map[string]string{"actual_balance": "Angkanya terlalu besar."})
	}
	if in.RecordedBalance != nil && uuid.Validate(in.ID) != nil {
		return 0, nil, httpx.Invalid(map[string]string{"id": "Isi dengan UUID."})
	}
	status := http.StatusOK
	var out reconciliation
	ctx, userID := c.Request.Context(), auth.UserID(c)
	err = s.write(ctx, userID, func(tx *sql.Tx) error {
		wallet, err := accounts.read(tx.QueryRowContext(ctx, accounts.selectFrom("AND id = $2"), userID, account.String()))
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		recorded := wallet.Fields.balance()
		out = reconciliation{RecordedBalance: recorded, ActualBalance: *in.ActualBalance, Difference: *in.ActualBalance - recorded}
		if in.RecordedBalance == nil {
			return nil
		}
		// The same request again, after an answer that got lost.
		earlier, err := readReconciliation(ctx, tx, userID, in.ID, wallet.ID)
		if err == nil && earlier.ActualBalance == *in.ActualBalance {
			out = earlier
			return nil
		}
		if err == nil || *in.RecordedBalance != recorded {
			return conflict(accounts.render(wallet))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		status = http.StatusCreated
		out, err = store(ctx, tx, userID, in.ID, wallet.ID, out)
		return err
	})
	return status, out, err
}

func store(ctx context.Context, tx *sql.Tx, userID, id, accountID string, r reconciliation) (reconciliation, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	r.ReconciledAt = &now
	if r.Difference != 0 {
		if r.Difference <= -maxAmount || r.Difference >= maxAmount {
			return r, httpx.Invalid(map[string]string{"actual_balance": "Selisihnya terlalu besar."})
		}
		adjustmentID := uuid.NewString()
		r.AdjustmentID = &adjustmentID
		if _, err := transactions.insert(ctx, tx, userID, row[transaction]{ID: adjustmentID, Version: 1, Fields: transaction{
			Type: adjustment, AccountID: accountID, Amount: r.Difference, OccurredAt: now,
		}}); err != nil {
			return r, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO reconciliations (user_id, id, account_id, reconciled_at, recorded_balance, actual_balance, adjustment_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		userID, id, accountID, now, r.RecordedBalance, r.ActualBalance, r.AdjustmentID); err != nil {
		return r, err
	}
	return r, touchAccount(ctx, tx, userID, accountID)
}

func readReconciliation(ctx context.Context, tx *sql.Tx, userID, id, accountID string) (reconciliation, error) {
	var r reconciliation
	err := tx.QueryRowContext(ctx, `
		SELECT recorded_balance, actual_balance, actual_balance - recorded_balance,
			to_char(reconciled_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), adjustment_id
		FROM reconciliations WHERE user_id = $1 AND id = $2 AND account_id = $3`, userID, id, accountID).
		Scan(&r.RecordedBalance, &r.ActualBalance, &r.Difference, &r.ReconciledAt, &r.AdjustmentID)
	return r, err
}
