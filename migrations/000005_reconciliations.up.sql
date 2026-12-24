-- Every time the user compared a wallet with its real balance, also when there
-- was no difference (docs/02-domain-rules.md).
CREATE TABLE reconciliations (
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id               uuid NOT NULL,
    account_id       uuid NOT NULL,
    reconciled_at    timestamptz NOT NULL DEFAULT now(),
    recorded_balance bigint NOT NULL,
    actual_balance   bigint NOT NULL,
    adjustment_id    uuid,
    PRIMARY KEY (user_id, id),
    FOREIGN KEY (user_id, account_id) REFERENCES accounts (user_id, id),
    FOREIGN KEY (user_id, adjustment_id) REFERENCES transactions (user_id, id),
    CHECK ((recorded_balance <> actual_balance) = (adjustment_id IS NOT NULL))
);
CREATE INDEX reconciliations_account_idx ON reconciliations (user_id, account_id, reconciled_at DESC);
