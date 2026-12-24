-- Optional: how to address the user, their age and where they come from.
ALTER TABLE users
    ADD COLUMN gender      text CHECK (gender IN ('male', 'female')),
    ADD COLUMN birth_place text,
    ADD COLUMN birth_date  date;
