-- Inisialisasi database aplikasi "Kantin Kampus".
-- Dijalankan otomatis oleh image postgres saat volume pertama kali dibuat.
CREATE SCHEMA IF NOT EXISTS app;
CREATE SCHEMA IF NOT EXISTS warehouse;

CREATE TABLE IF NOT EXISTS app.students (
    id         text PRIMARY KEY,
    name       text NOT NULL,
    faculty    text NOT NULL,
    email      text NOT NULL,
    phone      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.products (
    id       text PRIMARY KEY,
    name     text NOT NULL,
    category text NOT NULL,
    price    numeric(14,2) NOT NULL CHECK (price > 0),
    stock    integer NOT NULL DEFAULT 0 CHECK (stock >= 0)
);

CREATE TABLE IF NOT EXISTS app.orders (
    id          uuid PRIMARY KEY,
    student_id  text NOT NULL REFERENCES app.students(id),
    product_id  text NOT NULL REFERENCES app.products(id),
    qty         integer NOT NULL CHECK (qty BETWEEN 1 AND 20),
    unit_price  numeric(14,2) NOT NULL,
    amount      numeric(14,2) NOT NULL CHECK (amount > 0),
    status      text NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','paid','failed')),
    event_id    uuid NOT NULL UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.payments (
    id         uuid PRIMARY KEY,
    order_id   uuid NOT NULL UNIQUE REFERENCES app.orders(id),
    amount     numeric(14,2) NOT NULL CHECK (amount > 0),
    method     text NOT NULL CHECK (method IN ('qris','ewallet','card')),
    status     text NOT NULL CHECK (status IN ('completed','failed')),
    event_id   uuid NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.inventory_movements (
    id         uuid PRIMARY KEY,
    order_id   uuid UNIQUE,
    product_id text NOT NULL REFERENCES app.products(id),
    delta      integer NOT NULL,
    reason     text NOT NULL,
    event_id   uuid NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.audit_log (
    id         bigserial PRIMARY KEY,
    actor      text NOT NULL,
    action     text NOT NULL,
    entity     text NOT NULL,
    payload    jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_orders_created ON app.orders (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_orders_student ON app.orders (student_id);
CREATE INDEX IF NOT EXISTS idx_payments_created ON app.payments (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_created ON app.audit_log (created_at DESC);

INSERT INTO app.products (id, name, category, price, stock) VALUES
    ('PRD-001', 'Nasi Ayam Geprek',   'makanan',  18000, 120),
    ('PRD-002', 'Nasi Rendang',       'makanan',  22000,  90),
    ('PRD-003', 'Mie Ayam Bakso',     'makanan',  15000, 100),
    ('PRD-004', 'Es Teh Manis',       'minuman',   5000, 300),
    ('PRD-005', 'Kopi Susu Gula Aren','minuman',  12000, 150),
    ('PRD-006', 'Roti Bakar Keju',    'snack',    10000,  80)
ON CONFLICT (id) DO NOTHING;

INSERT INTO app.students (id, name, faculty, email, phone) VALUES
    ('STU001', 'Shanaya Balghis Riyona', 'Teknik Informatika', 'shanaya@student.ac.id', '081200000001'),
    ('STU002', 'Thoriqurrahman Akrami',  'Teknik Informatika', 'thoriq@student.ac.id',  '081200000002'),
    ('STU003', 'Nadia Putri',            'Sistem Informasi',   'nadia@student.ac.id',   '081200000003'),
    ('STU004', 'Rizky Pratama',          'Teknik Komputer',    'rizky@student.ac.id',   '081200000004')
ON CONFLICT (id) DO NOTHING;
