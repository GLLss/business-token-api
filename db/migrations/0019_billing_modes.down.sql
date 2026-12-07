-- Revert billing modes v2. Legacy mappings: api -> balance, coding_plan/token_plan -> seat.
UPDATE seats SET seat_type='coding_plan' WHERE seat_type='token_plan';
UPDATE contracts SET billing_mode='balance' WHERE billing_mode='api';
UPDATE contracts SET billing_mode='seat' WHERE billing_mode IN ('coding_plan','token_plan');
UPDATE plans SET billing_mode='balance' WHERE billing_mode='api';
UPDATE plans SET billing_mode='seat' WHERE billing_mode IN ('coding_plan','token_plan');
UPDATE plan_versions SET billing_mode='balance' WHERE billing_mode='api';
UPDATE plan_versions SET billing_mode='seat' WHERE billing_mode IN ('coding_plan','token_plan');
DELETE FROM plan_version_seat_templates pvst
USING plan_versions pv, plans p
WHERE pvst.plan_version_id = pv.id AND pv.plan_id = p.id
  AND p.code IN ('api-paygo','coding-basic','coding-pro','token-basic','token-pro');
DELETE FROM plan_versions pv USING plans p
WHERE pv.plan_id = p.id AND p.code IN ('api-paygo','coding-basic','coding-pro','token-basic','token-pro');
DELETE FROM plans WHERE code IN ('api-paygo','coding-basic','coding-pro','token-basic','token-pro');

ALTER TABLE seats DROP CONSTRAINT IF EXISTS seats_type_check;
ALTER TABLE seats ADD CONSTRAINT seats_type_check CHECK (seat_type IN ('api','coding_plan'));
ALTER TABLE plan_version_seat_templates DROP CONSTRAINT IF EXISTS plan_seat_type_check;
ALTER TABLE plan_version_seat_templates ADD CONSTRAINT plan_seat_type_check CHECK (seat_type IN ('api','coding_plan'));

ALTER TABLE contracts DROP CONSTRAINT IF EXISTS contracts_mode_check;
ALTER TABLE contracts ADD CONSTRAINT contracts_mode_check CHECK (billing_mode IN ('balance','period','seat','hybrid'));

ALTER TABLE plan_versions DROP CONSTRAINT IF EXISTS plan_version_tier_check;
ALTER TABLE plan_versions DROP COLUMN IF EXISTS price_cny_micro;
ALTER TABLE plan_versions DROP COLUMN IF EXISTS tier;
ALTER TABLE plan_versions DROP CONSTRAINT IF EXISTS plan_version_billing_check;
ALTER TABLE plan_versions ADD CONSTRAINT plan_version_billing_check CHECK (billing_mode IN ('balance','period','seat','hybrid'));

ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_tier_check;
ALTER TABLE plans DROP COLUMN IF EXISTS tier;
ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_billing_mode_check;
ALTER TABLE plans ADD CONSTRAINT plans_billing_mode_check CHECK (billing_mode IN ('balance','period','seat','hybrid'));
