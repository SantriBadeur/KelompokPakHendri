# Panduan Lengkap Menjalankan Sistem End-to-End — Kantin Kampus

Dokumen ini menjelaskan **maksud dan cara kerja sistem secara keseluruhan** serta **langkah demi langkah menjalankan platform dari awal hingga seluruh alur end-to-end berjalan** (baik di **1 komputer** untuk uji cepat maupun di **3 komputer/VM** untuk demo resmi SISTER & Data Engineering).

---

## 1. Maksud Sistem & Alur End-to-End

Platform **Kantin Kampus** menyatukan dua sistem dalam satu bisnis yang sama:

1. **Sistem Operasional Terdistribusi (SISTER — Real-time):**
   - Mahasiswa membuka **Web Next.js (`:3000`)**, login, memilih menu, dan melakukan *checkout*.
   - Request masuk ke **API Gateway Go (`:8080`)** yang memvalidasi token JWT, memberi `X-Request-ID`, dan meneruskan **W3C Trace Context (`traceparent`)**.
   - **Order Service (`:8001` → `order_db`)** menyimpan pesanan berstatus `pending`, lalu menerbitkan event `kantin.order.created` ke **NATS JetStream (`:4222`)** melalui *Transactional Outbox*.
   - **Payment Service (`:8002` → `payment_db`)** mengonsumsi `kantin.order.created`, memproses simulasi pembayaran (`qris`/`ewallet`/`card`) secara idempoten, lalu menerbitkan `kantin.payment.completed` atau `kantin.payment.failed`.
   - Jika pembayaran berhasil: **Inventory Service (`:8003` → `inventory_db`)** mengurangi stok sekali saja (*idempotent*) dan menerbitkan `kantin.inventory.updated`. Jika gagal, stok **tidak berkurang**.
   - **Notification Service (`:8004` → `notification_db`)** mengirim notifikasi status pembayaran secara asinkron ke mahasiswa.
   - **Order Service** ikut menerima hasil payment/inventory dari NATS agar status pesanan (`paid`/`failed`) dan tampilan stok katalog ikut terbarui tanpa berbagi database.
   - Setiap aktivitas penting dicatat ke **Audit Service (`:8005` → `audit_db`)** yang bersifat *append-only* (tidak dapat diubah/dihapus) sekaligus dikirim ke NATS sebagai `kantin.audit.recorded`.
   - Seluruh jejak perjalanan satu transaksi direkam oleh **OpenTelemetry** dan dapat dilihat visualisasinya di **Jaeger (`:16686`)**.

2. **Sistem Analitik & Data Lakehouse (Data Engineering — Batch Terjadwal):**
   - Semua event pada stream NATS `KANTIN` (`kantin.>`) ditarik secara *non-blocking* oleh **Python Ingestor** dan disimpan sebagai file `.jsonl.gz` di **MinIO (`:9000`)** folder `bronze/events/`.
   - **Apache Airflow (`:8081`)** menjalankan DAG `kantin_medallion` setiap 5 menit:
     1. **`bronze_to_silver`:** membersihkan tipe data, mendeduplikasi `event_id`, menyamarkan `student_id` menjadi `student_key` (SHA-256), dan menyusun tabel Parquet Silver (`orders`, `payments`, `inventory`, `audit`).
     2. **`data_quality`:** menjalankan **5 uji kualitas** (`not_null`, `unique`, `range`, `referential_integrity`, `freshness`). Jika ada satu uji gagal, proses berhenti dan **Gold tidak diperbarui**.
     3. **`build_gold`:** membentuk *Star Schema* & tabel agregat lalu memuatnya ke **PostgreSQL Data Warehouse (`warehouse_db`)**.
     4. **`ml_anomaly`:** menjalankan **Isolation Forest** untuk mendeteksi transaksi mahasiswa yang mencurigakan.
   - **Dashboard Streamlit (`:8501`)** membaca `warehouse_db` untuk menjawab 4 pertanyaan bisnis serta menampilkan hasil anomali ML.

---

## 2. Mulai dari GitHub (Push & Clone ke Mesin/VM)

### A. Upload Proyek dari Komputer Pengembang ke GitHub (Sekali di Awal)
Jika folder `UTS-Kelompok10` di laptop Anda belum terhubung ke GitHub:

```bash
cd d:\UTS-Kelompok10

# Inisialisasi Git (jika belum ada folder .git)
git init
git branch -M main

# Pastikan .env TIDAK ikut ter-stage (harus sudah di-ignore oleh .gitignore)
git status
git add .
git commit -m "Integrasi Kantin Kampus SISTER (Go + Next.js) dan Data Engineering"

# Hubungkan ke repository GitHub kelompok Anda lalu push
git remote add origin https://github.com/SantriBadeur/KelompokPakHendri.git
git push -u origin main
```

