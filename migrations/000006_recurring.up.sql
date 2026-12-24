-- What comes back: salary, bills, instalments. Nothing is recorded on its own;
-- the user confirms each time (docs/02-domain-rules.md).
CREATE TABLE recurring (
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id            uuid NOT NULL,
    type          text NOT NULL CHECK (type IN ('income', 'expense', 'transfer')),
    account_id    uuid NOT NULL,
    to_account_id uuid,
    amount        bigint NOT NULL CHECK (amount > 0 AND amount < 1000000000000000),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0 AND fee < 1000000000000000),
    category_id   uuid,
    merchant      text NOT NULL DEFAULT '',
    note          text NOT NULL DEFAULT '',
    unit          text NOT NULL CHECK (unit IN ('day', 'week', 'month')),
    every         integer NOT NULL CHECK (every BETWEEN 1 AND 365),
    -- The day of the month the user chose: after 28 February, the 31st again.
    anchor_day    integer NOT NULL CHECK (anchor_day BETWEEN 1 AND 31),
    next_due      date NOT NULL,
    version       integer NOT NULL DEFAULT 1,
    change_seq    bigint NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz,
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    FOREIGN KEY (user_id, account_id) REFERENCES accounts (user_id, id),
    FOREIGN KEY (user_id, to_account_id) REFERENCES accounts (user_id, id),
    FOREIGN KEY (user_id, category_id) REFERENCES categories (user_id, id),
    CHECK ((type = 'transfer') = (to_account_id IS NOT NULL) AND to_account_id <> account_id),
    CHECK ((type IN ('income', 'expense')) = (category_id IS NOT NULL)),
    CHECK (fee = 0 OR type IN ('expense', 'transfer'))
);

ALTER TABLE transactions
    ADD COLUMN recurring_id uuid,
    ADD FOREIGN KEY (user_id, recurring_id) REFERENCES recurring (user_id, id);
