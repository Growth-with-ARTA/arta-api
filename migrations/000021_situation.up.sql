-- Optional: what makes a larger emergency fund wise, besides the family.
ALTER TABLE users
    ADD COLUMN employment      text CHECK (employment IN ('employee', 'contract', 'freelance', 'business', 'student', 'none')),
    ADD COLUMN supports_others boolean;
