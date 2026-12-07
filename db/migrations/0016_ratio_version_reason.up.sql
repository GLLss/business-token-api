-- M1: operational context for ratio version review and audit trail.
ALTER TABLE ratio_versions
    ADD COLUMN IF NOT EXISTS reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS remark TEXT NOT NULL DEFAULT '';
