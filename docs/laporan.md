# Laporan Proyek Terintegrasi — Kantin Kampus (Distributed Systems & Data Engineering)

**Mata Kuliah:** Distributed Systems (SISTER) & Data Engineering  
**Kelompok:** 10  
**Anggota:**
- Shanaya Balghis Riyona — 241552010012
- Thoriqurrahman Akrami — 241552010014

**Judul:** Kantin Kampus: Platform Microservices Go dengan Distributed Tracing, Audit Trail Append-Only, dan Pipeline Lakehouse Medallion pada Tiga Node

---

## Abstrak

Laporan ini mendokumentasikan perancangan dan implementasi platform **Kantin Kampus** yang mengintegrasikan arsitektur *microservices* terdistribusi (Distributed Systems / SISTER) dengan *data pipeline* berbasis arsitektur Medallion (Data Engineering). Pada sisi operasional, sistem terdiri atas frontend **Next.js (TypeScript + Tailwind CSS)**, **API Gateway (Go)**, serta lima layanan backend **Go** yang sepenuhnya terisolasi (*Order*, *Payment*, *Inventory*, *Notification*, dan *Audit*), masing-masing dengan basis data PostgreSQL terpisah (`order_db`, `payment_db`, `inventory_db`, `notification_db`, `audit_db`). Komunikasi asinkron menggunakan **NATS JetStream** dengan pola *Transactional Outbox* dan *Saga choreography*. Observabilitas lintas layanan dicapai melalui **OpenTelemetry (W3C Trace Context)** yang diekspor ke **Jaeger**, *structured JSON logging*, serta layanan audit *append-only* yang dilindungi hak akses database dan trigger PostgreSQL. Pada sisi analitik, seluruh event pada stream `KANTIN` (`kantin.>`) ditangkap oleh *ingestor* ke MinIO **Bronze**, diolah oleh **Apache Airflow** melalui **Silver** (deduplikasi `event_id`, penyamaran PII SHA-256), lima pengujian **Data Quality** yang menghentikan pembaruan jika gagal, serta **Gold** *star schema* dan deteksi anomali **Isolation Forest** di **Streamlit**. Seluruh platform dikemas ke dalam tiga file Docker Compose (`compose.node1.yaml`, `compose.node2.yaml`, `compose.node3.yaml`).

---

## 1. Pendahuluan & Tujuan

Sistem pemesanan kantin kampus memerlukan keandalan transaksi operasional sekaligus keterlacakan analitik. Pemisahan kedua kebutuhan ini pada satu domain bisnis menjawab dua tantangan utama:

1. **Tantangan Distributed Systems (SISTER):**
   - Menghindari *shared database* antar-layanan dengan isolasi basis data per *microservice*.
   - Menjamin keandalan konsistensi event melalui *Transactional Outbox*, *idempotency key*, dan *durable pull consumer* NATS JetStream.
   - Menyediakan *end-to-end distributed tracing* (Frontend → Gateway → Order → NATS → Payment → Inventory → Notification) di Jaeger.
   - Menyediakan *append-only audit trail* yang terpisah dari *technical log* dan tidak dapat diubah/dihapus oleh akun aplikasi.
2. **Tantangan Data Engineering:**
   - Menangkap event transaksi secara *non-blocking* ke lapisan **Bronze** MinIO.
   - Membersihkan, menyamarkan PII (*pseudonymization*), dan mendeduplikasi data pada lapisan **Silver**.
   - Menegakkan lima uji kualitas data (`not_null`, `unique`, `range`, `referential_integrity`, `freshness`) sebagai gerbang sebelum pembaruan **Gold** dan **PostgreSQL Data Warehouse** (`warehouse_db`).
   - Menjawab empat pertanyaan bisnis pada dashboard Streamlit serta mendeteksi anomali transaksi menggunakan **Isolation Forest**.

---

## 2. Arsitektur Tiga Node

