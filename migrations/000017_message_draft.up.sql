-- The transaction that an answer prepared. It is only a suggestion: the user
-- saves it, or does not, like any other transaction.
ALTER TABLE messages ADD COLUMN draft jsonb;
