-- What a goal is for and what is used now. Only when the user wrote it.
ALTER TABLE goals
    ADD COLUMN purpose text NOT NULL DEFAULT '',
    ADD COLUMN current text NOT NULL DEFAULT '';
