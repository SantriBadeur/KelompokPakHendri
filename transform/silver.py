"""Bronze -> silver: bersihkan, samakan tipe/kode, deduplikasi, mask PII."""
import hashlib
import io

import pandas as pd

from .bronze import load_bronze
from .config import settings
from .lake import Lake

ORDER_COLS = [
    "event_id", "order_id", "student_key", "faculty", "product_id", "product_name",
    "category", "qty", "unit_price", "amount", "status", "created_at",
    "_ingested_at", "_batch_id",
]
PAYMENT_COLS = [
    "event_id", "payment_id", "order_id", "student_key", "faculty", "product_id",
    "product_name", "category", "qty", "amount", "method", "status", "created_at",
    "_ingested_at", "_batch_id",
]
INVENTORY_COLS = [
    "event_id", "movement_id", "order_id", "product_id", "product_name", "category",
    "delta", "stock_after", "reason", "created_at", "_ingested_at", "_batch_id",
]
AUDIT_COLS = [
    "event_id", "actor", "action", "entity_id", "detail",
    "trace_id", "request_id", "created_at", "_ingested_at",
]


def _col(df: pd.DataFrame, name: str, default=None) -> pd.Series:
    if name in df.columns:
        return df[name]
    return pd.Series(default, index=df.index)


def _mask(series: pd.Series) -> pd.Series:
    salt = settings().pii_salt
    return series.fillna("UNKNOWN").astype(str).map(
        lambda v: hashlib.sha256((salt + v).encode()).hexdigest()[:16]
    )


def _dt(df: pd.DataFrame, col: str) -> pd.Series:
    if col not in df.columns:
        return pd.Series(pd.NaT, index=df.index, dtype="datetime64[ns, UTC]")
    return pd.to_datetime(df[col], errors="coerce", utc=True)


def _num(df: pd.DataFrame, col: str) -> pd.Series:
    if col not in df.columns:
        return pd.Series(pd.NA, index=df.index, dtype="Float64")
    return pd.to_numeric(df[col], errors="coerce").astype("Float64")


def _dedupe(df: pd.DataFrame) -> pd.DataFrame:
    if df.empty:
        return df
    order = ["_ingested_at"] if "_ingested_at" in df.columns else []
    return (
        df.sort_values(order + ["event_id"], na_position="first")
        .drop_duplicates("event_id", keep="last")
        .reset_index(drop=True)
    )


def _orders(raw: pd.DataFrame) -> pd.DataFrame:
    df = raw[raw["_event_subject"] == "kantin.order.created"].copy()
    if df.empty:
        return pd.DataFrame(columns=ORDER_COLS)
    out = pd.DataFrame({
        "event_id": df.get("event_id", df.get("_event_id")),
        "order_id": df.get("order_id"),
        "student_key": _mask(df.get("student_id", pd.Series(index=df.index))),
        "faculty": df.get("faculty"),
        "product_id": df.get("product_id", pd.Series(index=df.index)).astype(str).str.upper(),
        "product_name": df.get("product_name"),
        "category": df.get("category", pd.Series(index=df.index)).astype(str).str.lower(),
        "qty": _num(df, "qty").astype("Int64"),
        "unit_price": _num(df, "unit_price"),
        "amount": _num(df, "amount"),
        "status": df.get("status", pd.Series("pending", index=df.index)).astype(str).str.lower(),
        "created_at": _dt(df, "_occurred_at"),
        "_ingested_at": _dt(df, "_ingested_at"),
        "_batch_id": df.get("_batch_id"),
    })
    return _dedupe(out)


def _payments(raw: pd.DataFrame) -> pd.DataFrame:
    mask = raw["_event_subject"].astype(str).str.startswith("kantin.payment.")
    df = raw[mask].copy()
    if df.empty:
        return pd.DataFrame(columns=PAYMENT_COLS)
    out = pd.DataFrame({
        "event_id": df.get("event_id", df.get("_event_id")),
        "payment_id": df.get("payment_id"),
        "order_id": df.get("order_id"),
        "student_key": _mask(df.get("student_id", pd.Series(index=df.index))),
        "faculty": df.get("faculty"),
        "product_id": df.get("product_id", pd.Series(index=df.index)).astype(str).str.upper(),
        "product_name": df.get("product_name"),
        "category": df.get("category", pd.Series(index=df.index)).astype(str).str.lower(),
        "qty": _num(df, "qty").astype("Int64"),
        "amount": _num(df, "amount"),
        "method": df.get("method", pd.Series(index=df.index)).astype(str).str.lower(),
        "status": df.get("status", pd.Series(index=df.index)).astype(str).str.lower(),
        "created_at": _dt(df, "created_at"),
        "_ingested_at": _dt(df, "_ingested_at"),
        "_batch_id": df.get("_batch_id"),
    })
    return _dedupe(out)


