ALTER TABLE contracts DROP CONSTRAINT IF EXISTS contracts_plan_scope_check;
ALTER TABLE contracts
    DROP COLUMN IF EXISTS plan_version_id,
    DROP COLUMN IF EXISTS plan_id;
DROP TABLE IF EXISTS plan_version_seat_templates;
DROP TABLE IF EXISTS plan_version_models;
DROP TABLE IF EXISTS plan_versions;
ALTER TABLE plans
    DROP CONSTRAINT IF EXISTS plans_billing_mode_check,
    DROP COLUMN IF EXISTS current_version_no,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS billing_mode;
