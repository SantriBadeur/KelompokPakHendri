"""Lima uji kualitas data. Uji gagal -> gold tidak boleh diperbarui."""
import json
from datetime import datetime, timezone

import pandas as pd

from .config import settings
from .lake import Lake


class DQError(RuntimeError):
    pass


def _result(name, passed, detail, violations=0):
    return {"name": name, "passed": bool(passed), "detail": detail,
            "violations": int(violations)}


def check_not_null(tables):
    required = {
        "orders": ["event_id", "order_id", "student_key", "product_id", "amount"],
        "payments": ["event_id", "payment_id", "order_id", "amount", "status"],
        "inventory": ["event_id", "movement_id", "product_id", "delta"],
    }
    bad = []
    for table, cols in required.items():
        df = tables.get(table, pd.DataFrame())
        for col in cols:
            if col not in df.columns:
                bad.append(f"{table}.{col} tidak ada")
                continue
            n = int(df[col].isna().sum())
            if n:
                bad.append(f"{table}.{col}: {n} null")
    return _result("not_null", not bad, "; ".join(bad) or "tidak ada null pada kolom wajib", len(bad))


def check_unique(tables):
    bad = []
    for name, df in tables.items():
        if "event_id" in df.columns:
            n = int(df["event_id"].duplicated().sum())
            if n:
                bad.append(f"{name}.event_id: {n} duplikat")
        if name == "orders" and "order_id" in df.columns:
            n = int(df["order_id"].duplicated().sum())
            if n:
                bad.append(f"orders.order_id: {n} duplikat")
    return _result("unique", not bad, "; ".join(bad) or "event_id unik", len(bad))


def check_range(tables):
    bad = []
    o = tables.get("orders", pd.DataFrame())
    if len(o):
        qty = pd.to_numeric(o["qty"], errors="coerce")
        n = int(((qty < 1) | (qty > 20)).sum())
        if n:
            bad.append(f"orders.qty di luar 1..20: {n}")
        amount = pd.to_numeric(o["amount"], errors="coerce")
        n = int(((amount <= 0) | amount.isna()).sum())
        if n:
            bad.append(f"orders.amount <= 0: {n}")
    p = tables.get("payments", pd.DataFrame())
    if len(p):
        amount = pd.to_numeric(p["amount"], errors="coerce")
        n = int(((amount <= 0) | amount.isna()).sum())
        if n:
            bad.append(f"payments.amount <= 0: {n}")
        n = int((~p["status"].isin(["completed", "failed"])).sum())
        if n:
            bad.append(f"payments.status tidak dikenal: {n}")
    return _result("range", not bad, "; ".join(bad) or "rentang nilai valid", len(bad))


def check_referential(tables):
    bad = []
    orders = tables.get("orders", pd.DataFrame())
    oids = set(orders["order_id"].dropna().astype(str)) if "order_id" in orders.columns else set()
    for name in ("payments", "inventory"):
        df = tables.get(name, pd.DataFrame())
        if len(df) and "order_id" in df.columns:
            orphans = ~df["order_id"].astype(str).isin(oids)
            n = int(orphans.sum())
            if n:
                bad.append(f"{name}.order_id tanpa order induk: {n}")
    return _result("referential_integrity", not bad,
                   "; ".join(bad) or "semua order_id punya induk", len(bad))


def check_freshness(tables, max_age_minutes):
    stamps = []
    for name in ("orders", "payments", "inventory"):
        df = tables.get(name, pd.DataFrame())
        if len(df) and "created_at" in df.columns:
            s = pd.to_datetime(df["created_at"], errors="coerce", utc=True).max()
            if pd.notna(s):
                stamps.append(s)
    if not stamps:
        return _result("freshness", False, "tidak ada timestamp data", 1)
    newest = max(stamps)
    age_min = (pd.Timestamp.now(tz="UTC") - newest).total_seconds() / 60
    ok = age_min <= max_age_minutes
    return _result(
        "freshness", ok,
        f"data terbaru {age_min:.1f} menit lalu (batas {max_age_minutes} menit)",
        0 if ok else 1,
    )


def run_checks(tables, lake: Lake | None = None, max_age_minutes: int | None = None):
    limit = settings().dq_max_age_minutes if max_age_minutes is None else max_age_minutes
    results = [
        check_not_null(tables),
        check_unique(tables),
        check_range(tables),
        check_referential(tables),
        check_freshness(tables, limit),
    ]
    report = {
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "passed": all(r["passed"] for r in results),
        "results": results,
        "counts": {k: int(len(v)) for k, v in tables.items()},
    }
    if lake is not None:
        lake.write_bytes(
            "_dq/dq_results.json",
            json.dumps(report, indent=2).encode(),
            "application/json",
        )
    if not report["passed"]:
        failed = [r["name"] for r in results if not r["passed"]]
        raise DQError(f"Uji kualitas gagal: {', '.join(failed)}")
    return report


def run_dq(lake: Lake):
    from .silver import read_silver

    tables = {name: read_silver(lake, name) for name in ("orders", "payments", "inventory")}
    return run_checks(tables, lake=lake)
