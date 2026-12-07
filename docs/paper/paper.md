<div class="title-block" markdown="1">
<h1>Kantin Kampus: Integrating Isolated Go Microservices, Distributed Tracing, Append-Only Audit Trails, and a Three-Node Medallion Data Pipeline</h1>
<div class="authors">Shanaya Balghis Riyona and Thoriqurrahman Akrami</div>
<div class="affil">Department of Informatics — Kelompok 10 · Distributed Systems &amp; Data Engineering (241552010012, 241552010014)</div>
<div class="abstract">
<strong>Abstract—</strong> Operational campus food-ordering systems require strong service isolation, end-to-end observability, tamper-resistant auditing, and an analytical lakehouse pipeline decoupled from transactional databases. This paper presents <em>Kantin Kampus</em>, an integrated platform combining six Go microservices with strict database-per-service isolation (<code>order_db</code>, <code>payment_db</code>, <code>inventory_db</code>, <code>notification_db</code>, and <code>audit_db</code>), a Next.js TypeScript frontend, NATS JetStream event choreography, OpenTelemetry distributed tracing exported to Jaeger, an append-only audit service, and a Medallion data engineering pipeline orchestrated by Apache Airflow. W3C Trace Context headers propagate synchronously across HTTP and asynchronously across JetStream message headers. A Python ingestor batches <code>kantin.&gt;</code> events into MinIO Bronze objects, while Airflow derives pseudonymized Silver tables, enforces five data quality gates that halt Gold publication on failure, loads a PostgreSQL star schema warehouse, and executes Isolation Forest anomaly detection for a Streamlit dashboard across three Docker Compose nodes. Local automated tests (8/8 passing) verify Silver PII masking, backward-compatible audit ingestion, idempotency, quality-gate failure blocking, and static database immutability guarantees.
</div>
</div>

## I. Introduction

Modern campus service platforms must balance reliable transactional execution across decoupled operational services with timely analytical reporting [1], [2]. When microservices share one relational schema, lock contention and cross-service mutations undermine fault isolation. To solve both concerns within *Kantin Kampus*, we evolved a shared-database FastAPI prototype into an integrated three-node platform combining Go microservices, OpenTelemetry/Jaeger tracing [4], [5], append-only auditing [10], and a Medallion data pipeline [7], [9].

## II. Related Work

The database-per-service pattern isolates bounded contexts by restricting storage access exclusively to the owning service [2]. Saga choreography paired with the Transactional Outbox pattern ensures atomic local persistence and event publication [3], while NATS JetStream provides durable pull consumers [6]. OpenTelemetry standardizes W3C `traceparent` propagation to Jaeger [4], [5]. In data engineering, Medallion lakehouses organize data into Bronze, Silver, and Gold layers orchestrated by Apache Airflow over MinIO [7], [8], [9], supplemented by Isolation Forest anomaly detection [11].

## III. System Architecture

![Three-node architecture](../architecture.png)
<div class="caption">Fig. 1. Three-node architecture integrating Go microservices, Jaeger observability, NATS JetStream, MinIO, Airflow, and Streamlit.</div>

| Node | Deployed Services | Ports |
|---|---|---|
| Node 1 | Next.js Web, Go Gateway, Order, `order_db`, NATS, Ingestor | 3000, 8080, 8001, 5432, 4222 |
| Node 2 | Payment, Inventory, Notification, Audit, 5 DBs, MinIO, Airflow | 8002–8005, 5432, 9000, 8081 |
| Node 3 | Jaeger All-in-One (OTLP + UI), Streamlit Dashboard | 16686, 4317, 4318, 8501 |

<div class="caption">Table I. Three-Node Component and Port Allocation.</div>

## IV. Implementation Details

Each Go service connects exclusively to its own PostgreSQL database (`order_svc`, `payment_svc`, `inventory_svc`, `notification_svc`, `audit_writer`) [10]. Order Service emits `kantin.order.created` via `outbox_events`; Payment Service deduplicates by `event_id` and `order_id` before publishing `kantin.payment.completed` or `kantin.payment.failed`; Inventory Service deducts stock strictly on `kantin.payment.completed` and isolates admin restocks on `kantin.inventory.adjusted`; Notification Service logs asynchronous delivery outcomes.

W3C `traceparent` and `X-Request-ID` are generated in Next.js, extracted by Go middleware, logged in structured JSON (`log/slog`), and propagated across HTTP and NATS headers to Jaeger [4], [5]. Audit Service enforces append-only integrity via `REVOKE UPDATE, DELETE` on `audit_writer` plus a PostgreSQL `BEFORE UPDATE OR DELETE` trigger, while emitting `kantin.audit.recorded` into the `KANTIN` stream.

In the data pipeline, `ingestion/ingestor.py` writes `.jsonl.gz` batches to Bronze; `transform/silver.py` masks `student_id` via salted SHA-256 and processes `kantin.audit.recorded` backward-compatibly; `transform/dq.py` enforces `not_null`, `unique`, `range`, `referential_integrity`, and `freshness`; `transform/gold.py` loads `warehouse.gold_*`; and `transform/ml.py` runs Isolation Forest [11].

## V. Evaluation

Local automated tests (`tests/test_pipeline.py` and `tests/test_sister_contracts.py`) passed 8/8 checks in 1.727 s, validating PII masking, 5 DQ gates, idempotency, DQ orphan failure blocking, backward-compatible audit ingestion, and static compose/DB immutability rules. Full Go compilation and three-VM live execution are defined via `compose.node1–3.yaml` and `scripts/verify_stack.py` for target node validation.

## VI. Conclusion

*Kantin Kampus* demonstrates how isolated Go microservices, distributed tracing, and append-only auditing integrate cleanly with a Medallion lakehouse pipeline without breaking existing Bronze–Silver–Gold contracts.

## References

1. M. Kleppmann, *Designing Data-Intensive Applications*, O'Reilly Media, 2017.
2. S. Newman, *Building Microservices*, 2nd ed., O'Reilly Media, 2021.
3. C. Richardson, *Microservices Patterns*, Manning Publications, 2018.
4. OpenTelemetry Authors, "OpenTelemetry Documentation and W3C Trace Context," 2024. https://opentelemetry.io/docs/
5. Jaeger Authors, "Jaeger: Open Source, Distributed Tracing Platform," 2024. https://www.jaegertracing.io/docs/
6. NATS Authors, "NATS JetStream Documentation," 2024. https://docs.nats.io/
7. Apache Software Foundation, "Apache Airflow Documentation," 2024. https://airflow.apache.org/docs/
8. MinIO, "MinIO Object Storage Documentation," 2024. https://min.io/docs/
9. Databricks, "Medallion Lakehouse Architecture," 2024. https://docs.databricks.com/
10. PostgreSQL Global Development Group, "PostgreSQL 16 Documentation," 2024. https://www.postgresql.org/docs/
11. F. T. Liu, K. M. Ting, and Z.-H. Zhou, "Isolation Forest," *Proc. IEEE ICDM*, 2008, pp. 413–422.
