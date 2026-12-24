-- What the user saves for, and what was put aside for it. The emergency fund
-- has no entries: its wallets say how much there is (docs/02-domain-rules.md).
CREATE TABLE goals (
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id            uuid NOT NULL,
    name          text NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('general', 'education', 'emergency')),
    target_amount bigint CHECK (target_amount > 0 AND target_amount < 1000000000000000),
    deadline      date,
    priority      smallint NOT NULL CHECK (priority BETWEEN 1 AND 3),
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'achieved', 'paused', 'archived')),
    -- NULL until the user puts the goals in an order of their own.
    sort_order    integer,
    version       integer NOT NULL DEFAULT 1,
    change_seq    bigint NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    CHECK ((kind = 'emergency') = (target_amount IS NULL))
);
CREATE UNIQUE INDEX goals_emergency_idx ON goals (user_id) WHERE kind = 'emergency' AND status <> 'archived';

CREATE TABLE goal_entries (
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id             uuid NOT NULL,
    goal_id        uuid NOT NULL,
    -- Negative when it was taken out again. With a transaction it follows the
    -- amount of that.
    amount         bigint NOT NULL CHECK (amount <> 0 AND abs(amount) < 1000000000000000),
    transaction_id uuid,
    occurred_on    date NOT NULL,
    note           text NOT NULL DEFAULT '',
    version        integer NOT NULL DEFAULT 1,
    change_seq     bigint NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz,
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq),
    FOREIGN KEY (user_id, goal_id) REFERENCES goals (user_id, id),
    FOREIGN KEY (user_id, transaction_id) REFERENCES transactions (user_id, id)
);
CREATE INDEX goal_entries_goal_idx ON goal_entries (user_id, goal_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX goal_entries_transaction_idx ON goal_entries (user_id, transaction_id) WHERE deleted_at IS NULL;
