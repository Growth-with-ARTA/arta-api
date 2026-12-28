-- What the user expects of their income, in their own words, for Tanya ARTA.
-- Searching the web is a choice of its own: a search engine may keep the words.
ALTER TABLE users
    ADD COLUMN income_note        text    NOT NULL DEFAULT '',
    ADD COLUMN web_search_enabled boolean NOT NULL DEFAULT false;
ALTER TABLE ai_usage ADD COLUMN web_searches integer NOT NULL DEFAULT 0;
