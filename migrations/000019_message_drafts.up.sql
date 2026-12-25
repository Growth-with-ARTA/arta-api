-- One answer can prepare several transactions.
ALTER TABLE messages RENAME COLUMN draft TO drafts;
UPDATE messages SET drafts = jsonb_build_array(drafts) WHERE drafts IS NOT NULL;
