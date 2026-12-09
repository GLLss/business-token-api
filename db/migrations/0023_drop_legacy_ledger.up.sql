-- P0-2: the pre-0012 billing stack has no writers anymore. The canonical
-- ledger is usage_requests / billing_transactions / quota_accounts /
-- quota_frozen_records / outbox_events. Governance queries were switched to
-- the canonical tables in the same release.

DROP TABLE IF EXISTS compensation_tasks;
DROP TABLE IF EXISTS frozen_reservations;
DROP TABLE IF EXISTS ledger_entries;
DROP TABLE IF EXISTS usage_outbox;
DROP TABLE IF EXISTS usage_events;