![Arsitektur 3 Node](architecture.png)

| Node | Peran | Komponen | Port |
|---|---|---|---|
| **Node 1** | *Operational Entry* | Next.js (`web`), Go API Gateway (`gateway`), Order Service (`order`), `order_db`, NATS JetStream, Python Ingestor | `3000, 8080, 8001, 5432, 4222, 8222` |
| **Node 2** | *Processing & Data Platform* | Payment (`8002`), Inventory (`8003`), Notification (`8004`), Audit (`8005`), `ops-postgres` (5 DB terpisah), MinIO, Apache Airflow, `airflow-db` | `8002–8005, 5432, 9000, 9001, 8081` |
| **Node 3** | *Analytics & Observability* | Jaeger All-in-One (`16686`, OTLP `4317/4318`), Streamlit Dashboard (`8501`) | `16686, 4317, 4318, 8501` |

---

## 3. Arsitektur Microservices (Go) & Isolasi Database

Setiap layanan memiliki modul data access sendiri dan kredensial PostgreSQL yang hanya memiliki izin terhadap basis datanya sendiri:

1. **API Gateway (`services/gateway`):** *stateless*, memvalidasi token JWT (`HS256`), memeriksa peran (`student` vs `admin`), meneruskan `X-Request-ID` dan `traceparent`, menerapkan batas waktu (`8s`), serta menyediakan `/healthz` yang memeriksa status seluruh layanan hilir secara paralel.
2. **Order Service (`services/order` → `order_db`):** mengelola pengguna, katalog menu, dan checkout dengan `Idempotency-Key`. Pesanan disimpan bersama baris `outbox_events` (`kantin.order.created`) dalam satu transaksi ACID. Order Service juga mengonsumsi `kantin.payment.completed`, `kantin.payment.failed`, dan `kantin.inventory.updated` untuk memperbarui status order dan proyeksi stok.
3. **Payment Service (`services/payment` → `payment_db`):** mengonsumsi `kantin.order.created`, mendukung simulasi metode `qris`, `ewallet`, dan `card`, memakai tabel `processed_events` dan constraint `UNIQUE (order_id)` untuk mencegah pembayaran ganda, lalu menerbitkan `kantin.payment.completed` atau `kantin.payment.failed`.
4. **Inventory Service (`services/inventory` → `inventory_db`):** mengonsumsi `kantin.payment.completed` saja (sehingga pembayaran gagal tidak mengurangi stok), mencegah pengurangan stok ganda melalui `processed_events` + `UNIQUE (order_id)`, lalu menerbitkan `kantin.inventory.updated`. Penyesuaian stok oleh admin dipublikasikan ke `kantin.inventory.adjusted` agar tidak mengganggu aturan *referential integrity* penjualan pada Silver/DQ.
5. **Notification Service (`services/notification` → `notification_db`):** konsumen asinkron atas `kantin.payment.completed` dan `kantin.payment.failed`, menyimpan status pengiriman (`sent`/`failed`) dan riwayat pesan kepada mahasiswa.
6. **Audit Service (`services/audit` → `audit_db`):** menerima record audit (`audit_id`, `actor_id`, `actor_role`, `action`, `entity_type`, `entity_id`, `before_data`, `after_data`, `source_ip`, `request_id`, `trace_id`, `occurred_at`, `result`). Akun DB `audit_writer` hanya diberi `SELECT, INSERT` (`REVOKE UPDATE, DELETE, TRUNCATE`) dan diperkuat trigger `BEFORE UPDATE OR DELETE`. API `PUT`/`PATCH`/`DELETE` ditolak dengan HTTP `405 Method Not Allowed`. Audit Service juga mempublikasikan `kantin.audit.recorded` ke NATS agar terekam di Data Lake.

---

## 4. Distributed Tracing & Frontend Next.js

