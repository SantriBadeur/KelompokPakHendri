-- Database: inventory_db (Node 2)
-- Dimiliki eksklusif oleh Inventory Service.

CREATE TABLE IF NOT EXISTS stock_items (
    product_id   TEXT PRIMARY KEY,
    product_name TEXT NOT NULL,
    category     TEXT NOT NULL,
    stock        INTEGER NOT NULL DEFAULT 0 CHECK (stock >= 0),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS inventory_movements (
    id           UUID PRIMARY KEY,
    order_id     UUID UNIQUE,
    product_id   TEXT NOT NULL REFERENCES stock_items(product_id),
    product_name TEXT NOT NULL DEFAULT '',
    category     TEXT NOT NULL DEFAULT '',
    delta        INTEGER NOT NULL,
    stock_after  INTEGER NOT NULL CHECK (stock_after >= 0),
    reason       TEXT NOT NULL,
    event_id     UUID NOT NULL UNIQUE,
    trace_id     TEXT NOT NULL DEFAULT '',
    request_id   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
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

CREATE INDEX IF NOT EXISTS idx_inv_movements_created ON inventory_movements (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inv_movements_product ON inventory_movements (product_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inv_outbox_unpub ON outbox_events (created_at) WHERE published_at IS NULL;

INSERT INTO stock_items (product_id, product_name, category, stock) VALUES
    ('PRD-001', 'Nasi Ayam Geprek',    'makanan', 120),
    ('PRD-002', 'Nasi Rendang',        'makanan',  90),
    ('PRD-003', 'Mie Ayam Bakso',      'makanan', 100),
    ('PRD-004', 'Es Teh Manis',        'minuman', 300),
    ('PRD-005', 'Kopi Susu Gula Aren', 'minuman', 150),
    ('PRD-006', 'Roti Bakar Keju',     'snack',    80)
ON CONFLICT (product_id) DO NOTHING;
