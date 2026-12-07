# Runbook Deployment 3 Node (SISTER + Data Engineering)

## 1. Topologi dan IP

| Node | Peran | IP Contoh | Port Dibuka di Firewall |
|---|---|---|---|
| **Node 1** | Next.js Web + Go API Gateway + Order Service + `order_db` + NATS + Ingestor | `192.168.1.10` | `3000, 8080, 8001, 5432, 4222, 8222` |
| **Node 2** | Payment, Inventory, Notification, Audit + `ops-postgres` (5 DB) + MinIO + Airflow | `192.168.1.11` | `8002, 8003, 8004, 8005, 5432, 9000, 9001, 8081` |
| **Node 3** | Jaeger All-in-One + Streamlit Dashboard | `192.168.1.12` | `16686, 4317, 4318, 8501` |

## 2. Konfigurasi `.env` (Identik di Ketiga Node)

```bash
cp .env.example .env
```

Pastikan variabel berikut terisi konsisten di ketiga node:
- `NODE1_IP`, `NODE2_IP`, `NODE3_IP`
- `JWT_SECRET`
- `ORDER_DB_USER`, `ORDER_DB_PASSWORD`, `ORDER_DB_NAME`
- `NODE2_PG_ADMIN_USER`, `NODE2_PG_ADMIN_PASSWORD`, `PAYMENT_DB_PASSWORD`, `INVENTORY_DB_PASSWORD`, `NOTIFICATION_DB_PASSWORD`, `AUDIT_DB_PASSWORD`, `WAREHOUSE_DB_PASSWORD`
- `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`
- `AIRFLOW_ADMIN_USER`, `AIRFLOW_ADMIN_PASSWORD`, `AIRFLOW_FERNET_KEY`, `AIRFLOW_SECRET_KEY`, `AIRFLOW_DB_PASSWORD`
- `WAREHOUSE_DSN=postgresql://warehouse_svc:<WAREHOUSE_DB_PASSWORD>@<NODE2_IP>:5432/warehouse_db`
- `PII_SALT`

## 3. Urutan Menyalakan

1. **Node 3** (Observability & Analytics siap menerima trace lebih dulu):
   ```bash
   docker compose --env-file .env -f compose.node3.yaml up -d --build
   ```
2. **Node 2** (MinIO, Airflow, database terpisah, dan layanan pemrosesan):
   ```bash
   docker compose --env-file .env -f compose.node2.yaml up -d --build
   docker compose --env-file .env -f compose.node2.yaml ps
   ```
   Pastikan `airflow-init` dan `minio-init` selesai sukses.
3. **Node 1** (Frontend, Gateway, Order, NATS, Ingestor):
   ```bash
   docker compose --env-file .env -f compose.node1.yaml up -d --build
   docker compose --env-file .env -f compose.node1.yaml ps
   ```

## 4. Verifikasi Kesehatan Antar-Node

```bash
# Dari Node 1 atau laptop penguji
curl http://<NODE1_IP>:8080/healthz
curl http://<NODE1_IP>:8001/healthz
curl http://<NODE1_IP>:8222/healthz

# Node 2
curl http://<NODE2_IP>:8002/healthz
curl http://<NODE2_IP>:8003/healthz
curl http://<NODE2_IP>:8004/healthz
curl http://<NODE2_IP>:8005/healthz
curl http://<NODE2_IP>:9000/minio/health/live

# Node 3
curl -I http://<NODE3_IP>:16686
curl -I http://<NODE3_IP>:8501
```

Jalankan verifikasi API + Audit + Idempotency + Jaeger secara otomatis:

```bash
GATEWAY_URL=http://<NODE1_IP>:8080 JAEGER_URL=http://<NODE3_IP>:16686 python scripts/verify_stack.py
```

## 5. Skenario Demo Presentasi

### Demo SISTER
1. Buka `http://<NODE1_IP>:3000`, login sebagai mahasiswa (`shanaya@student.ac.id` / `mahasiswa123`).
2. Pilih menu, tambah ke keranjang, lakukan checkout (QRIS/E-Wallet/Card).
3. Buka detail pesanan: pantau perubahan status `pending` → `paid` dan salin `trace_id`.
4. Buka Jaeger UI (`http://<NODE3_IP>:16686`), cari `trace_id` tersebut untuk memperlihatkan span `api-gateway` → `order-service` → `nats` → `payment-service` → `inventory-service` → `notification-service`.
5. Login sebagai admin (`admin@kantin.ac.id` / `admin123`), buka **Riwayat Audit** dan buktikan record tercatat dengan `before_data`/`after_data`, lalu uji bahwa `DELETE /api/v1/audit/{id}` ditolak (`405`) dan role `audit_writer` tidak bisa `UPDATE`/`DELETE` di PostgreSQL.
6. Matikan salah satu service (mis. `docker compose -f compose.node2.yaml stop notification`), lakukan checkout lagi, tunjukkan sistem tetap berjalan (`gateway /healthz` berstatus `degraded`, pesanan tetap diproses, dan event tertahan aman di JetStream sampai `notification` dinyalakan kembali).

### Demo Data Engineering
1. Setelah transaksi dibuat, cek log ingestor (`docker logs -f kantin-node1-ingestor-1`) dan objek `.jsonl.gz` di MinIO Bronze (`http://<NODE2_IP>:9001`).
2. Trigger DAG `kantin_medallion` di Airflow (`http://<NODE2_IP>:8081`).
3. Tunjukkan Silver Parquet (PII disamarkan), 5 uji DQ lolos, Gold Star Schema + `warehouse.gold_*`, serta 4 pertanyaan bisnis + Isolation Forest di Streamlit (`http://<NODE3_IP>:8501`).
4. Suntikkan event yatim (`checks/sabotage.py` melalui container `kantin-node1-ingestor-1`), tunggu bronze, trigger DAG → `data_quality` **FAIL** dan `build_gold` tidak berjalan.
5. Jalankan `docker exec kantin-node2-airflow-scheduler-1 python /opt/airflow/checks/recover.py` dan trigger DAG ulang untuk memulihkan pipeline.
