-- Database: order_db (Node 1)
-- Dimiliki eksklusif oleh Order Service.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL CHECK (role IN ('student', 'admin')),
    faculty       TEXT NOT NULL DEFAULT 'Umum',
    phone         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS products (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL CHECK (category IN ('makanan', 'minuman', 'snack')),
    price       NUMERIC(14,2) NOT NULL CHECK (price > 0),
    stock       INTEGER NOT NULL DEFAULT 0 CHECK (stock >= 0),
    image_url   TEXT NOT NULL DEFAULT '',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS orders (
    id              UUID PRIMARY KEY,
    student_id      TEXT NOT NULL REFERENCES users(id),
    student_name    TEXT NOT NULL,
    faculty         TEXT NOT NULL,
    product_id      TEXT NOT NULL REFERENCES products(id),
    product_name    TEXT NOT NULL,
    category        TEXT NOT NULL,
    qty             INTEGER NOT NULL CHECK (qty BETWEEN 1 AND 20),
    unit_price      NUMERIC(14,2) NOT NULL CHECK (unit_price > 0),
    amount          NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    payment_method  TEXT NOT NULL DEFAULT 'qris' CHECK (payment_method IN ('qris', 'ewallet', 'card')),
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'failed', 'cancelled')),
    payment_status  TEXT NOT NULL DEFAULT 'pending',
    idempotency_key TEXT UNIQUE,
    event_id        UUID NOT NULL UNIQUE,
    trace_id        TEXT NOT NULL DEFAULT '',
    request_id      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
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

CREATE TABLE IF NOT EXISTS processed_events (
    event_id     UUID PRIMARY KEY,
    subject      TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_orders_student_created ON orders (student_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_orders_created ON orders (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_outbox_unpublished ON outbox_events (created_at) WHERE published_at IS NULL;

INSERT INTO products (id, name, description, category, price, stock, image_url) VALUES
    ('PRD-001', 'Nasi Ayam Geprek',    'Nasi hangat dengan ayam goreng krispi dan sambal bawang pedas.', 'makanan', 18000, 120, '/menu/ayam-geprek.jpg'),
    ('PRD-002', 'Nasi Rendang',        'Nasi putih dengan rendang daging sapi empuk khas Padang.',       'makanan', 22000,  90, '/menu/rendang.jpg'),
    ('PRD-003', 'Mie Ayam Bakso',      'Mie kenyal gurih dengan topping ayam kecap dan bakso sapi.',    'makanan', 15000, 100, '/menu/mie-ayam.jpg'),
    ('PRD-004', 'Es Teh Manis',        'Teh melati dingin menyegarkan dengan gula tebu asli.',          'minuman',  5000, 300, '/menu/es-teh.jpg'),
    ('PRD-005', 'Kopi Susu Gula Aren', 'Espresso house blend dengan susu segar dan gula aren.',         'minuman', 12000, 150, '/menu/kopi-susu.jpg'),
    ('PRD-006', 'Roti Bakar Keju',     'Roti panggang renyah dengan keju cheddar dan susu kental.',     'snack',   10000,  80, '/menu/roti-bakar.jpg')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, name, email, role, faculty, phone) VALUES
    ('STU001', 'Shanaya Balghis Riyona', 'shanaya@student.ac.id', 'student', 'Teknik Informatika', '081200000001'),
    ('STU002', 'Thoriqurrahman Akrami',  'thoriq@student.ac.id',  'student', 'Teknik Informatika', '081200000002'),
    ('STU003', 'Nadia Putri',            'nadia@student.ac.id',   'student', 'Sistem Informasi',   '081200000003'),
    ('STU004', 'Rizky Pratama',          'rizky@student.ac.id',   'student', 'Teknik Komputer',    '081200000004'),
    ('ADM001', 'Pengelola Kantin',       'admin@kantin.ac.id',    'admin',   'Manajemen Kantin',   '081200000099')
ON CONFLICT (id) DO NOTHING;
