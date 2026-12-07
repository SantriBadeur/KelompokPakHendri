# AI Usage

Dokumen ini mencatat penggunaan AI secara jujur selama pengembangan platform **Kantin Kampus** (integrasi Distributed Systems / SISTER dan Data Engineering).

## Alat

- Asisten coding berbasis LLM (**Antigravity** dan **opencode** pada tahap awal UTS Data Engineering) digunakan untuk merancang arsitektur, menulis kode Go microservices, frontend Next.js, skema SQL, konfigurasi Docker Compose 3 node, serta pembaruan dokumentasi teknis.
- Tidak ada kredensial, password nyata, maupun data pribadi nyata yang dimasukkan ke dalam prompt atau repository.

## Bagian yang Dibantu AI

1. Audit kesenjangan arsitektur awal (FastAPI shared-DB) terhadap target sistem terdistribusi Go + Next.js.
2. Implementasi 6 layanan Go (`gateway`, `order`, `payment`, `inventory`, `notification`, `audit`) beserta shared module `observability`, `messaging`, `middleware`, `auditclient`, dan `db`.
3. Desain database terpisah (`order_db`, `payment_db`, `inventory_db`, `notification_db`, `audit_db`, `warehouse_db`) termasuk role `audit_writer` append-only.
4. Frontend Next.js (TypeScript + Tailwind CSS) dengan 13 halaman lengkap dalam bahasa Indonesia dan propagasi `traceparent`/`X-Request-ID`.
5. Penyesuaian backward-compatible pada `transform/silver.py` dan `transform/gold.py` serta penambahan uji kontrak integrasi `tests/test_sister_contracts.py`.
6. Pembaruan `compose.node1.yaml`, `compose.node2.yaml`, `compose.node3.yaml`, diagram arsitektur, README, laporan, dan paper IEEE Access.

## Batasan Kejujuran & Verifikasi Kelompok

- Pengujian yang dijalankan secara lokal pada mesin pengembang meliputi unit/contract test Python (`tests/test_pipeline.py`, `tests/test_sister_contracts.py`), build Next.js (`npm run build`), serta regenerasi diagram dan PDF.
- Eksekusi `go test ./...`, deployment **3 node VM/komputer berbeda**, inspeksi span nyata di Jaeger UI, serta pengambilan screenshot bukti tetap menjadi tanggung jawab verifikasi kelompok di lingkungan Docker 3 node masing-masing.
