CREATE TABLE users (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- The API only accepts ASCII addresses and stores them in lower case.
    email                citext NOT NULL UNIQUE,
    password_hash        text NOT NULL,
    display_name         text NOT NULL,
    email_verified_at    timestamptz,
    status               text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'rejected')),
    decided_at           timestamptz,
    timezone             text NOT NULL DEFAULT 'Asia/Jakarta',
    period_start_day     smallint NOT NULL DEFAULT 1 CHECK (period_start_day BETWEEN 1 AND 28),
    marital_status       text CHECK (marital_status IN ('single', 'married')),
    has_children         boolean,
    plans_children       boolean,
    emergency_basis      text NOT NULL DEFAULT 'expense' CHECK (emergency_basis IN ('expense', 'income')),
    -- NULL means the default that follows from the family status (docs/02).
    emergency_multiplier smallint CHECK (emergency_multiplier BETWEEN 3 AND 6),
    ai_enabled           boolean NOT NULL DEFAULT false,
    ai_consent_at        timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Every rotation stays in the family of the login that started it.
    family_id  uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    user_agent text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_id_idx ON refresh_tokens (family_id);

CREATE TABLE email_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('verify', 'reset')),
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX email_tokens_user_id_idx ON email_tokens (user_id);
-- Counts the verification mails of the last 24 hours.
CREATE INDEX email_tokens_purpose_created_at_idx ON email_tokens (purpose, created_at);