> **Keamanan Git:** File `.env`, `node_modules/`, `.next/`, dan volume data sudah masuk `.gitignore`. Jangan pernah men-commit password atau file `.env` ke GitHub (hanya `.env.example` yang di-push).

### B. Clone dari GitHub ke Mesin Target (1 Mesin atau Ketiga Node)
Pada setiap komputer/VM yang sudah terpasang **Git** dan **Docker + Docker Compose v2**:

```bash
git clone https://github.com/SantriBadeur/KelompokPakHendri.git
cd KelompokPakHendri
```

*(Jika repo sudah pernah di-clone sebelumnya dan ada pembaruan kode, cukup jalankan `git pull origin main` di ketiga node).*

---

## 3. Syarat & Konfigurasi `.env` Sebelum Menjalankan

Pastikan komputer/VM yang akan dipakai menjalankan stack sudah memiliki:
1. **Git**, **Docker**, dan **Docker Compose v2** (`docker compose version`).
2. **File `.env`** yang disalin dari `.env.example` (lakukan di setiap node setelah `git clone`):
   ```bash
   cp .env.example .env
   ```
3. **Generate Fernet Key** untuk Airflow (masukkan hasilnya ke `AIRFLOW_FERNET_KEY` di `.env`):
   ```bash
   python -c "from cryptography.fernet import Fernet; print(Fernet.generate_key().decode())"
   ```
   *(Jika modul `cryptography` belum ada, Anda boleh memakai nilai contoh dari `.env.example` untuk uji lokal, namun untuk produksi/3-node buat key baru).*

> **Penting khusus Windows (jika port `8080` sudah dipakai aplikasi lain):**  
> Pada mesin Windows yang memiliki `AgentService` di port `8080`, ubah mapping port `gateway` di `docker-compose.yml` (atau `compose.node1.yaml`) dari `"8080:8080"` menjadi `"8090:8080"`, serta ubah `NEXT_PUBLIC_API_URL` menjadi `http://localhost:8090` (atau `http://<NODE1_IP>:8090`) sebelum `--build`.

---

## 4. Cara Menjalankan

### Opsi A — Menjalankan di 1 Komputer (Uji Cepat End-to-End)

1. Pastikan Docker Desktop/Engine berjalan.
2. Siapkan `.env` (boleh isi `NODE1_IP=localhost`, `NODE2_IP=localhost`, `NODE3_IP=localhost`, lalu isi seluruh password).
3. Jalankan semua container dengan satu perintah:
   ```bash
   docker compose --env-file .env -f docker-compose.yml up -d --build
   ```
4. Tunggu ±1–2 menit hingga `order-db`, `ops-postgres`, `airflow-init`, dan semua service Go selesai build & healthy:
   ```bash
   docker compose --env-file .env -f docker-compose.yml ps
   ```

---

### Opsi B — Menjalankan di 3 Komputer / 3 VM Berbeda (Deployment Resmi)

1. Salin repository ini dan file `.env` yang **sama persis** ke **ketiga node**.
2. Di `.env`, isi IP LAN asli masing-masing mesin:
   - `NODE1_IP=<IP_MESIN_1>` (Next.js, Gateway, Order, `order_db`, NATS, Ingestor)
   - `NODE2_IP=<IP_MESIN_2>` (Payment, Inventory, Notification, Audit, 5 DB, MinIO, Airflow)
   - `NODE3_IP=<IP_MESIN_3>` (Jaeger, Streamlit Dashboard)
   - `WAREHOUSE_DSN=postgresql://warehouse_svc:<WAREHOUSE_DB_PASSWORD>@<NODE2_IP>:5432/warehouse_db`
3. Buka port firewall sesuai `docs/runbook-3node.md`, lalu nyalakan dengan urutan berikut:
   ```bash
   # 1) Di Node 3 (Jaeger + Dashboard)
   docker compose --env-file .env -f compose.node3.yaml up -d --build

   # 2) Di Node 2 (Payment/Inventory/Notification/Audit + MinIO + Airflow + warehouse_db)
   docker compose --env-file .env -f compose.node2.yaml up -d --build

   # 3) Di Node 1 (Next.js + Gateway + Order + order_db + NATS + Ingestor)
   docker compose --env-file .env -f compose.node1.yaml up -d --build
   ```

---

## 5. Daftar URL & Akun Login

Ganti `<HOST_NODE1>`, `<HOST_NODE2>`, `<HOST_NODE3>` dengan `localhost` (jika Opsi A) atau IP LAN masing-masing node (jika Opsi B):

