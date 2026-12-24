-- The number of the last change of a user's data. Every changed row gets its
-- own number, and GET /sync hands them out in that order (docs/adr/0009).
-- Taking a number locks the user's row, so the writes of one user take turns.
ALTER TABLE users ADD COLUMN change_seq bigint NOT NULL DEFAULT 0;

-- The client chooses the id. The key starts with user_id, so an id that another
-- user already has neither collides nor shows that it exists.
CREATE TABLE accounts (
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id              uuid NOT NULL,
    name            text NOT NULL,
    kind            text NOT NULL CHECK (kind IN ('bank', 'ewallet', 'emoney', 'cash', 'investment', 'debt')),
    role            text NOT NULL CHECK (role IN ('daily', 'buffer', 'emergency', 'goal', 'investment', 'debt')),
    debt_type       text CHECK (debt_type IN ('credit_card', 'paylater', 'online_loan', 'installment', 'loan', 'mortgage')),
    counts_as_need  boolean NOT NULL DEFAULT false,
    paid_in_full    boolean NOT NULL DEFAULT false,
    -- Within what JavaScript, and so Flutter web, can count exactly.
    opening_balance bigint NOT NULL CHECK (abs(opening_balance) < 1000000000000000),
    opening_date    date NOT NULL,
    sort_order      integer NOT NULL,
    archived_at     timestamptz,
    version         integer NOT NULL DEFAULT 1,
    change_seq      bigint NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    CHECK ((kind = 'debt') = (role = 'debt') AND (kind = 'debt') = (debt_type IS NOT NULL)),
    CHECK (kind = 'debt' OR NOT counts_as_need),
    CHECK (kind <> 'debt' OR opening_balance <= 0),
    CHECK (NOT paid_in_full OR coalesce(debt_type IN ('credit_card', 'paylater'), false))
);

CREATE TABLE categories (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id          uuid NOT NULL,
    name        text NOT NULL,
    type        text NOT NULL CHECK (type IN ('income', 'expense')),
    bucket      text CHECK (bucket IN ('needs', 'wants')),
    sort_order  integer NOT NULL,
    archived_at timestamptz,
    version     integer NOT NULL DEFAULT 1,
    change_seq  bigint NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    CHECK ((type = 'expense') = (bucket IS NOT NULL))
);
CREATE UNIQUE INDEX categories_name_idx ON categories (user_id, type, lower(name)) WHERE archived_at IS NULL;
