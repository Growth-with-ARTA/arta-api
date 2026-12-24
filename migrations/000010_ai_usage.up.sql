-- What a user asked of the language model, per day where they live. It holds
-- counts and cost, never a question or an answer.
CREATE TABLE ai_usage (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day        date NOT NULL,
    requests   integer NOT NULL DEFAULT 0,
    tokens_in  bigint NOT NULL DEFAULT 0,
    tokens_out bigint NOT NULL DEFAULT 0,
    -- One call costs far less than a cent.
    cost_usd   numeric(14, 9) NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);
