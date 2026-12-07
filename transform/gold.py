"""Silver -> gold: star schema + tabel agregat siap dashboard."""
import io
import logging

import pandas as pd

from .config import settings
from .lake import Lake
from .silver import read_silver

log = logging.getLogger("gold")

GOLD_TABLES = [
    "dim_date", "dim_product", "dim_student", "fact_orders", "fact_inventory",
    "sales_daily", "top_products", "payment_summary", "suspicious_activity",
    "anomaly_flags", "audit_trail",
]


def _date_key(series: pd.Series) -> pd.Series:
    dt = pd.to_datetime(series, errors="coerce", utc=True)
    return dt.dt.strftime("%Y%m%d").astype("Int64")


def build_gold(tables: dict[str, pd.DataFrame]) -> dict[str, pd.DataFrame]:
    orders = tables.get("orders", pd.DataFrame()).copy()
    payments = tables.get("payments", pd.DataFrame()).copy()
    inventory = tables.get("inventory", pd.DataFrame()).copy()

    if not len(orders):
        return {name: pd.DataFrame() for name in GOLD_TABLES}

    for df in (orders, payments, inventory):
        if "created_at" in df.columns:
            df["created_at"] = pd.to_datetime(df["created_at"], errors="coerce", utc=True)

    pay = pd.DataFrame(columns=["order_id", "payment_status", "payment_method"])
    if len(payments):
        pay = (
            payments.sort_values("created_at")
            .groupby("order_id", as_index=False)
            .agg(payment_status=("status", "last"), payment_method=("method", "last"))
        )

    fact = orders.merge(pay, on="order_id", how="left")
    fact["date_key"] = _date_key(fact["created_at"])
    fact["payment_status"] = fact["payment_status"].fillna("unpaid")
    fact["payment_method"] = fact["payment_method"].fillna("-")
    fact["amount"] = pd.to_numeric(fact["amount"], errors="coerce").fillna(0)
    fact["qty"] = pd.to_numeric(fact["qty"], errors="coerce").fillna(0).astype("Int64")
    fact_orders = fact[[
        "order_id", "date_key", "student_key", "faculty", "product_id", "product_name",
        "category", "qty", "unit_price", "amount", "status", "payment_status",
        "payment_method", "created_at",
    ]].rename(columns={"status": "order_status"})

    dates = pd.to_datetime(fact["created_at"], errors="coerce", utc=True).dropna()
    if len(dates):
        dim_date = pd.DataFrame({"date": pd.date_range(dates.min().date(), dates.max().date(), freq="D", tz="UTC")})
        dim_date["date_key"] = _date_key(dim_date["date"])
        dim_date["year"] = dim_date["date"].dt.year
        dim_date["month"] = dim_date["date"].dt.month
        dim_date["day"] = dim_date["date"].dt.day
        dim_date["weekday"] = dim_date["date"].dt.day_name()
    else:
        dim_date = pd.DataFrame(columns=["date", "date_key", "year", "month", "day", "weekday"])

    dim_product = (
        pd.concat([
            orders[["product_id", "product_name", "category", "unit_price"]],
            payments[[c for c in ["product_id", "product_name", "category"] if c in payments.columns]],
        ], ignore_index=True)
        .drop_duplicates("product_id")
        .sort_values("product_id")
    )
    dim_student = (
        orders[["student_key", "faculty"]].drop_duplicates("student_key").sort_values("student_key")
    )

    if len(inventory):
        inv = inventory.copy()
        inv["date_key"] = _date_key(inv["created_at"])
        fact_inventory = inv[[
            "movement_id", "date_key", "order_id", "product_id", "delta", "stock_after",
            "reason", "created_at",
        ]]
    else:
        fact_inventory = pd.DataFrame(columns=[
            "movement_id", "date_key", "order_id", "product_id", "delta",
            "stock_after", "reason", "created_at",
        ])

    work = fact_orders.copy()
    work["date"] = pd.to_datetime(work["created_at"], errors="coerce", utc=True).dt.date
    paid = work[work["payment_status"] == "completed"]
    all_daily = work.groupby("date", as_index=False).agg(
        orders=("order_id", "nunique"), items=("qty", "sum")
    )
    paid_daily = paid.groupby("date", as_index=False).agg(
        revenue=("amount", "sum"), paid_orders=("order_id", "nunique")
    )
    sales_daily = all_daily.merge(paid_daily, on="date", how="left").fillna(0)
    sales_daily["revenue"] = pd.to_numeric(sales_daily["revenue"], errors="coerce").fillna(0)
    sales_daily["avg_order_value"] = (
        sales_daily["revenue"] / sales_daily["paid_orders"].replace(0, pd.NA)
    ).fillna(0)

    top_products = (
        paid.groupby(["product_id", "product_name"], as_index=False)
        .agg(qty_sold=("qty", "sum"), revenue=("amount", "sum"), orders=("order_id", "nunique"))
        .sort_values("revenue", ascending=False)
    )

    if len(payments):
        ps = payments.copy()
        ps["amount"] = pd.to_numeric(ps["amount"], errors="coerce").fillna(0)
        payment_summary = (
            ps.groupby("method", as_index=False)
            .agg(total=("payment_id", "nunique"),
                 failed=("status", lambda s: int((s == "failed").sum())),
                 amount=("amount", "sum"))
        )
        payment_summary["failure_rate"] = (
            payment_summary["failed"] / payment_summary["total"].replace(0, pd.NA)
        ).fillna(0).round(4)
    else:
        payment_summary = pd.DataFrame(columns=["method", "total", "failed", "amount", "failure_rate"])

    flags = (
        (work["qty"].fillna(0) >= 8)
        | (work["amount"] >= 100000)
        | (work["payment_status"] == "failed")
    )
    suspicious_activity = work[flags][[
        "order_id", "date_key", "student_key", "faculty", "product_id", "qty",
        "amount", "order_status", "payment_status", "payment_method", "created_at",
    ]].sort_values("created_at", ascending=False)

    audit_df = tables.get("audit", pd.DataFrame()).copy()
    if len(audit_df):
        audit_df["created_at"] = pd.to_datetime(audit_df["created_at"], errors="coerce", utc=True)
        audit_df["date_key"] = _date_key(audit_df["created_at"])
        audit_trail = audit_df[[
            c for c in ["event_id", "date_key", "actor", "action", "entity_id", "detail", "trace_id", "request_id", "created_at"]
            if c in audit_df.columns
        ]].sort_values("created_at", ascending=False).reset_index(drop=True)
    else:
        audit_trail = pd.DataFrame(columns=[
            "event_id", "date_key", "actor", "action", "entity_id", "detail", "trace_id", "request_id", "created_at"
        ])

    return {
        "dim_date": dim_date,
        "dim_product": dim_product,
        "dim_student": dim_student,
        "fact_orders": fact_orders,
        "fact_inventory": fact_inventory,
        "sales_daily": sales_daily,
        "top_products": top_products,
        "payment_summary": payment_summary,
        "suspicious_activity": suspicious_activity.reset_index(drop=True),
        "anomaly_flags": pd.DataFrame(),
        "audit_trail": audit_trail,
    }