def _inventory(raw: pd.DataFrame) -> pd.DataFrame:
    df = raw[raw["_event_subject"] == "kantin.inventory.updated"].copy()
    if df.empty:
        return pd.DataFrame(columns=INVENTORY_COLS)
    out = pd.DataFrame({
        "event_id": df.get("event_id", df.get("_event_id")),
        "movement_id": df.get("movement_id"),
        "order_id": df.get("order_id"),
        "product_id": df.get("product_id", pd.Series(index=df.index)).astype(str).str.upper(),
        "product_name": df.get("product_name"),
        "category": df.get("category", pd.Series(index=df.index)).astype(str).str.lower(),
        "delta": _num(df, "delta").astype("Int64"),
        "stock_after": _num(df, "stock_after").astype("Int64"),
        "reason": df.get("reason", pd.Series("sale", index=df.index)).astype(str).str.lower(),
        "created_at": _dt(df, "created_at"),
        "_ingested_at": _dt(df, "_ingested_at"),
        "_batch_id": df.get("_batch_id"),
    })
    return _dedupe(out)


def _audit(raw: pd.DataFrame) -> pd.DataFrame:
    if raw.empty:
        return pd.DataFrame(columns=AUDIT_COLS)
    df = raw.copy()
    entity = (
        _col(df, "entity_id")
        .fillna(_col(df, "order_id"))
        .fillna(_col(df, "payment_id"))
        .fillna(_col(df, "movement_id"))
        .fillna("-")
    )
    actor = _col(df, "actor_id").fillna(_col(df, "producer")).fillna(_col(df, "_event_subject"))
    action = _col(df, "action").where(_col(df, "_event_subject") == "kantin.audit.recorded", _col(df, "_event_subject"))
    detail_fields = ["entity_type", "product_id", "qty", "amount", "method", "status", "delta", "stock_after", "result"]

    def detail(row):
        parts = [f"{k}={row[k]}" for k in detail_fields
                 if k in row and pd.notna(row[k])]
        return "; ".join(parts)

    out = pd.DataFrame({
        "event_id": _col(df, "event_id").fillna(_col(df, "_event_id")),
        "actor": actor.astype(str),
        "action": action.fillna(_col(df, "_event_subject")).astype(str),
        "entity_id": entity.astype(str),
        "detail": df.apply(detail, axis=1),
        "trace_id": _col(df, "trace_id", "").fillna("").astype(str),
        "request_id": _col(df, "request_id", "").fillna("").astype(str),
        "created_at": _dt(df, "_occurred_at"),
        "_ingested_at": _dt(df, "_ingested_at"),
    })
    return _dedupe(out)


def build_silver(raw: pd.DataFrame) -> dict[str, pd.DataFrame]:
    tables = {
        "orders": _orders(raw),
        "payments": _payments(raw),
        "inventory": _inventory(raw),
        "audit": _audit(raw),
    }
    return tables


def write_silver(lake: Lake, tables: dict[str, pd.DataFrame]) -> dict[str, int]:
    counts = {}
    for name, df in tables.items():
        buf = io.BytesIO()
        df.to_parquet(buf, index=False)
        lake.write_bytes(f"silver/{name}/{name}.parquet", buf.getvalue())
        counts[name] = int(len(df))
    return counts


def read_silver(lake: Lake, name: str) -> pd.DataFrame:
    key = f"silver/{name}/{name}.parquet"
    if not lake.exists(key):
        return pd.DataFrame()
    return pd.read_parquet(io.BytesIO(lake.read_bytes(key)))


def run_silver(lake: Lake) -> dict[str, int]:
    raw = load_bronze(lake)
    tables = build_silver(raw)
    return write_silver(lake, tables)
