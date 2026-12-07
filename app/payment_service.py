"""Payment service: konsumsi order.created, simulasikan pembayaran, publish hasil."""
import asyncio
import json
import logging
import os
import random
from contextlib import asynccontextmanager

from fastapi import FastAPI

from .common import connect_db, connect_nats, consume, new_id, publish, utcnow

log = logging.getLogger("payment")
logging.basicConfig(level=logging.INFO)
FAIL_RATE = float(os.getenv("PAYMENT_FAIL_RATE", "0.12"))
METHODS = ["qris", "ewallet", "card"]


async def handle(payload: dict):
    db = app.state.db
    data = payload["data"]
    order_id = data["order_id"]
    status = "failed" if random.random() < FAIL_RATE else "completed"
    payment_id = new_id()
    method = random.choice(METHODS)
    created_at = utcnow()

    async with db.acquire() as con:
        async with con.transaction():
            inserted = await con.fetchrow(
                "INSERT INTO app.payments "
                "(id, order_id, amount, method, status, event_id, created_at) "
                "VALUES ($1,$2,$3,$4,$5,$6,$7) "
                "ON CONFLICT (order_id) DO NOTHING RETURNING id",
                payment_id, order_id, data["amount"], method, status,
                payload["event_id"], created_at,
            )
            if not inserted:
                log.info("payment untuk order %s sudah ada, dilewati", order_id)
                return
            await con.execute(
                "UPDATE app.orders SET status = $2 WHERE id = $1",
                order_id, "paid" if status == "completed" else "failed",
            )
            await con.execute(
                "INSERT INTO app.audit_log (actor, action, entity, payload) "
                "VALUES ($1,$2,$3,$4::jsonb)",
                "payment-service", f"payment.{status}", f"payment:{payment_id}",
                json.dumps({"order_id": order_id, "method": method, "amount": data["amount"]}),
            )

    subject = "kantin.payment.completed" if status == "completed" else "kantin.payment.failed"
    await publish(
        app.state.js,
        subject,
        {
            "payment_id": payment_id,
            "order_id": order_id,
            "student_id": data["student_id"],
            "student_name": data["student_name"],
            "faculty": data["faculty"],
            "product_id": data["product_id"],
            "product_name": data["product_name"],
            "category": data["category"],
            "qty": data["qty"],
            "amount": data["amount"],
            "method": method,
            "status": status,
            "created_at": created_at.isoformat(),
        },
    )


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.db = await connect_db()
    app.state.nc, app.state.js = await connect_nats()
    task = asyncio.create_task(
        consume(app.state.js, "kantin.order.created", "payment-svc", handle)
    )
    yield
    task.cancel()
    await app.state.nc.drain()
    await app.state.db.close()


app = FastAPI(title="Kantin Payment Service", lifespan=lifespan)


@app.get("/health")
async def health():
    return {"status": "ok", "service": "payment"}
