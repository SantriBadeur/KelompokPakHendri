# Kantin Kampus — Distributed Microservices and End-to-End Data Engineering Platform

Platform terintegrasi untuk dua mata kuliah: **Distributed Systems (SISTER)** dan **Data Engineering**, dibangun di atas satu domain bisnis **Kantin Kampus** dan dijalankan pada **3 node** berbeda menggunakan Docker Compose.

Kelompok 10:
- **Shanaya Balghis Riyona** — 241552010012
- **Thoriqurrahman Akrami** — 241552010014

![Arsitektur 3 Node](docs/architecture.png)

---

## 1. Deskripsi Proyek & Tujuan Sistem

Platform ini menyatukan:
1. **Sistem Microservices Operasional (SISTER):** frontend Next.js + TypeScript + Tailwind CSS, API Gateway (Go), lima backend microservices Go (`order`, `payment`, `inventory`, `notification`, `audit`) dengan database PostgreSQL terpisah, autentikasi JWT, *distributed tracing* OpenTelemetry → Jaeger, *structured JSON logging*, dan *append-only audit trail*.
2. **Data Engineering Lakehouse Pipeline:** NATS JetStream (`KANTIN`, `kantin.>`), Python Ingestor ke MinIO **Bronze**, orkestrasi Apache Airflow (`kantin_medallion`) menuju **Silver** (deduplikasi + masking PII), **5 uji Data Quality** (menghentikan Gold saat gagal), **Gold** Star Schema + tabel agregat di PostgreSQL Data Warehouse, **Isolation Forest** anomaly detection, dan dashboard **Streamlit**.

## 2. Teknologi yang Digunakan

| Lapisan | Teknologi |
|---|---|
| Frontend | Next.js 15, TypeScript, Tailwind CSS, Lucide Icons |
| Backend Services | Go 1.23 (`net/http`), `pgx/v5`, `nats.go`, `golang-jwt/jwt/v5`, `bcrypt` |
| Database Operasional | PostgreSQL 16 (5 DB terpisah: `order_db`, `payment_db`, `inventory_db`, `notification_db`, `audit_db`) |
| Message Broker | NATS JetStream (`KANTIN`, subject `kantin.>`) |
| Observability | OpenTelemetry (W3C Trace Context + OTLP HTTP), Jaeger All-in-One, JSON `slog` |
| Data Lake & Warehouse | MinIO (S3-compatible), Apache Parquet, PostgreSQL `warehouse_db` |
| ETL & Kualitas Data | Python, Pandas, PyArrow, Apache Airflow 2.10, Scikit-Learn (Isolation Forest) |
| Visualisasi Analitik | Streamlit, Plotly |

## 3. Arsitektur & Pembagian 3 Node

| Node | Komponen | Port Utama |
|---|---|---|
| **Node 1 (Operational Entry)** | Next.js (`web`), Go API Gateway (`gateway`), Order Service (`order`), `order_db`, NATS JetStream, Python Ingestor | `3000`, `8080`, `8001`, `5432`, `4222`, `8222` |
| **Node 2 (Processing & Data Platform)** | Payment, Inventory, Notification, Audit Service + DB terpisah (`payment_db`, `inventory_db`, `notification_db`, `audit_db`), `warehouse_db`, MinIO, Apache Airflow | `8002`, `8003`, `8004`, `8005`, `5432`, `9000`, `9001`, `8081` |
| **Node 3 (Analytics & Observability)** | Jaeger UI + OTLP Receiver, Streamlit Dashboard | `16686`, `4317`, `4318`, `8501` |

## 4. Daftar Microservices & Database Terpisah

1. **API Gateway (`services/gateway`, port `8080`):** stateless; validasi Bearer JWT, RBAC (`student`/`admin`), propagasi `X-Request-ID` & W3C `traceparent`, timeout 8s, dan agregasi `/healthz`. Tidak menyimpan business logic maupun koneksi DB.
2. **Order Service (`services/order`, port `8001`, DB: `order_db`):** login/logout, katalog produk, checkout (`Idempotency-Key`), transactional outbox `kantin.order.created`, serta sinkronisasi status pesanan & proyeksi stok dari event NATS.
3. **Payment Service (`services/payment`, port `8002`, DB: `payment_db`):** konsumen `kantin.order.created` (durable `payment-svc`), mendukung `qris`, `ewallet`, `card`, deduplikasi `event_id` & `order_id`, menerbitkan `kantin.payment.completed` / `kantin.payment.failed`.
4. **Inventory Service (`services/inventory`, port `8003`, DB: `inventory_db`):** konsumen `kantin.payment.completed` (durable `inventory-svc`), mengurangi stok secara idempoten (tidak berkurang dua kali pada redelivery maupun saat pembayaran gagal), menerbitkan `kantin.inventory.updated`. Penyesuaian stok admin memakai `kantin.inventory.adjusted`.
5. **Notification Service (`services/notification`, port `8004`, DB: `notification_db`):** konsumen async `kantin.payment.completed` & `kantin.payment.failed`, menyimpan riwayat & status notifikasi.
6. **Audit Service (`services/audit`, port `8005`, DB: `audit_db`):** layanan *append-only* dengan role PostgreSQL `audit_writer` yang hanya diberi `SELECT, INSERT` (ditambah trigger `BEFORE UPDATE OR DELETE`), menolak `PUT`/`PATCH`/`DELETE` (HTTP 405), dan menerbitkan `kantin.audit.recorded` ke NATS.

