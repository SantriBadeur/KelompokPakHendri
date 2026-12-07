"""Membuat diagram arsitektur 3 node terintegrasi (SISTER + Data Engineering)."""
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.patches as mpatches
import matplotlib.pyplot as plt

OUT = Path(__file__).resolve().parents[1] / "docs" / "architecture.png"

fig, ax = plt.subplots(figsize=(18, 10), dpi=150)
ax.set_xlim(0, 18)
ax.set_ylim(0, 10)
ax.axis("off")

C_NODE = "#eef2ff"
C_APP = "#dbeafe"
C_DATA = "#dcfce7"
C_ORCH = "#fef3c7"
C_DASH = "#fce7f3"
C_OBS = "#ede9fe"
C_EDGE = "#334155"


def node(x, y, w, h, title, color=C_NODE):
    ax.add_patch(
        mpatches.FancyBboxPatch(
            (x, y), w, h,
            boxstyle="round,pad=0.02,rounding_size=0.15",
            linewidth=1.5, edgecolor="#64748b", facecolor=color, alpha=0.65,
        )
    )
    ax.text(x + 0.18, y + h - 0.30, title, fontsize=11.5, fontweight="bold", color="#1e293b")


def box(x, y, w, h, text, color="#ffffff", size=8.5):
    ax.add_patch(
        mpatches.FancyBboxPatch(
            (x, y), w, h,
            boxstyle="round,pad=0.02,rounding_size=0.08",
            linewidth=1, edgecolor="#94a3b8", facecolor=color,
        )
    )
    ax.text(x + w / 2, y + h / 2, text, ha="center", va="center", fontsize=size, color="#0f172a")


def arrow(x1, y1, x2, y2, label="", rad=0.0):
    ax.annotate(
        "", xy=(x2, y2), xytext=(x1, y1),
        arrowprops=dict(arrowstyle="-|>", color=C_EDGE, lw=1.3, connectionstyle=f"arc3,rad={rad}"),
    )
    if label:
        ax.text((x1 + x2) / 2, (y1 + y2) / 2 + 0.12, label, fontsize=7.5, ha="center", color="#475569")


node(0.3, 0.6, 5.1, 8.8, "NODE 1 — Operational Entry")
box(0.6, 7.6, 2.1, 1.1, "Next.js Web UI\n:3000 (TS + Tailwind)", C_APP)
box(3.0, 7.6, 2.1, 1.1, "Go API Gateway\n:8080 (JWT + Trace)", C_APP)
box(0.6, 5.7, 2.1, 1.3, "Order Service (Go)\n:8001 + Outbox", C_APP)
box(3.0, 5.7, 2.1, 1.3, "PostgreSQL\norder_db :5432", C_DATA)
box(0.6, 3.0, 4.5, 1.8, "NATS JetStream :4222 / :8222\nStream KANTIN (kantin.>)\norder · payment · inventory · audit", C_DATA)
box(0.6, 1.0, 4.5, 1.4, "Python Ingestor\nBatch JSONL.gz -> Bronze", C_ORCH)

node(5.9, 0.6, 7.2, 8.8, "NODE 2 — Operational Processing & Data Platform")
box(6.2, 7.5, 2.0, 1.2, "Payment (Go)\n:8002\npayment_db", C_APP)
box(8.5, 7.5, 2.0, 1.2, "Inventory (Go)\n:8003\ninventory_db", C_APP)
box(10.8, 7.5, 2.0, 1.2, "Notification (Go)\n:8004\nnotification_db", C_APP)
box(6.2, 5.6, 3.1, 1.3, "Audit Service (Go) :8005\naudit_db (append-only)\nREVOKE UPDATE/DELETE", C_OBS)
box(9.7, 5.6, 3.1, 1.3, "PostgreSQL Node 2 :5432\npayment_db · inventory_db\nnotification_db · audit_db · warehouse_db", C_DATA, size=7.8)
box(6.2, 3.3, 3.2, 1.7, "MinIO Data Lake :9000/:9001\nBronze (raw JSONL.gz)\nSilver (Parquet + PII mask)\nGold (Star Schema + ML)", C_DATA)
box(9.7, 3.3, 3.1, 1.7, "Apache Airflow :8081\nDAG kantin_medallion\nSilver -> 5 DQ -> Gold -> ML", C_ORCH)
box(6.2, 1.0, 6.6, 1.6, "PostgreSQL Data Warehouse (warehouse_db)\nwarehouse.gold_* (dim_date, dim_product, dim_student, fact_orders,\nfact_inventory, sales_daily, top_products, payment_summary, suspicious, anomaly, audit)", C_DATA, size=8.0)

node(13.6, 0.6, 4.1, 8.8, "NODE 3 — Analytics & Observability")
box(13.9, 6.0, 3.5, 2.4, "Jaeger All-in-One\nUI :16686\nOTLP HTTP :4318 / gRPC :4317\n\nW3C Trace Context\nGateway -> Order -> NATS ->\nPayment -> Inventory -> Notif", C_OBS, size=8.2)
box(13.9, 1.6, 3.5, 3.2, "Streamlit Dashboard\n:8501\n\n1) Penjualan harian\n2) Menu terlaris\n3) Payment failure rate\n4) Anomali Isolation Forest", C_DASH, size=8.5)

arrow(2.7, 8.15, 3.0, 8.15, "REST")
arrow(4.05, 7.6, 1.65, 7.0, "HTTP")
arrow(2.7, 6.35, 3.0, 6.35, "SQL")
arrow(1.65, 5.7, 1.65, 4.8, "publish")
arrow(2.85, 3.0, 2.85, 2.4, "pull")
arrow(5.1, 3.9, 6.2, 8.0, "NATS events", rad=-0.06)
arrow(5.1, 1.7, 6.2, 4.0, "write bronze", rad=-0.08)
arrow(9.4, 4.15, 9.7, 4.15, "ETL")
arrow(11.2, 3.3, 11.2, 2.6, "load gold")
arrow(12.8, 1.8, 13.9, 3.0, "SQL", rad=0.06)
arrow(5.1, 8.15, 13.9, 7.4, "OTLP traces", rad=-0.12)
arrow(12.8, 6.3, 13.9, 7.0, "OTLP", rad=0.04)

ax.text(9.0, 9.65, "Kantin Kampus — Integrated Distributed Systems (SISTER) & Data Engineering Platform",
        ha="center", fontsize=14, fontweight="bold", color="#0f172a")
ax.text(9.0, 0.15, "Go Microservices + OpenTelemetry/Jaeger + Append-Only Audit + NATS JetStream + Medallion Lakehouse (3 Nodes)",
        ha="center", fontsize=9, color="#475569")

OUT.parent.mkdir(parents=True, exist_ok=True)
fig.savefig(OUT, bbox_inches="tight", facecolor="white")
print(OUT)
