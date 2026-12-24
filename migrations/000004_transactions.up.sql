-- What the user recorded. Balances are worked out from these rows and never
-- stored (docs/02-domain-rules.md).
CREATE TABLE transactions (
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id            uuid NOT NULL,
    type          text NOT NULL CHECK (type IN ('income', 'expense', 'transfer', 'adjustment')),
    account_id    uuid NOT NULL,
    to_account_id uuid,
    amount        bigint NOT NULL CHECK (abs(amount) < 1000000000000000),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0 AND fee < 1000000000000000),
    category_id   uuid,
    occurred_at   timestamptz NOT NULL,
    merchant      text NOT NULL DEFAULT '',
    note          text NOT NULL DEFAULT '',
    version       integer NOT NULL DEFAULT 1,
    change_seq    bigint NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz,
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    -- With user_id in the key, a row can only point at data of its own user.
    FOREIGN KEY (user_id, account_id) REFERENCES accounts (user_id, id),
    FOREIGN KEY (user_id, to_account_id) REFERENCES accounts (user_id, id),
    FOREIGN KEY (user_id, category_id) REFERENCES categories (user_id, id),
    CHECK ((type = 'transfer') = (to_account_id IS NOT NULL) AND to_account_id <> account_id),
    CHECK ((type IN ('income', 'expense')) = (category_id IS NOT NULL)),
    CHECK (fee = 0 OR type IN ('expense', 'transfer')),
    CHECK (amount > 0 OR (type = 'adjustment' AND amount <> 0))
);
CREATE INDEX transactions_time_idx ON transactions (user_id, occurred_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX transactions_account_idx ON transactions (user_id, account_id, occurred_at) WHERE deleted_at IS NULL;
CREATE INDEX transactions_to_account_idx ON transactions (user_id, to_account_id, occurred_at) WHERE deleted_at IS NULL;
