-- A salary that arrives just before a period pays for that period. From this
-- day on the income counts; null means the day it arrived. Balances and lists
-- keep to occurred_at. The same 31 days are in package ledger.
ALTER TABLE transactions
    ADD COLUMN counts_on date,
    ADD CONSTRAINT transactions_counts_on_check CHECK (counts_on IS NULL OR type = 'income');
-- What living costs in one period by the user's own account, without the
-- recurring transactions. Records of less than a period cannot tell.
ALTER TABLE users
    ADD COLUMN living_cost bigint CHECK (living_cost > 0 AND living_cost < 1000000000000000);
