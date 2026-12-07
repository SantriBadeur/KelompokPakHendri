# Pembagian Kerja — Kelompok 10

| Anggota | NIM | Tanggung Jawab Utama |
|---|---|---|
| Shanaya Balghis Riyona | 241552010012 | Backend Go (`gateway`, `order`, `audit`), skema database terpisah (`order_db`, `audit_db`), NATS JetStream, ingestor, transformasi Silver/Gold, 5 uji Data Quality, deploy Node 1 |
| Thoriqurrahman Akrami | 241552010014 | Backend Go (`payment`, `inventory`, `notification`), OpenTelemetry & Jaeger, frontend Next.js, orkestrasi Airflow + MinIO (Node 2), dashboard Streamlit & Isolation Forest (Node 3), paper IEEE Access |
| Berdua | — | Desain arsitektur terintegrasi SISTER + Data Engineering, uji 3 node, skenario failure/DQ sabotage, penyusunan laporan akhir, dan presentasi demo |

## Rincian Kontribusi Teknis

- **SISTER — Microservices & Database Isolation:** pemecahan 6 service Go dengan 5 database operasional terpisah + `warehouse_db`, pola Saga/outbox event-driven, dan idempotency key.
- **SISTER — Observability & Audit Trail:** instrumentasi OpenTelemetry OTLP ke Jaeger lintas HTTP & NATS header, structured JSON log (`trace_id`, `request_id`), serta `audit_db` append-only (`REVOKE UPDATE, DELETE` + trigger PostgreSQL).
- **Frontend Next.js:** antarmuka responsif bahasa Indonesia (13 halaman mahasiswa & admin, tema terang/gelap, keranjang, checkout, monitoring audit & trace).
- **Data Engineering:** ingestion NATS → MinIO Bronze, DAG Airflow `kantin_medallion`, masking PII & deduplikasi Silver, 5 uji Data Quality pemblokir Gold, Star Schema & Isolation Forest di Gold/Dashboard.
