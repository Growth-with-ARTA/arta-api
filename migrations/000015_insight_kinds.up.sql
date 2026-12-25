-- An insight is about a week, a period of the user, a calendar year, or days
-- that the user chose. Two kinds can cover the same days.
ALTER TABLE insights
    ADD COLUMN kind text NOT NULL DEFAULT 'month' CHECK (kind IN ('week', 'month', 'year', 'custom')),
    DROP CONSTRAINT insights_user_id_period_start_period_end_key,
    ADD CONSTRAINT insights_range_key UNIQUE (user_id, kind, period_start, period_end);
