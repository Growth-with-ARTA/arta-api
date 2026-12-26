-- What the user wants to buy but is still thinking about. Apart from goals:
-- an active goal takes part in the allocation, and a wish must not yet.
CREATE TABLE wishes (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id          uuid NOT NULL,
    name        text NOT NULL,
    price       bigint NOT NULL CHECK (price > 0 AND price < 1000000000000000),
    -- What is used now, and what repairing that costs.
    current     text NOT NULL DEFAULT '',
    repair_cost bigint CHECK (repair_cost > 0 AND repair_cost < 1000000000000000),
    reason      text NOT NULL DEFAULT '',
    wait_until  date NOT NULL,
    status      text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'bought', 'saved', 'cancelled')),
    version     integer NOT NULL DEFAULT 1,
    change_seq  bigint NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz,
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, change_seq)
);
