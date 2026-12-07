-- Database: notification_db (Node 2)
-- Dimiliki eksklusif oleh Notification Service.

CREATE TABLE IF NOT EXISTS notifications (
    id           UUID PRIMARY KEY,
    event_id     UUID NOT NULL UNIQUE,
    order_id     UUID,
    student_id   TEXT NOT NULL,
    channel      TEXT NOT NULL DEFAULT 'in_app',
    title        TEXT NOT NULL,
    message      TEXT NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('sent', 'failed')),
    error_detail TEXT NOT NULL DEFAULT '',
    trace_id     TEXT NOT NULL DEFAULT '',
    request_id   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS processed_events (
    event_id     UUID PRIMARY KEY,
    subject      TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_notifications_student ON notifications (student_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_created ON notifications (created_at DESC);