## 5. Alur Bisnis End-to-End (Saga Event-Driven)

1. Mahasiswa login di Next.js (`POST /api/v1/auth/login`) → Gateway → Order Service → Audit Service mencatat `user.login`.
2. Mahasiswa memilih menu di Katalog, mengisi Keranjang, lalu Checkout (`POST /api/v1/orders` + `Idempotency-Key` + `traceparent` + `X-Request-ID`).
3. Order Service menyimpan pesanan `pending` + `outbox_events` dalam satu transaksi, mempublikasikan `kantin.order.created` beserta header trace, dan mengirim audit `order.created`.
4. Payment Service mengonsumsi `kantin.order.created`, memproses pembayaran simulasi, dan mempublikasikan `kantin.payment.completed` atau `kantin.payment.failed`.
5. Jika `completed`: Inventory Service mengurangi stok (`kantin.inventory.updated`), Order Service mengubah status pesanan menjadi `paid`, Notification Service mengirim notifikasi berhasil.
6. Jika `failed`: stok tidak berkurang, Order Service memperbarui status `failed`, Notification Service mengirim notifikasi gagal.
7. Seluruh span HTTP dan NATS terekam di Jaeger (`http://<NODE3_IP>:16686`) dengan `trace_id` yang sama.

## 6. Kontrak API & Event NATS

- **OpenAPI Gateway:** lihat [contracts/openapi/gateway.yaml](contracts/openapi/gateway.yaml).
- **Skema Event NATS (`KANTIN`, `kantin.>`):** lihat [contracts/events/](contracts/events).
  - Seluruh event membawa `event_id`, `subject`, `occurred_at`, `producer`, `trace_id`, `request_id`, `data` serta header NATS `traceparent`, `tracestate`, `X-Request-ID`, `Nats-Msg-Id`.
  - Event lama (`kantin.order.created`, `kantin.payment.completed`, `kantin.payment.failed`, `kantin.inventory.updated`) mempertahankan seluruh field wajib untuk Silver tanpa *breaking change*.

## 7. Distributed Tracing & Audit Trail

- **Distributed Tracing:** W3C Trace Context (`traceparent`) dibangkitkan dari frontend/gateway, diteruskan ke seluruh HTTP upstream dan NATS message headers, lalu diekspor via OTLP HTTP (`:4318`) ke Jaeger di Node 3. Log JSON setiap service menyertakan `trace_id` dan `request_id`.
- **Audit Trail:** terpisah dari technical log di `audit_db.audit_records` (`audit_id`, `actor_id`, `actor_role`, `action`, `entity_type`, `entity_id`, `before_data`, `after_data`, `source_ip`, `request_id`, `trace_id`, `occurred_at`, `result`). User `audit_writer` dibatasi haknya di [database/audit_db/02_permissions.sql](database/audit_db/02_permissions.sql) dan dijaga trigger di [database/audit_db/01_init.sql](database/audit_db/01_init.sql).

## 8. Data Pipeline (Ingestion → Bronze → Silver → DQ → Gold → ML → Dashboard)

1. **Ingestion ([ingestion/ingestor.py](ingestion/ingestor.py)):** durable consumer `ingestor` pada `kantin.>` menulis batch `.jsonl.gz` + manifest ke `s3://lake/bronze/events/`.
2. **Silver ([transform/silver.py](transform/silver.py)):** menstandarkan tipe, deduplikasi `event_id`, masking PII (`student_id` → `student_key` SHA-256), serta memetakan `silver/orders`, `silver/payments`, `silver/inventory`, dan `silver/audit` (termasuk `trace_id` & `request_id`).
3. **5 Uji Data Quality ([transform/dq.py](transform/dq.py)):** `not_null`, `unique`, `range`, `referential_integrity`, `freshness`. Kegagalan satu uji melempar `DQError` dan **menghentikan** task `build_gold`.
4. **Gold ([transform/gold.py](transform/gold.py)):** star schema (`dim_date`, `dim_product`, `dim_student`, `fact_orders`, `fact_inventory`), agregat bisnis (`sales_daily`, `top_products`, `payment_summary`, `suspicious_activity`), plus `audit_trail` (grain: 1 baris per audit/event `event_id`) dimuat idempoten ke `warehouse.gold_*`.
5. **Machine Learning ([transform/ml.py](transform/ml.py)):** `IsolationForest` mendeteksi perilaku transaksi mahasiswa anomali (`gold_anomaly_flags`).
6. **Dashboard ([dashboard/app.py](dashboard/app.py)):** menjawab 4 pertanyaan bisnis (penjualan harian, menu terlaris, failure rate metode bayar, aktivitas mencurigakan & anomali ML).

