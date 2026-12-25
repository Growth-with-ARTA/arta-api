-- Without the column these would change a balance, so they go.
UPDATE goal_entries e SET deleted_at = coalesce(e.deleted_at, now())
    FROM transactions t WHERE t.user_id = e.user_id AND t.id = e.transaction_id AND t.skip_balance;
UPDATE transactions SET deleted_at = coalesce(deleted_at, now()) WHERE skip_balance;
ALTER TABLE transactions DROP COLUMN skip_balance;
