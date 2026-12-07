# Checklist Bukti SISTER + Data Engineering (Kelompok 10)

Ambil screenshot **asli** di 3 mesin/VM setelah sistem dijalankan, simpan di `docs/screenshots/`, lalu jalankan `python scripts/build_pdf.py` untuk memperbarui `docs/laporan.pdf`.

| # | Nama File | Yang Harus Terlihat | Sumber |
|---|---|---|---|
| 1 | `node1.png` | Hostname/IP Node 1 + `compose.node1.yaml ps` semua container `Up` | Terminal Node 1 |
| 2 | `node2.png` | Hostname/IP Node 2 + `compose.node2.yaml ps` semua container `Up` | Terminal Node 2 |
| 3 | `node3.png` | Hostname/IP Node 3 + `compose.node3.yaml ps` (`jaeger` & `dashboard`) `Up` | Terminal Node 3 |
| 4 | `app.png` | Antarmuka Next.js (`http://<NODE1_IP>:3000`): katalog, checkout, detail pesanan | Browser |
| 5 | `jaeger_trace.png` | Trace lengkap 1 transaksi di Jaeger (`gateway` → `order` → `payment` → `inventory` → `notification`) | `http://<NODE3_IP>:16686` |
| 6 | `audit_trail.png` | Halaman Riwayat Audit Admin + bukti penolakan `UPDATE`/`DELETE` pada `audit_db` | Web Admin & `psql` |
| 7 | `resilience_fail.png` | Simulasi 1 service mati (`degraded` di `/healthz`) tanpa crash sistem | Browser / `curl` |
| 8 | `ingestion.png` | Log ingestor menulis `bronze/events/...` ke MinIO | Terminal Node 1 |
| 9 | `bronze.png` | Bucket `lake/bronze/events/` berisi `.jsonl.gz` | MinIO Console |
| 10 | `silver.png` | Bucket `lake/silver/` (`orders`, `payments`, `inventory`, `audit`) | MinIO Console |
| 11 | `gold.png` | Bucket `lake/gold/` + daftar tabel `warehouse.gold_*` di `warehouse_db` | MinIO & `psql` |
| 12 | `airflow_dag.png` | Graph DAG `kantin_medallion` hijau (4 task) | Airflow UI |
| 13 | `dq_pass.png` | Log task `data_quality` PASS 5/5 | Airflow UI |
| 14 | `dq_fail.png` | Log `referential_integrity` FAIL + `build_gold` skipped/upstream_failed | Airflow UI |
| 15 | `dashboard.png` | Dashboard Streamlit menjawab 4 pertanyaan bisnis | `http://<NODE3_IP>:8501` |
| 16 | `anomaly.png` | Tab Isolation Forest (ML) pada dashboard | `http://<NODE3_IP>:8501` |
| 17 | `three_nodes.png` | Tiga terminal berdampingan dengan 3 hostname/IP berbeda | Gabungan |
