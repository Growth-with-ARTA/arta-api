UPDATE messages SET drafts = drafts->0 WHERE drafts IS NOT NULL;
ALTER TABLE messages RENAME COLUMN drafts TO draft;
