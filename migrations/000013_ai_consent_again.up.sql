-- From here on notes go to the AI provider before anything is asked, to make the
-- search index. Whoever agreed before was not told, so ARTA asks again.
UPDATE users SET ai_enabled = false WHERE ai_enabled;