## 9. Instalasi & Deployment 3 Node

Lihat panduan lengkap port, firewall, dan troubleshooting di [docs/runbook-3node.md](docs/runbook-3node.md).

```bash
cp .env.example .env
# Edit NODE1_IP, NODE2_IP, NODE3_IP dan seluruh password/secret di ketiga node
```

Jalankan masing-masing 1 perintah per node (urutan disarankan: Node 3 → Node 2 → Node 1, atau Node 2 & 3 lebih dulu sebelum Node 1):

```bash
# Node 3 (Jaeger + Dashboard)
docker compose --env-file .env -f compose.node3.yaml up -d --build

# Node 2 (Payment/Inventory/Notification/Audit + MinIO + Airflow + warehouse_db)
docker compose --env-file .env -f compose.node2.yaml up -d --build

# Node 1 (Next.js + Gateway + Order + order_db + NATS + Ingestor)
docker compose --env-file .env -f compose.node1.yaml up -d --build
```

Untuk uji lokal satu mesin: `docker compose --env-file .env -f docker-compose.yml up -d --build`.

Akses aplikasi:
- Web Kantin (Next.js): `http://<NODE1_IP>:3000` (Akun demo: `shanaya@student.ac.id` / `mahasiswa123` dan `admin@kantin.ac.id` / `admin123`)
- API Gateway Health: `http://<NODE1_IP>:8080/healthz`
- MinIO Console: `http://<NODE2_IP>:9001`
- Airflow Web UI: `http://<NODE2_IP>:8081`
- Jaeger UI: `http://<NODE3_IP>:16686`
- Streamlit Dashboard: `http://<NODE3_IP>:8501`

## 10. Pengujian & Demo

- **Uji lokal Data Engineering & kontrak integrasi (tanpa Docker):**
  ```bash
  python -m unittest discover -s tests -v
  ```
- **Uji modul Go (di mesin yang memiliki Go 1.23+):**
  ```bash
  go test ./...
  ```
- **Build Next.js:**
  ```bash
  cd frontend/web && npm install && npm run build
  ```
- **Verifikasi live stack SISTER (setelah Docker aktif):**
  ```bash
  GATEWAY_URL=http://<NODE1_IP>:8080 JAEGER_URL=http://<NODE3_IP>:16686 python scripts/verify_stack.py
  ```
- **Demo Skenario Kegagalan Data Quality:**
  ```bash
  # Dari Node 1 (injeksi event yatim ke NATS melalui container ingestor yang memiliki nats-py)
  docker cp checks/sabotage.py kantin-node1-ingestor-1:/tmp/sabotage.py
  docker exec -e NATS_URL=nats://nats:4222 kantin-node1-ingestor-1 python /tmp/sabotage.py

  # Trigger DAG kantin_medallion di Airflow -> data_quality FAIL, build_gold tidak berjalan.
  # Pemulihan dari Node 2:
  docker exec kantin-node2-airflow-scheduler-1 python /opt/airflow/checks/recover.py
  ```

## 11. Struktur Repository

```text
UTS-Kelompok10/
├── frontend/web/       Next.js + TypeScript + Tailwind CSS (13 halaman)
├── services/           6 microservices Go (gateway, order, payment, inventory, notification, audit)
├── shared/             Go packages (observability, messaging, middleware, auditclient, db)
├── contracts/          JSON schemas event NATS & OpenAPI Gateway
├── database/           SQL init terpisah per database + permission append-only audit_db
├── observability/      Dokumentasi & konfigurasi Jaeger
├── nats/               Konfigurasi JetStream
├── ingestion/          NATS -> MinIO Bronze ingestor
├── transform/          Bronze -> Silver -> 5 DQ -> Gold -> ML
├── dags/               Airflow DAG kantin_medallion
├── checks/             CLI DQ, sabotage, recover
├── dashboard/          Streamlit analytics dashboard
├── tests/              Unit & integration contract tests
├── scripts/            Diagram arsitektur, build PDF/paper, verify_stack.py
├── docs/               Runbook, laporan, paper IEEE Access, checklist bukti
├── compose.node1.yaml / compose.node2.yaml / compose.node3.yaml / docker-compose.yml
└── .env.example / AI-USAGE.md / DIVISION.md
```

## 12. Catatan Kejujuran Status Eksekusi

Pengujian lokal pada mesin pengembang saat ini memvalidasi Python Data Engineering & kontrak integrasi (`tests/test_pipeline.py`, `tests/test_sister_contracts.py`) serta build Next.js. Karena Go SDK dan Docker Engine tidak terpasang di mesin ini, kompilasi container Go, `go test ./...`, serta eksekusi live **3 node** beserta pengambilan screenshot asli Jaeger/Airflow/Streamlit dilakukan di lingkungan VM/komputer kelompok sesuai [docs/EVIDENCE-CHECKLIST.md](docs/EVIDENCE-CHECKLIST.md).
