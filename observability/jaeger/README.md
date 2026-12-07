# Observability — Jaeger All-in-One (Node 3)

Jaeger menerima trace dari seluruh microservices Go (Node 1 & Node 2) melalui protokol OTLP HTTP (`4318`) dan OTLP gRPC (`4317`), lalu menampilkannya di antarmuka web pada port `16686`.

## Endpoint

- Jaeger UI: `http://<NODE3_IP>:16686`
- OTLP HTTP Receiver: `http://<NODE3_IP>:4318`
- OTLP gRPC Receiver: `<NODE3_IP>:4317`

## Layanan yang Mengirim Trace

1. `api-gateway` (Node 1)
2. `order-service` (Node 1)
3. `payment-service` (Node 2)
4. `inventory-service` (Node 2)
5. `notification-service` (Node 2)
6. `audit-service` (Node 2)
