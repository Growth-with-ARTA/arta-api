-- What the user agreed that Tanya ARTA remembers about them, in words they can
-- change. Only the chat reads it, so it lives on the server like conversations.
CREATE TABLE memories (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id         uuid        NOT NULL,
    content    text        NOT NULL CHECK (char_length(content) BETWEEN 1 AND 200),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id)
);
-- What an answer proposed to remember. It is only a suggestion until the user
-- saves it. NULL without one.
ALTER TABLE messages ADD COLUMN memories jsonb;
