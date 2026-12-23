-- In production both extensions are created once by a superuser (docs/08),
-- and IF NOT EXISTS then does nothing for the unprivileged arta_app role.
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS vector;
