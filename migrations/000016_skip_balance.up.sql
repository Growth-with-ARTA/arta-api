-- Something that the balance already includes, such as spending from before the
-- wallet was opened in ARTA. It counts in the periods, not in the wallet.
ALTER TABLE transactions
    ADD COLUMN skip_balance boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT transactions_skip_balance_check CHECK (NOT skip_balance OR type <> 'adjustment');
