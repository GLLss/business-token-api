-- Billing modes v2: product-level plans (api / coding_plan / token_plan) with tiers and subscription pricing.

-- 1. Plans: extend billing mode enum with product modes (legacy values stay for compatibility).
ALTER TABLE plans DROP CONSTRAINT plans_billing_mode_check;
ALTER TABLE plans ADD CONSTRAINT plans_billing_mode_check CHECK (
    billing_mode IN ('api','coding_plan','token_plan','balance','period','seat','hybrid')
);

-- 2. Plans: tier level for Coding Plan / Token Plan grades.
ALTER TABLE plans ADD COLUMN tier TEXT NOT NULL DEFAULT 'standard';
ALTER TABLE plans ADD CONSTRAINT plans_tier_check CHECK (tier IN ('basic','standard','advanced','flagship'));

-- 3. Plan versions: same product modes plus tier and CNY subscription price (micro yuan, 1e-6 CNY).
ALTER TABLE plan_versions DROP CONSTRAINT plan_version_billing_check;
ALTER TABLE plan_versions ADD CONSTRAINT plan_version_billing_check CHECK (
    billing_mode IN ('api','coding_plan','token_plan','balance','period','seat','hybrid')
);
ALTER TABLE plan_versions ADD COLUMN tier TEXT NOT NULL DEFAULT 'standard';
ALTER TABLE plan_versions ADD CONSTRAINT plan_version_tier_check CHECK (tier IN ('basic','standard','advanced','flagship'));
ALTER TABLE plan_versions ADD COLUMN price_cny_micro BIGINT NOT NULL DEFAULT 0 CHECK (price_cny_micro >= 0);

-- 4. Contracts carry the product mode of the signed plan version.
ALTER TABLE contracts DROP CONSTRAINT contracts_mode_check;
ALTER TABLE contracts ADD CONSTRAINT contracts_mode_check CHECK (
    billing_mode IN ('api','coding_plan','token_plan','balance','period','seat','hybrid')
);

-- 5. Seat types: token_plan seats (Alibaba Bailian-style token plan seats).
ALTER TABLE seats DROP CONSTRAINT seats_type_check;
ALTER TABLE seats ADD CONSTRAINT seats_type_check CHECK (seat_type IN ('api','coding_plan','token_plan'));

-- 5b. Seat templates: token_plan seats (Alibaba Bailian-style token plan seats).
ALTER TABLE plan_version_seat_templates DROP CONSTRAINT plan_seat_type_check;
ALTER TABLE plan_version_seat_templates ADD CONSTRAINT plan_seat_type_check CHECK (
    seat_type IN ('api','coding_plan','token_plan')
);

-- 6. Align quota ledger priorities with the documented deduction order:
--    seat five_hour(10) -> seat weekly(20) -> seat monthly(30) ->
--    org period_package(40) -> booster(45) -> balance(50).
UPDATE quota_accounts SET priority=40, updated_at=now() WHERE source_type='period_package' AND priority=20;
UPDATE quota_accounts SET priority=50, updated_at=now() WHERE source_type='balance' AND priority=10;

-- 7. Seed the three billing modes for demos and ops validation.
INSERT INTO plans(code,name,description,billing_mode,tier,current_version_no) VALUES
    ('api-paygo','API 按量付费','充值后按模型单价（元/百万Token）计费','api','standard',1),
    ('coding-basic','Coding Plan 基础版','面向个人开发者的编码订阅，5小时/周/月公平使用','coding_plan','basic',1),
    ('coding-pro','Coding Plan 高级版','更高速率与更高额度的高级编码订阅','coding_plan','advanced',1),
    ('token-basic','Token Plan 基础席位','组织 Token 套餐基础席位，按月发放 credits','token_plan','basic',1),
    ('token-pro','Token Plan 高级席位','组织 Token 套餐高级席位，更高月度额度','token_plan','advanced',1)
ON CONFLICT (code) DO NOTHING;

INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,period_type,price_cny_micro,base_credits,overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,status,reason)
SELECT id,1,'api','standard','monthly',0,0,'reject',20,120,200000,50,'active','seed: api pay-as-you-go'
FROM plans WHERE code='api-paygo'
ON CONFLICT (plan_id,version_no) DO NOTHING;

INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,period_type,price_cny_micro,base_credits,overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,status,reason)
SELECT id,1,'coding_plan','basic','monthly',69000000,0,'booster',5,60,100000,10,'active','seed: coding plan basic'
FROM plans WHERE code='coding-basic'
ON CONFLICT (plan_id,version_no) DO NOTHING;

INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,period_type,price_cny_micro,base_credits,overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,status,reason)
SELECT id,1,'coding_plan','advanced','monthly',199000000,0,'booster',10,240,300000,30,'active','seed: coding plan pro'
FROM plans WHERE code='coding-pro'
ON CONFLICT (plan_id,version_no) DO NOTHING;

INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,period_type,price_cny_micro,base_credits,overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,status,reason)
SELECT id,1,'token_plan','basic','monthly',499000000,0,'organizational_pool',10,120,200000,20,'active','seed: token plan basic seat'
FROM plans WHERE code='token-basic'
ON CONFLICT (plan_id,version_no) DO NOTHING;

INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,period_type,price_cny_micro,base_credits,overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,status,reason)
SELECT id,1,'token_plan','advanced','monthly',999000000,0,'organizational_pool',20,300,500000,40,'active','seed: token plan pro seat'
FROM plans WHERE code='token-pro'
ON CONFLICT (plan_id,version_no) DO NOTHING;

-- Coding Plan seat fair-use windows: five-hour / weekly / monthly credits.
INSERT INTO plan_version_seat_templates(plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,weekly_credits,monthly_credits,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy)
SELECT pv.id,'coding_plan','chat',100000,500000,2000000,5,60,100000,10,'booster'
FROM plan_versions pv JOIN plans p ON p.id=pv.plan_id WHERE p.code='coding-basic'
ON CONFLICT (plan_version_id,seat_type) DO NOTHING;

INSERT INTO plan_version_seat_templates(plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,weekly_credits,monthly_credits,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy)
SELECT pv.id,'coding_plan','chat',300000,1500000,6000000,10,240,300000,30,'booster'
FROM plan_versions pv JOIN plans p ON p.id=pv.plan_id WHERE p.code='coding-pro'
ON CONFLICT (plan_version_id,seat_type) DO NOTHING;

-- Token Plan seats: monthly token credits per seat.
INSERT INTO plan_version_seat_templates(plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,weekly_credits,monthly_credits,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy)
SELECT pv.id,'token_plan','chat',0,0,2000000,10,120,200000,20,'organizational_pool'
FROM plan_versions pv JOIN plans p ON p.id=pv.plan_id WHERE p.code='token-basic'
ON CONFLICT (plan_version_id,seat_type) DO NOTHING;

INSERT INTO plan_version_seat_templates(plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,weekly_credits,monthly_credits,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy)
SELECT pv.id,'token_plan','chat',0,0,5000000,20,300,500000,40,'organizational_pool'
FROM plan_versions pv JOIN plans p ON p.id=pv.plan_id WHERE p.code='token-pro'
ON CONFLICT (plan_version_id,seat_type) DO NOTHING;
