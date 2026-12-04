CREATE TABLE balances (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    cash_credits BIGINT NOT NULL DEFAULT 0 CHECK (cash_credits >= 0),
    grant_credits BIGINT NOT NULL DEFAULT 0 CHECK (grant_credits >= 0),
    frozen_credits BIGINT NOT NULL DEFAULT 0 CHECK (frozen_credits >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE usage_events (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    settled_at TIMESTAMPTZ,
    CONSTRAINT usage_events_status_check CHECK (status IN ('pending','settled','failed'))
);

CREATE TABLE usage_outbox (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT NOT NULL UNIQUE,
    topic TEXT NOT NULL,
    payload JSONB NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ledger_entries (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entry_type TEXT NOT NULL CHECK (entry_type IN ('debit','release')),
    credits BIGINT NOT NULL CHECK (credits >= 0),
    balance_after BIGINT NOT NULL CHECK (balance_after >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE frozen_reservations (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL UNIQUE,
    event_id TEXT,
    credits BIGINT NOT NULL CHECK (credits > 0),
    status TEXT NOT NULL DEFAULT 'held',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT frozen_reservations_status_check CHECK (status IN ('held','settled','released','expired'))
);

CREATE TABLE compensation_tasks (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT,
    operation TEXT NOT NULL,
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT compensation_tasks_status_check CHECK (status IN ('pending','completed','failed'))
);

CREATE INDEX usage_events_user_created_idx ON usage_events(user_id, created_at DESC);
CREATE INDEX usage_outbox_unpublished_idx ON usage_outbox(published_at, id) WHERE published_at IS NULL;
CREATE INDEX frozen_reservations_expiry_idx ON frozen_reservations(expires_at) WHERE status = 'held';

INSERT INTO balances(user_id, cash_credits, grant_credits)
SELECT id, 10000000, 2000000 FROM users;
