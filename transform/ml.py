"""Fitur gold + deteksi anomali sederhana (Isolation Forest) untuk nilai tambah ML."""
import io
import logging

import pandas as pd

from .gold import read_gold
from .lake import Lake

log = logging.getLogger("ml")

COLS = [
    "student_key", "faculty", "orders", "revenue", "avg_amount", "max_amount",
    "failed", "failure_rate", "anomaly_score", "is_anomaly",
]


def build_anomaly(fact: pd.DataFrame) -> pd.DataFrame:
    if fact is None or not len(fact):
        return pd.DataFrame(columns=COLS)
    df = fact.copy()
    df["amount"] = pd.to_numeric(df["amount"], errors="coerce").fillna(0)
    paid = df[df["payment_status"] == "completed"]
    agg = df.groupby("student_key", as_index=False).agg(
        faculty=("faculty", "last"),
        orders=("order_id", "nunique"),
        revenue=("amount", "sum"),
        avg_amount=("amount", "mean"),
        max_amount=("amount", "max"),
        failed=("payment_status", lambda s: int((s == "failed").sum())),
    )
    if len(paid):
        rev = paid.groupby("student_key", as_index=False)["amount"].sum().rename(columns={"amount": "revenue"})
        agg = agg.drop(columns=["revenue"]).merge(rev, on="student_key", how="left").fillna({"revenue": 0})
    agg["failure_rate"] = (agg["failed"] / agg["orders"].replace(0, pd.NA)).fillna(0).round(4)

    features = ["orders", "revenue", "avg_amount", "max_amount", "failed", "failure_rate"]
    X = agg[features].astype(float).fillna(0)
    if len(agg) >= 10:
        from sklearn.ensemble import IsolationForest

        model = IsolationForest(n_estimators=200, contamination=0.1, random_state=42)
        model.fit(X)
        agg["anomaly_score"] = model.score_samples(X).round(4)
        agg["is_anomaly"] = model.predict(X) == -1
    else:
        z = (X["revenue"] - X["revenue"].mean()) / (X["revenue"].std(ddof=0) or 1)
        agg["anomaly_score"] = z.round(4)
        agg["is_anomaly"] = z.abs() > 2

    return agg[COLS].sort_values(["is_anomaly", "anomaly_score"], ascending=[False, True])


def run_ml(lake: Lake) -> int:
    fact = read_gold(lake, "fact_orders")
    flags = build_anomaly(fact)
    buf = io.BytesIO()
    flags.to_parquet(buf, index=False)
    lake.write_bytes("gold/anomaly_flags/anomaly_flags.parquet", buf.getvalue())
    from .gold import load_warehouse

    load_warehouse({"anomaly_flags": flags})
    return int(len(flags))
