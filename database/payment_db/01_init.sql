-- Database: payment_db (Node 2)
-- Dimiliki eksklusif oleh Payment Service.

CREATE TABLE IF NOT EXISTS payments (
    id              UUID PRIMARY KEY,
    order_id        UUID NOT NULL UNIQUE,
    student_id      TEXT NOT NULL,
    student_name    TEXT NOT NULL DEFAULT '',
    faculty         TEXT NOT NULL DEFAULT '',
    product_id      TEXT NOT NULL,
    product_name    TEXT NOT NULL DEFAULT '',
    category        TEXT NOT NULL DEFAULT '',
    qty             INTEGER NOT NULL CHECK (qty BETWEEN 1 AND 20),
    amount          NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    method          TEXT NOT NULL CHECK (method IN ('qris', 'ewallet', 'card')),
    status          TEXT NOT NULL CHECK (status IN ('completed', 'failed')),
    failure_reason  TEXT NOT NULL DEFAULT '',
    idempotency_key TEXT UNIQUE,
    event_id        UUID NOT NULL UNIQUE,
    trace_id        TEXT NOT NULL DEFAULT '',
    request_id      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS processed_events (
    event_id     UUID PRIMARY KEY,
    subject      TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS outbox_events (
    id           UUID PRIMARY KEY,
    subject      TEXT NOT NULL,
    payload      JSONB NOT NULL,
    headers      JSONB NOT NULL DEFAULT '{}'::jsonb,
    published_at TIMESTAMPTZ,
    attempts     INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_payments_created ON payments (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_payments_student ON payments (student_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_payment_outbox_unpub ON outbox_events (created_at) WHERE published_at IS NULL;
