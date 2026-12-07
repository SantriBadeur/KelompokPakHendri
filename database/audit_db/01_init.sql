-- Database: audit_db (Node 2)
-- Append-only audit trail. User aplikasi (audit_writer) tidak memiliki hak UPDATE atau DELETE.

CREATE TABLE IF NOT EXISTS audit_records (
    audit_id    UUID PRIMARY KEY,
    actor_id    TEXT NOT NULL,
    actor_role  TEXT NOT NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    before_data JSONB,
    after_data  JSONB,
    source_ip   TEXT NOT NULL DEFAULT '',
    request_id  TEXT NOT NULL DEFAULT '',
    trace_id    TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    result      TEXT NOT NULL CHECK (result IN ('success', 'failure', 'denied'))
);

CREATE INDEX IF NOT EXISTS idx_audit_occurred ON audit_records (occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_records (actor_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_records (entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_audit_trace ON audit_records (trace_id);

-- Defense-in-depth trigger: mencegah UPDATE maupun DELETE di tingkat database engine
CREATE OR REPLACE FUNCTION prevent_audit_mutation()
RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_records is append-only: % is prohibited', TG_OP;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_no_update ON audit_records;
CREATE TRIGGER trg_audit_no_update
    BEFORE UPDATE OR DELETE ON audit_records
    FOR EACH ROW EXECUTE FUNCTION prevent_audit_mutation();
