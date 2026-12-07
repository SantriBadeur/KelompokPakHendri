"""Order service: membuat pesanan, menyimpan ke PostgreSQL, publish event NATS."""
import json
import logging
from contextlib import asynccontextmanager
from typing import Optional

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field

from .common import connect_db, connect_nats, new_id, publish

log = logging.getLogger("order")
logging.basicConfig(level=logging.INFO)


class OrderIn(BaseModel):
    student_id: str
    product_id: str
    qty: int = Field(default=1, ge=1, le=20)


class OrderOut(BaseModel):
    id: str
    status: str
    amount: float


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.db = await connect_db()
    app.state.nc, app.state.js = await connect_nats()
    yield
    await app.state.nc.drain()
    await app.state.db.close()


app = FastAPI(title="Kantin Order Service", lifespan=lifespan)


@app.get("/health")
async def health():
    return {"status": "ok", "service": "order"}


@app.post("/orders", response_model=OrderOut, status_code=201)
async def create_order(body: OrderIn):
    db = app.state.db
    order_id = new_id()
    async with db.acquire() as con:
        async with con.transaction():
            student = await con.fetchrow(
                "SELECT id, name, faculty FROM app.students WHERE id = $1", body.student_id
            )
            if not student:
                raise HTTPException(404, "student tidak ditemukan")

            product = await con.fetchrow(
                "SELECT id, name, category, price, stock FROM app.products "
                "WHERE id = $1 FOR UPDATE",
                body.product_id,
            )
            if not product:
                raise HTTPException(404, "product tidak ditemukan")
            if product["stock"] < body.qty:
                raise HTTPException(409, f"stok kurang (tersisa {product['stock']})")

            amount = float(product["price"]) * body.qty
            await con.execute(
                "INSERT INTO app.orders "
                "(id, student_id, product_id, qty, unit_price, amount, status, event_id) "
                "VALUES ($1,$2,$3,$4,$5,$6,'pending',$7)",
                order_id, body.student_id, body.product_id, body.qty,
                product["price"], amount, new_id(),
            )
            await con.execute(
                "INSERT INTO app.audit_log (actor, action, entity, payload) "
                "VALUES ($1,$2,$3,$4::jsonb)",
                body.student_id, "order.created", f"order:{order_id}",
                json.dumps({"product_id": body.product_id, "qty": body.qty, "amount": amount}),
            )

    # Fire-and-forget dari sudut pandang aplikasi: aplikasi tidak menunggu konsumen.
    # JetStream tetap menyimpan event agar tidak hilang saat konsumen restart.
    await publish(
        app.state.js,
        "kantin.order.created",
        {
            "order_id": order_id,
            "student_id": student["id"],
            "student_name": student["name"],
            "faculty": student["faculty"],
            "product_id": product["id"],
            "product_name": product["name"],
            "category": product["category"],
            "qty": body.qty,
            "unit_price": float(product["price"]),
            "amount": amount,
            "status": "pending",
            "created_at": None,  # diisi silver dari occurred_at
        },
    )
    return OrderOut(id=order_id, status="pending", amount=amount)


@app.get("/orders/{order_id}")
async def get_order(order_id: str):
    db = app.state.db
    async with db.acquire() as con:
        row = await con.fetchrow(
            "SELECT o.*, p.name AS product_name, p.status AS payment_status, "
            "p.method AS payment_method FROM app.orders o "
            "LEFT JOIN app.payments p ON p.order_id = o.id WHERE o.id = $1",
            order_id,
        )
    if not row:
        raise HTTPException(404, "order tidak ditemukan")
    return dict(row)


@app.get("/orders")
async def list_orders(limit: int = 20):
    db = app.state.db
    async with db.acquire() as con:
        rows = await con.fetch(
            "SELECT o.id, o.student_id, o.product_id, o.qty, o.amount, o.status, "
            "o.created_at, p.status AS payment_status "
            "FROM app.orders o LEFT JOIN app.payments p ON p.order_id = o.id "
            "ORDER BY o.created_at DESC LIMIT $1",
            min(limit, 100),
        )
    return [dict(r) for r in rows]
