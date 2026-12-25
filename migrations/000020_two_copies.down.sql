DELETE FROM alerts WHERE sent_at IS NULL;
ALTER TABLE alerts ALTER COLUMN sent_at SET NOT NULL;
DROP TABLE insight_attempts;
DROP TABLE rate_limits;