def write_gold(lake: Lake, tables: dict[str, pd.DataFrame]) -> dict[str, int]:
    counts = {}
    for name, df in tables.items():
        if name == "anomaly_flags" and not len(df):
            continue
        buf = io.BytesIO()
        df.to_parquet(buf, index=False)
        lake.write_bytes(f"gold/{name}/{name}.parquet", buf.getvalue())
        counts[name] = int(len(df))
    return counts


def load_warehouse(tables: dict[str, pd.DataFrame]):
    dsn = settings().warehouse_dsn
    if not dsn:
        log.info("WAREHOUSE_DSN kosong; gold hanya ditulis ke lake")
        return {}
    from sqlalchemy import create_engine

    engine = create_engine(dsn, pool_pre_ping=True)
    loaded = {}
    try:
        for name, df in tables.items():
            if name == "anomaly_flags" and not len(df):
                continue
            df.to_sql(f"gold_{name}", engine, schema="warehouse",
                      if_exists="replace", index=False, method="multi", chunksize=1000)
            loaded[name] = int(len(df))
    finally:
        engine.dispose()
    return loaded


def read_gold(lake: Lake, name: str) -> pd.DataFrame:
    key = f"gold/{name}/{name}.parquet"
    if not lake.exists(key):
        return pd.DataFrame()
    return pd.read_parquet(io.BytesIO(lake.read_bytes(key)))


def run_gold(lake: Lake) -> dict[str, int]:
    tables = {name: read_silver(lake, name) for name in ("orders", "payments", "inventory", "audit")}
    gold = build_gold(tables)
    counts = write_gold(lake, gold)
    load_warehouse(gold)
    return counts
