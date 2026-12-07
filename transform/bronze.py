"""Membaca seluruh event bronze dan meratakannya menjadi DataFrame."""
import gzip
import io
import json

import pandas as pd

from .lake import Lake


def load_bronze(lake: Lake) -> pd.DataFrame:
    keys = [k for k in lake.list_keys("bronze/events/") if k.endswith(".jsonl.gz")]
    rows = []
    for key in keys:
        raw = gzip.decompress(lake.read_bytes(key)).decode("utf-8")
        for line in raw.splitlines():
            if not line.strip():
                continue
            rec = json.loads(line)
            data = rec.get("data") or {}
            flat = {**rec, **data}
            flat["_event_subject"] = rec.get("_source") or rec.get("subject")
            flat["_event_id"] = rec.get("event_id")
            flat["_occurred_at"] = rec.get("occurred_at")
            flat["_batch_id"] = rec.get("_batch_id")
            flat["_ingested_at"] = rec.get("_ingested_at")
            rows.append(flat)
    if not rows:
        return pd.DataFrame()
    df = pd.DataFrame(rows)
    for col in ("_occurred_at", "_ingested_at"):
        if col in df.columns:
            df[col] = pd.to_datetime(df[col], errors="coerce", utc=True)
    return df