| Layanan | URL Akses | Keterangan / Akun |
|---|---|---|
| **Web Kantin (Next.js)** | `http://<HOST_NODE1>:3000` | Mahasiswa: `shanaya@student.ac.id` / `mahasiswa123` <br> Admin: `admin@kantin.ac.id` / `admin123` |
| **API Gateway Health** | `http://<HOST_NODE1>:8080/healthz` | Cek status Gateway + 5 microservice backend |
| **MinIO Console** | `http://<HOST_NODE2>:9001` | Sesuai `MINIO_ROOT_USER` & `MINIO_ROOT_PASSWORD` di `.env` |
| **Apache Airflow UI** | `http://<HOST_NODE2>:8081` | Sesuai `AIRFLOW_ADMIN_USER` & `AIRFLOW_ADMIN_PASSWORD` di `.env` |
| **Jaeger Tracing UI** | `http://<HOST_NODE3>:16686` | Tanpa login; untuk melacak span lintas service |
| **Dashboard Streamlit** | `http://<HOST_NODE3>:8501` | Tanpa login; 4 pertanyaan bisnis + ML anomali |

---

## 6. Urutan Pengujian End-to-End (Langkah Demi Langkah)

Setelah semua container `Up`:

### Tahap 1 — Verifikasi Otomatis API, Idempotency, Audit & Jaeger
```bash
GATEWAY_URL=http://<HOST_NODE1>:8080 JAEGER_URL=http://<HOST_NODE3>:16686 python scripts/verify_stack.py
```

### Tahap 2 — Uji Alur SISTER di Browser
1. Buka `http://<HOST_NODE1>:3000/login`, klik akun demo **Mahasiswa (STU001)** → **Masuk ke Aplikasi**.
2. Buka **Katalog Menu**, tambah 1–2 makanan ke keranjang, lalu masuk ke **Checkout**, pilih metode (`QRIS` / `E-Wallet` / `Card`), dan klik **Bayar & Buat Pesanan**.
3. Klik **Pantau Status** (atau buka **Riwayat Pesanan** → **Detail**):
   - Lihat status berubah dari `pending` → `paid` (atau `failed`).
   - Cek ikon lonceng **Notifikasi** di navbar kanan atas.
   - Salin **Trace ID** yang tampil di detail transaksi.
4. Buka **Jaeger UI** (`http://<HOST_NODE3>:16686`), cari **Trace ID** tersebut: akan terlihat satu trace utuh dari `api-gateway` → `order-service` → `nats` → `payment-service` → `inventory-service` → `notification-service`.
5. Logout, lalu login sebagai **Admin (`admin@kantin.ac.id` / `admin123`)**, buka **Riwayat Audit** untuk melihat catatan `before_data`/`after_data` lengkap dengan `trace_id` dan `request_id`.
6. *(Uji Resilience)* Matikan `notification` sementara:
   ```bash
   docker compose --env-file .env -f compose.node2.yaml stop notification
   ```
   Cek `/healthz` (`status: degraded`) lalu buat pesanan baru — transaksi tetap berhasil, dan saat `notification` dinyalakan lagi (`start notification`), event yang tertunda di JetStream otomatis dikirimkan.

### Tahap 3 — Uji Alur Data Engineering
1. Tunggu ±5–10 detik setelah checkout, lalu buka **MinIO Console** (`http://<HOST_NODE2>:9001`), masuk ke bucket `lake/bronze/events/` untuk melihat file `.jsonl.gz` hasil ingestor.
2. Buka **Airflow UI** (`http://<HOST_NODE2>:8081`), aktifkan dan **Trigger DAG** `kantin_medallion`.
3. Tunggu 4 task hijau: `bronze_to_silver` → `data_quality` → `build_gold` → `ml_anomaly`.
4. Buka **Dashboard Streamlit** (`http://<HOST_NODE3>:8501`) untuk melihat penjualan harian, menu terlaris, failure rate metode bayar, dan anomali Isolation Forest.
5. *(Demo Data Quality Gagal)* Suntikkan data yatim dari Node 1, trigger DAG lagi, lihat `data_quality` **FAIL** dan `build_gold` **tidak berjalan**, lalu pulihkan:
   ```bash
   # Suntik event gagal DQ (dari Node 1 via container ingestor)
   docker cp checks/sabotage.py kantin-node1-ingestor-1:/tmp/sabotage.py
   docker exec -e NATS_URL=nats://nats:4222 kantin-node1-ingestor-1 python /tmp/sabotage.py

   # Setelah melihat DAG gagal di Airflow, pulihkan dari Node 2:
   docker exec kantin-node2-airflow-scheduler-1 python /opt/airflow/checks/recover.py
   # Lalu Trigger DAG kantin_medallion sekali lagi
   ```

---

## 7. Uji Logika Pipeline Tanpa Docker (Sudah Terverifikasi Lokal)

Jika hanya ingin memverifikasi transformasi Bronze → Silver → 5 DQ → Gold → ML + kontrak schema event tanpa Docker:
```bash
python -m unittest discover -s tests -v
```