- **OpenTelemetry & Jaeger:** setiap request dari Frontend Next.js (`frontend/web/src/lib/api.ts`) membangkitkan header W3C `traceparent` dan `X-Request-ID`. Gateway dan seluruh service Go mengekstrak/menginjeksikan konteks ini baik melalui HTTP header (`propagation.HeaderCarrier`) maupun NATS message header (`propagation.MapCarrier`), serta mencatat `trace_id` dan `request_id` di setiap log JSON `slog`.
- **Frontend Next.js:** dibangun dengan App Router, TypeScript, dan Tailwind CSS (tema terang/gelap, responsif, bahasa Indonesia) mencakup 13 halaman: Login, Dashboard Mahasiswa, Katalog Menu, Detail Produk, Keranjang, Checkout, Riwayat Pesanan, Detail Transaksi, Status Pembayaran, Dashboard Admin, Manajemen Produk, Manajemen Stok, dan Riwayat Audit.

---

## 5. Pipeline Data Engineering (Medallion + DQ + ML)

1. **Ingestion (`ingestion/ingestor.py`):** menarik seluruh event `kantin.>` dengan consumer durable `ingestor`, menulis batch JSONL terkompresi gzip (`_ingested_at`, `_source`, `_batch_id`) beserta manifest ke MinIO `bronze/events/`.
2. **Silver (`transform/silver.py`):** menstandarkan skema `orders`, `payments`, `inventory`, dan `audit` (termasuk dukungan backward-compatible untuk `kantin.audit.recorded`, `trace_id`, dan `request_id`), mendeduplikasi berdasarkan `event_id`, dan menyamarkan `student_id` menjadi `student_key` (SHA-256 + `PII_SALT`).
3. **Lima Uji Kualitas Data (`transform/dq.py`):** `not_null`, `unique`, `range`, `referential_integrity`, `freshness`. Kegagalan satu uji melempar `DQError` sehingga task `build_gold` di DAG Airflow `kantin_medallion` tidak dijalankan.
4. **Gold & Warehouse (`transform/gold.py`):** membentuk `dim_date`, `dim_product`, `dim_student`, `fact_orders`, `fact_inventory`, `sales_daily`, `top_products`, `payment_summary`, `suspicious_activity`, `anomaly_flags`, dan `audit_trail`, lalu memuatnya secara idempoten ke `warehouse.gold_*` di `warehouse_db`.
5. **Anomaly Detection (`transform/ml.py`) & Dashboard (`dashboard/app.py`):** Isolation Forest mengidentifikasi anomali transaksi tingkat mahasiswa dan ditampilkan bersama empat metrik bisnis utama di Streamlit.

---

## 6. Hasil Pengujian Terverifikasi

Pengujian yang telah dijalankan secara nyata di lingkungan pengembang:

1. **Uji Pipeline & Kontrak Integrasi (`python -m unittest discover -s tests -v`):** **8/8 test PASS** (`1.727s`), mencakup:
   - `test_01_silver_masking` s.d. `test_05_dq_fails_on_orphan` pada [tests/test_pipeline.py](file:///d:/UTS-Kelompok10/tests/test_pipeline.py).
   - `test_01_audit_and_adjusted_events_do_not_break_silver_dq_gold`, `test_02_audit_only_bronze_does_not_crash_silver_audit`, dan `test_03_architecture_static_guarantees` pada [tests/test_sister_contracts.py](file:///d:/UTS-Kelompok10/tests/test_sister_contracts.py).
2. **Catatan Eksekusi 3 Node & Go:** kompilasi image Go (`go test ./...`) dan deployment langsung pada 3 VM terpisah belum dijalankan pada mesin pengembang ini karena tidak tersedianya Go SDK dan Docker Engine lokal; verifikasi live 3 node dilakukan memakai [scripts/verify_stack.py](file:///d:/UTS-Kelompok10/scripts/verify_stack.py) dan [docs/runbook-3node.md](file:///d:/UTS-Kelompok10/docs/runbook-3node.md) saat deployment di lingkungan target.
