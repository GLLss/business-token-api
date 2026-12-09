-- Restore the pre-P0 cascade behavior. This intentionally reintroduces the
-- data-loss hazard; only use when rolling back the whole release.
ALTER TABLE usage_requests DROP CONSTRAINT IF EXISTS usage_requests_org_id_fkey;
ALTER TABLE usage_requests ADD CONSTRAINT usage_requests_org_id_fkey
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE usage_requests DROP CONSTRAINT IF EXISTS usage_requests_user_id_fkey;
ALTER TABLE usage_requests ADD CONSTRAINT usage_requests_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE usage_requests DROP CONSTRAINT IF EXISTS usage_requests_api_key_id_fkey;
ALTER TABLE usage_requests ADD CONSTRAINT usage_requests_api_key_id_fkey
    FOREIGN KEY (api_key_id) REFERENCES api_keys(id) ON DELETE CASCADE;

ALTER TABLE billing_transactions DROP CONSTRAINT IF EXISTS billing_transactions_org_id_fkey;
ALTER TABLE billing_transactions ADD CONSTRAINT billing_transactions_org_id_fkey
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE billing_transactions DROP CONSTRAINT IF EXISTS billing_transactions_user_id_fkey;
ALTER TABLE billing_transactions ADD CONSTRAINT billing_transactions_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

ALTER TABLE request_logs DROP CONSTRAINT IF EXISTS request_logs_user_id_fkey;
ALTER TABLE request_logs ADD CONSTRAINT request_logs_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE request_logs DROP CONSTRAINT IF EXISTS request_logs_api_key_id_fkey;
ALTER TABLE request_logs ADD CONSTRAINT request_logs_api_key_id_fkey
    FOREIGN KEY (api_key_id) REFERENCES api_keys(id) ON DELETE CASCADE;

ALTER TABLE quota_accounts DROP CONSTRAINT IF EXISTS quota_accounts_org_id_fkey;
ALTER TABLE quota_accounts ADD CONSTRAINT quota_accounts_org_id_fkey
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE quota_frozen_records DROP CONSTRAINT IF EXISTS quota_frozen_records_org_id_fkey;
ALTER TABLE quota_frozen_records ADD CONSTRAINT quota_frozen_records_org_id_fkey
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;

ALTER TABLE billing_orders DROP CONSTRAINT IF EXISTS billing_orders_user_id_fkey;
ALTER TABLE billing_orders ADD CONSTRAINT billing_orders_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

ALTER TABLE reconciliation_differences ALTER COLUMN user_id SET NOT NULL;
