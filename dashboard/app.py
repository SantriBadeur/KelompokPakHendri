"""Dashboard Kantin Kampus: membaca gold dari PostgreSQL warehouse."""
import os
from datetime import datetime, timezone

import pandas as pd
import plotly.express as px
import streamlit as st
from sqlalchemy import create_engine

st.set_page_config(page_title="Kantin Kampus — Data Platform", page_icon="🍜", layout="wide")

DSN = os.getenv(
    "WAREHOUSE_DSN",
    "postgresql://kantin:kantin@localhost:5432/kantin",
)


@st.cache_resource
def engine():
    return create_engine(DSN, pool_pre_ping=True)


@st.cache_data(ttl=30, show_spinner=False)
def q(sql: str) -> pd.DataFrame:
    return pd.read_sql(sql, engine())


def safe(sql: str) -> pd.DataFrame:
    try:
        return q(sql)
    except Exception as exc:
        st.warning(f"Tabel gold belum tersedia. Jalankan DAG `kantin_medallion` dulu.\n\n`{exc}`")
        return pd.DataFrame()


st.title("🍜 Kantin Kampus — Dashboard Pipeline")
st.caption("Bronze → Silver → Gold · Airflow · NATS · MinIO · PostgreSQL warehouse")

if st.sidebar.button("Muat ulang data", use_container_width=True):
    st.cache_data.clear()
    st.rerun()
st.sidebar.markdown(
    "**Pertanyaan bisnis**\n"
    "1. Bagaimana volume & nilai penjualan harian?\n"
    "2. Menu apa yang paling laris?\n"
    "3. Metode pembayaran mana yang sering gagal?\n"
    "4. Aktivitas/anomali apa yang perlu diaudit?"
)

sales = safe("SELECT * FROM warehouse.gold_sales_daily ORDER BY date")
pay = safe("SELECT * FROM warehouse.gold_payment_summary ORDER BY failure_rate DESC")
top = safe("SELECT * FROM warehouse.gold_top_products ORDER BY revenue DESC LIMIT 10")
susp = safe("SELECT * FROM warehouse.gold_suspicious_activity ORDER BY created_at DESC LIMIT 50")
anom = safe("SELECT * FROM warehouse.gold_anomaly_flags WHERE is_anomaly = true ORDER BY anomaly_score")
fact = safe("SELECT max(created_at) AS terbaru, count(*) AS baris FROM warehouse.gold_fact_orders")

if not sales.empty:
    total_rev = float(sales["revenue"].sum())
    total_orders = int(sales["orders"].sum())
    avg = total_rev / max(int(sales["paid_orders"].sum()), 1)
    fail_rate = float(pay["failed"].sum() / max(float(pay["total"].sum()), 1)) if not pay.empty else 0

    c1, c2, c3, c4 = st.columns(4)
    c1.metric("Pendapatan (paid)", f"Rp {total_rev:,.0f}")
    c2.metric("Pesanan", f"{total_orders:,}")
    c3.metric("Rata-rata / pesanan", f"Rp {avg:,.0f}")
    c4.metric("Pembayaran gagal", f"{fail_rate:.1%}")

    if not fact.empty and pd.notna(fact.loc[0, "terbaru"]):
        ts = pd.to_datetime(fact.loc[0, "terbaru"], utc=True)
        age = (pd.Timestamp.now(tz="UTC") - ts).total_seconds() / 60
        st.caption(f"Data terbaru: {ts:%d %b %Y %H:%M} UTC · {age:.1f} menit lalu · {int(fact.loc[0,'baris']):,} baris gold")

    st.subheader("1. Volume dan nilai penjualan harian")
    a, b = st.columns(2)
    with a:
        fig = px.bar(sales, x="date", y="orders", labels={"date": "Tanggal", "orders": "Pesanan"})
        st.plotly_chart(fig, use_container_width=True)
    with b:
        fig = px.line(sales, x="date", y="revenue", markers=True,
                      labels={"date": "Tanggal", "revenue": "Pendapatan (Rp)"})
        st.plotly_chart(fig, use_container_width=True)

    st.subheader("2. Menu terlaris")
    if not top.empty:
        fig = px.bar(top, x="revenue", y="product_name", orientation="h",
                     labels={"revenue": "Pendapatan (Rp)", "product_name": "Menu"})
        fig.update_layout(yaxis={"categoryorder": "total ascending"})
        st.plotly_chart(fig, use_container_width=True)

    st.subheader("3. Kualitas pembayaran per metode")
    if not pay.empty:
        left, right = st.columns([1, 1])
        left.dataframe(pay, use_container_width=True, hide_index=True)
        fig = px.bar(pay, x="method", y="failure_rate", text="failure_rate",
                     labels={"method": "Metode", "failure_rate": "Failure rate"})
        fig.update_traces(texttemplate="%{text:.1%}", textposition="outside")
        right.plotly_chart(fig, use_container_width=True)

    st.subheader("4. Aktivitas mencurigakan & anomali ML")
    t1, t2 = st.tabs(["Aturan bisnis (gold)", "Isolation Forest (ML)"])
    with t1:
        st.dataframe(susp, use_container_width=True, hide_index=True)
    with t2:
        if anom.empty:
            st.info("Belum ada anomali pada run terakhir.")
        else:
            st.dataframe(anom, use_container_width=True, hide_index=True)
            fig = px.scatter(anom, x="orders", y="revenue", size="max_amount",
                             color="faculty", hover_data=["student_key", "failure_rate"],
                             labels={"orders": "Jumlah pesanan", "revenue": "Pendapatan (Rp)"})
            st.plotly_chart(fig, use_container_width=True)

    st.caption(f"Diperbarui {datetime.now(timezone.utc):%Y-%m-%d %H:%M UTC} · sumber: warehouse.gold_*")
else:
    st.error("Belum ada tabel gold. Nyalakan stack, buat pesanan, lalu jalankan DAG Airflow.")
