-- What the admin has been told and still holds, so a restart does not repeat it.
CREATE TABLE alerts (
    name    text PRIMARY KEY,
    sent_at timestamptz NOT NULL DEFAULT now()
);
