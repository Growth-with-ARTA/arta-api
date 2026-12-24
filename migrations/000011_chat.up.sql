-- What users asked ARTA, and the answers. The client chooses the ids. Deleting
-- a conversation deletes it for good: nothing here is synchronized.
CREATE TABLE conversations (
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id            uuid NOT NULL,
    title         text NOT NULL,
    -- What was said up to and including the message summary_until, for the model.
    summary       text NOT NULL DEFAULT '',
    summary_until bigint NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id)
);

CREATE TABLE messages (
    user_id         uuid NOT NULL,
    id              uuid NOT NULL,
    conversation_id uuid NOT NULL,
    position        bigint GENERATED ALWAYS AS IDENTITY,
    role            text NOT NULL CHECK (role IN ('user', 'assistant')),
    content         text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),

    -- Only of an answer: the question, what was looked up and with which
    -- arguments, whether it stops at the length limit, and what it took.
    reply_to        uuid,
    tool_calls      jsonb NOT NULL DEFAULT '[]',
    cut             boolean NOT NULL DEFAULT false,
    model           text NOT NULL DEFAULT '',
    provider        text NOT NULL DEFAULT '',
    tokens_in       bigint NOT NULL DEFAULT 0,
    tokens_out      bigint NOT NULL DEFAULT 0,
    cost_usd        numeric(14, 9) NOT NULL DEFAULT 0,

    PRIMARY KEY (user_id, id),
    FOREIGN KEY (user_id, conversation_id) REFERENCES conversations (user_id, id) ON DELETE CASCADE,
    -- One answer to a question, however often it was sent.
    UNIQUE (user_id, reply_to),
    CHECK ((role = 'assistant') = (reply_to IS NOT NULL))
);
CREATE INDEX messages_conversation_idx ON messages (user_id, conversation_id, position);
