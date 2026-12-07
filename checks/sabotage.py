"""Menyuntikkan satu event pembayaran dengan order_id yatim (untuk demo DQ gagal).

Setelah dijalankan, tunggu ingestor menulis bronze, lalu trigger DAG.
Uji referential_integrity akan FAIL dan task build_gold tidak dijalankan.
Pulihkan dengan: python checks/recover.py
"""
import asyncio
import json
import os
import uuid
from datetime import datetime, timezone

import nats

ORPHAN = "00000000-0000-0000-0000-000000000000"


async def main():
    url = os.getenv("NATS_URL", "nats://localhost:4222")
    nc = await nats.connect(url)
    js = nc.jetstream()
    payload = {
        "event_id": str(uuid.uuid4()),
        "subject": "kantin.payment.completed",
        "occurred_at": datetime.now(timezone.utc).isoformat(),
        "producer": "sabotage",
        "data": {
            "payment_id": str(uuid.uuid4()),
            "order_id": ORPHAN,
            "student_id": "STU001",
            "student_name": "Shanaya Balghis Riyona",
            "faculty": "Teknik Informatika",
            "product_id": "PRD-001",
            "product_name": "Nasi Ayam Geprek",
            "category": "makanan",
            "qty": 1,
            "amount": 18000,
            "method": "qris",
            "status": "completed",
            "created_at": datetime.now(timezone.utc).isoformat(),
        },
    }
    await js.publish("kantin.payment.completed", json.dumps(payload).encode())
    print(f"Event yatim dikirim (order_id={ORPHAN}). Tunggu bronze, lalu trigger DAG.")
    await nc.drain()


if __name__ == "__main__":
    asyncio.run(main())
