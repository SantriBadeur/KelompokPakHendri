"""Uji pipeline tanpa Docker: bronze lokal -> silver -> DQ -> gold -> ML."""
import gzip
import json
import os
import shutil
import tempfile
import unittest
import uuid
from datetime import datetime, timezone

TMP = tempfile.mkdtemp(prefix="kantin-test-")
os.environ.update(
    LAKE_MODE="local",
    LAKE_DIR=TMP,
    WAREHOUSE_DSN="",
    PII_SALT="test-salt",
    DQ_MAX_AGE_MINUTES="100000",
)

from transform.dq import DQError, run_checks  # noqa: E402
from transform.gold import read_gold, run_gold  # noqa: E402
from transform.lake import Lake  # noqa: E402
from transform.ml import run_ml  # noqa: E402
from transform.silver import read_silver, run_silver  # noqa: E402

NOW = datetime.now(timezone.utc).isoformat()


def ev(subject, data):
    return {
        "event_id": str(uuid.uuid4()),
        "subject": subject,
        "occurred_at": NOW,
        "producer": "test",
        "data": data,
        "_ingested_at": NOW,
        "_source": subject,
        "_batch_id": "batch-test",
    }


def seed(lake: Lake):
    orders = [
        ("STU001", "Shanaya", "Teknik Informatika", "PRD-001", "Nasi Ayam Geprek", "makanan", 1, 18000),
        ("STU002", "Thoriq", "Teknik Informatika", "PRD-004", "Es Teh Manis", "minuman", 3, 5000),
        ("STU003", "Nadia", "Sistem Informasi", "PRD-002", "Nasi Rendang", "makanan", 2, 22000),
    ]
    recs = []
    ids = []
    for sid, name, fac, pid, pname, cat, qty, price in orders:
        oid = str(uuid.uuid4())
        ids.append((oid, sid, name, fac, pid, pname, cat, qty, price))
        recs.append(ev("kantin.order.created", {
            "order_id": oid, "student_id": sid, "student_name": name,
            "faculty": fac, "product_id": pid, "product_name": pname,
            "category": cat, "qty": qty, "unit_price": price,
            "amount": price * qty, "status": "pending", "created_at": None,
        }))
    for oid, sid, name, fac, pid, pname, cat, qty, price in ids[:2]:
        recs.append(ev("kantin.payment.completed", {
            "payment_id": str(uuid.uuid4()), "order_id": oid, "student_id": sid,
            "student_name": name, "faculty": fac, "product_id": pid,
            "product_name": pname, "category": cat, "qty": qty,
            "amount": price * qty, "method": "qris", "status": "completed",
            "created_at": NOW,
        }))
    oid, sid, name, fac, pid, pname, cat, qty, price = ids[0]
    recs.append(ev("kantin.inventory.updated", {
        "movement_id": str(uuid.uuid4()), "order_id": oid, "product_id": pid,
        "product_name": pname, "category": cat, "delta": -qty,
        "stock_after": 100, "reason": "sale", "created_at": NOW,
    }))
    body = gzip.compress(("\n".join(json.dumps(r) for r in recs) + "\n").encode(), mtime=0)
    lake.write_bytes("bronze/events/dt=2025-12-07/hour=10/batch-test.jsonl.gz", body)


class PipelineTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.lake = Lake.from_env()
        seed(cls.lake)

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(TMP, ignore_errors=True)

    def test_01_silver_masking(self):
        counts = run_silver(self.lake)
        self.assertEqual(counts["orders"], 3)
        self.assertEqual(counts["payments"], 2)
        self.assertEqual(counts["inventory"], 1)
        orders = read_silver(self.lake, "orders")
        self.assertNotIn("student_id", orders.columns)
        self.assertNotIn("student_name", orders.columns)
        self.assertTrue((orders["student_key"].str.len() == 16).all())
        self.assertTrue((orders["status"] == "pending").all())

    def test_02_dq_pass(self):
        report = run_checks({
            "orders": read_silver(self.lake, "orders"),
            "payments": read_silver(self.lake, "payments"),
            "inventory": read_silver(self.lake, "inventory"),
        }, lake=self.lake)
        self.assertTrue(report["passed"], report)

    def test_03_gold_and_ml(self):
        run_gold(self.lake)
        daily = read_gold(self.lake, "sales_daily")
        self.assertEqual(int(daily["orders"].sum()), 3)
        self.assertGreater(float(daily["revenue"].sum()), 0)
        top = read_gold(self.lake, "top_products")
        self.assertGreaterEqual(len(top), 1)
        n = run_ml(self.lake)
        self.assertGreaterEqual(n, 1)
        self.assertFalse(read_gold(self.lake, "anomaly_flags").empty)

    def test_04_idempotent(self):
        before = read_gold(self.lake, "sales_daily").to_dict("records")
        run_silver(self.lake)
        run_gold(self.lake)
        after = read_gold(self.lake, "sales_daily").to_dict("records")
        self.assertEqual(before, after)

    def test_05_dq_fails_on_orphan(self):
        tables = {
            "orders": read_silver(self.lake, "orders"),
            "payments": read_silver(self.lake, "payments"),
            "inventory": read_silver(self.lake, "inventory"),
        }
        orphan = tables["payments"].iloc[[0]].copy()
        orphan["event_id"] = str(uuid.uuid4())
        orphan["order_id"] = "00000000-0000-0000-0000-000000000000"
        tables["payments"] = __import__("pandas").concat([tables["payments"], orphan], ignore_index=True)
        with self.assertRaises(DQError):
            run_checks(tables)


if __name__ == "__main__":
    unittest.main()
