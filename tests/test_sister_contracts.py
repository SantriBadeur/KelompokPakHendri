"""Uji kontrak integrasi SISTER <-> Data Engineering dan kompatibilitas event."""
import gzip
import json
import os
import shutil
import tempfile
import unittest
import uuid
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class SisterIntegrationContractTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="kantin-contract-")
        os.environ["LAKE_MODE"] = "local"
        os.environ["LAKE_DIR"] = self.tmp
        os.environ["WAREHOUSE_DSN"] = ""
        os.environ["PII_SALT"] = "contract-salt"
        os.environ["DQ_MAX_AGE_MINUTES"] = "100000"

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def test_01_audit_and_adjusted_events_do_not_break_silver_dq_gold(self):
        from transform.dq import run_dq
        from transform.gold import read_gold, run_gold
        from transform.lake import Lake
        from transform.silver import read_silver, run_silver

        now = datetime.now(timezone.utc).isoformat()
        oid = str(uuid.uuid4())
        trace_id = "4bf92f3577b34da6a3ce929d0e0e4736"
        req_id = "req-001"

        events = [
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.order.created",
                "occurred_at": now,
                "producer": "order-service",
                "trace_id": trace_id,
                "request_id": req_id,
                "_ingested_at": now,
                "_source": "kantin.order.created",
                "_batch_id": "b1",
                "data": {
                    "order_id": oid,
                    "student_id": "STU001",
                    "student_name": "Shanaya",
                    "faculty": "Teknik Informatika",
                    "product_id": "PRD-001",
                    "product_name": "Nasi Ayam Geprek",
                    "category": "makanan",
                    "qty": 2,
                    "unit_price": 18000,
                    "amount": 36000,
                    "payment_method": "qris",
                    "status": "pending",
                    "created_at": now,
                },
            },
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.payment.completed",
                "occurred_at": now,
                "producer": "payment-service",
                "trace_id": trace_id,
                "request_id": req_id,
                "_ingested_at": now,
                "_source": "kantin.payment.completed",
                "_batch_id": "b1",
                "data": {
                    "payment_id": str(uuid.uuid4()),
                    "order_id": oid,
                    "student_id": "STU001",
                    "student_name": "Shanaya",
                    "faculty": "Teknik Informatika",
                    "product_id": "PRD-001",
                    "product_name": "Nasi Ayam Geprek",
                    "category": "makanan",
                    "qty": 2,
                    "amount": 36000,
                    "method": "qris",
                    "status": "completed",
                    "created_at": now,
                },
            },
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.inventory.updated",
                "occurred_at": now,
                "producer": "inventory-service",
                "trace_id": trace_id,
                "request_id": req_id,
                "_ingested_at": now,
                "_source": "kantin.inventory.updated",
                "_batch_id": "b1",
                "data": {
                    "movement_id": str(uuid.uuid4()),
                    "order_id": oid,
                    "product_id": "PRD-001",
                    "product_name": "Nasi Ayam Geprek",
                    "category": "makanan",
                    "delta": -2,
                    "stock_after": 118,
                    "reason": "sale",
                    "created_at": now,
                },
            },
            # Admin stock restock memakai subject terpisah agar tidak memicu false positive DQ orphan
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.inventory.adjusted",
                "occurred_at": now,
                "producer": "inventory-service",
                "trace_id": trace_id,
                "request_id": req_id,
                "_ingested_at": now,
                "_source": "kantin.inventory.adjusted",
                "_batch_id": "b1",
                "data": {
                    "movement_id": str(uuid.uuid4()),
                    "product_id": "PRD-001",
                    "product_name": "Nasi Ayam Geprek",
                    "category": "makanan",
                    "delta": 20,
                    "stock_after": 138,
                    "reason": "restock",
                    "created_at": now,
                },
            },
            # Audit event dari Audit Service
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.audit.recorded",
                "occurred_at": now,
                "producer": "audit-service",
                "trace_id": trace_id,
                "request_id": req_id,
                "_ingested_at": now,
                "_source": "kantin.audit.recorded",
                "_batch_id": "b1",
                "data": {
                    "audit_id": str(uuid.uuid4()),
                    "actor_id": "STU001",
                    "actor_role": "student",
                    "action": "order.created",
                    "entity_type": "order",
                    "entity_id": oid,
                    "source_ip": "127.0.0.1",
                    "request_id": req_id,
                    "trace_id": trace_id,
                    "occurred_at": now,
                    "result": "success",
                },
            },
        ]

        lake = Lake.from_env()
        body = gzip.compress(("\n".join(json.dumps(e) for e in events) + "\n").encode(), mtime=0)
        lake.write_bytes("bronze/events/dt=2026-12-08/hour=01/b1.jsonl.gz", body)

        counts = run_silver(lake)
        self.assertEqual(counts["orders"], 1)
        self.assertEqual(counts["payments"], 1)
        self.assertEqual(counts["inventory"], 1)
        self.assertEqual(counts["audit"], 5)

        audit_df = read_silver(lake, "audit")
        self.assertIn("trace_id", audit_df.columns)
        self.assertTrue((audit_df["trace_id"] == trace_id).all())

        dq_report = run_dq(lake)
        self.assertTrue(dq_report["passed"])

        gold_counts = run_gold(lake)
        self.assertGreaterEqual(gold_counts["audit_trail"], 5)
        self.assertEqual(len(read_gold(lake, "audit_trail")), 5)

    def test_02_audit_only_bronze_does_not_crash_silver_audit(self):
        from transform.lake import Lake
        from transform.silver import run_silver

        now = datetime.now(timezone.utc).isoformat()
        events = [
            {
                "event_id": str(uuid.uuid4()),
                "subject": "kantin.audit.recorded",
                "occurred_at": now,
                "producer": "audit-service",
                "trace_id": "abcd",
                "request_id": "req-9",
                "_ingested_at": now,
                "_source": "kantin.audit.recorded",
                "_batch_id": "b2",
                "data": {
                    "audit_id": str(uuid.uuid4()),
                    "actor_id": "ADM001",
                    "actor_role": "admin",
                    "action": "user.login",
                    "entity_type": "user",
                    "entity_id": "ADM001",
                    "result": "success",
                },
            }
        ]
        lake = Lake.from_env()
        body = gzip.compress(("\n".join(json.dumps(e) for e in events) + "\n").encode(), mtime=0)
        lake.write_bytes("bronze/events/dt=2026-12-08/hour=01/b2.jsonl.gz", body)
        counts = run_silver(lake)
        self.assertEqual(counts["audit"], 1)
        self.assertEqual(counts["orders"], 0)

    def test_03_architecture_static_guarantees(self):
        # Pastikan tidak ada secret/password hardcoded di compose & migration
        for fname in ["compose.node1.yaml", "compose.node2.yaml"]:
            text = (ROOT / fname).read_text(encoding="utf-8")
            self.assertIn("OTEL_EXPORTER_OTLP_ENDPOINT", text)
            self.assertNotIn("ganti-password", text)
        node3 = (ROOT / "compose.node3.yaml").read_text(encoding="utf-8")
        self.assertIn("COLLECTOR_OTLP_ENABLED", node3)
        self.assertIn("16686:16686", node3)
        # Pastikan audit_db punya trigger & revoke UPDATE/DELETE
        audit_perm = (ROOT / "database" / "audit_db" / "02_permissions.sql").read_text(encoding="utf-8")
        self.assertIn("REVOKE UPDATE, DELETE", audit_perm)
        audit_init = (ROOT / "database" / "audit_db" / "01_init.sql").read_text(encoding="utf-8")
        self.assertIn("BEFORE UPDATE OR DELETE", audit_init)


if __name__ == "__main__":
    unittest.main()
