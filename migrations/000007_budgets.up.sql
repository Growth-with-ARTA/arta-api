-- What the user means to spend per period, in all or on one category. What was
-- spent is worked out when it is read (docs/02-domain-rules.md).
CREATE TABLE budgets (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id          uuid NOT NULL,
    category_id uuid, -- NULL for all spending together
    amount      bigint NOT NULL CHECK (amount > 0 AND amount < 1000000000000000),
    version     integer NOT NULL DEFAULT 1,
    change_seq  bigint NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz,
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    FOREIGN KEY (user_id, category_id) REFERENCES categories (user_id, id)
);
CREATE UNIQUE INDEX budgets_category_idx ON budgets (user_id, category_id) NULLS NOT DISTINCT
    WHERE deleted_at IS NULL;
