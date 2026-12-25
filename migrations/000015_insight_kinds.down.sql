DELETE FROM insights WHERE kind <> 'month';
ALTER TABLE insights
    DROP CONSTRAINT insights_range_key,
    ADD CONSTRAINT insights_user_id_period_start_period_end_key UNIQUE (user_id, period_start, period_end),
    DROP COLUMN kind;
