-- Contract event upserts use a plain conflict target. PostgreSQL does not infer this partial
-- expression index without an explicit predicate, so expose the same organizational identity
-- with a non-partial unique index. NULL org_id rows remain unrelated in unique indexes.
CREATE UNIQUE INDEX IF NOT EXISTS quota_accounts_org_period_unique
    ON quota_accounts (org_id, owner_type, owner_id, source_type, source_id, period_key);
