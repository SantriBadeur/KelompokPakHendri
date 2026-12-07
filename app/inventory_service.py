"""Inventory service: konsumsi payment.completed, kurangi stok, catat pergerakan."""
import asyncio
import json
import logging
from contextlib import asynccontextmanager

from fastapi import FastAPI

from .common import connect_db, connect_nats, consume, new_id, publish, utcnow

log = logging.getLogger("inventory")
logging.basicConfig(level=logging.INFO)


async def handle(payload: dict):
    db = app.state.db
    data = payload["data"]
    order_id = data["order_id"]
    qty = int(data["qty"])
    movement_id = new_id()
    created_at = utcnow()

    async with db.acquire() as con:
        async with con.transaction():
            inserted = await con.fetchrow(
                "INSERT INTO app.inventory_movements "
                "(id, order_id, product_id, delta, reason, event_id, created_at) "
                "VALUES ($1,$2,$3,$4,'sale',$5,$6) "
                "ON CONFLICT (order_id) DO NOTHING RETURNING id",
                movement_id, order_id, data["product_id"], -qty,
                payload["event_id"], created_at,
            )
            if not inserted:
                log.info("movement untuk order %s sudah ada, dilewati", order_id)
                return
            await con.execute(
                "UPDATE app.products SET stock = GREATEST(stock - $2, 0) WHERE id = $1",
                data["product_id"], qty,
            )
            stock = await con.fetchval(
                "SELECT stock FROM app.products WHERE id = $1", data["product_id"]
            )
            await con.execute(
                "INSERT INTO app.audit_log (actor, action, entity, payload) "
                "VALUES ($1,$2,$3,$4::jsonb)",
                "inventory-service", "inventory.updated", f"product:{data['product_id']}",
                json.dumps({"order_id": order_id, "delta": -qty, "stock_after": stock}),
            )

    await publish(
        app.state.js,
        "kantin.inventory.updated",
        {
            "movement_id": movement_id,
            "order_id": order_id,
            "product_id": data["product_id"],
            "product_name": data["product_name"],
            "category": data["category"],
            "delta": -qty,
            "stock_after": stock,
            "reason": "sale",
            "created_at": created_at.isoformat(),
        },
    )


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.db = await connect_db()
    app.state.nc, app.state.js = await connect_nats()
    task = asyncio.create_task(
        consume(app.state.js, "kantin.payment.completed", "inventory-svc", handle)
    )
    yield
    task.cancel()
    await app.state.nc.drain()
    await app.state.db.close()


app = FastAPI(title="Kantin Inventory Service", lifespan=lifespan)


@app.get("/health")
async def health():
    return {"status": "ok", "service": "inventory"}
