"""Gateway + UI sederhana: memilih menu, membuat pesanan, melihat status."""
import logging
import os
from contextlib import asynccontextmanager

import httpx
from fastapi import FastAPI, Form, Request
from fastapi.responses import HTMLResponse, RedirectResponse
from fastapi.staticfiles import StaticFiles
from fastapi.templating import Jinja2Templates

from .common import connect_db

log = logging.getLogger("gateway")
logging.basicConfig(level=logging.INFO)
ORDER_URL = os.getenv("ORDER_URL", "http://order:8000")
BASE = os.path.dirname(__file__)

templates = Jinja2Templates(directory=os.path.join(BASE, "templates"))


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.db = await connect_db()
    yield
    await app.state.db.close()


app = FastAPI(title="Kantin Kampus", lifespan=lifespan)
app.mount("/static", StaticFiles(directory=os.path.join(BASE, "static")), name="static")


@app.get("/health")
async def health():
    return {"status": "ok", "service": "gateway"}


@app.get("/", response_class=HTMLResponse)
async def index(request: Request, ok: str = "", err: str = ""):
    db = app.state.db
    async with db.acquire() as con:
        products = await con.fetch(
            "SELECT id, name, category, price, stock FROM app.products ORDER BY category, name"
        )
        students = await con.fetch("SELECT id, name, faculty FROM app.students ORDER BY name")
        orders = await con.fetch(
            "SELECT o.id, o.student_id, o.product_id, o.qty, o.amount, o.status, "
            "o.created_at, p.status AS payment_status, p.method "
            "FROM app.orders o LEFT JOIN app.payments p ON p.order_id = o.id "
            "ORDER BY o.created_at DESC LIMIT 12"
        )
        summary = await con.fetchrow(
            "SELECT (SELECT count(*) FROM app.orders) AS orders, "
            "(SELECT coalesce(sum(amount),0) FROM app.orders WHERE status='paid') AS revenue, "
            "(SELECT count(*) FROM app.payments WHERE status='failed') AS failed"
        )
    return templates.TemplateResponse(
        "index.html",
        {
            "request": request,
            "products": [dict(r) for r in products],
            "students": [dict(r) for r in students],
            "orders": [dict(r) for r in orders],
            "summary": dict(summary),
            "ok": ok,
            "err": err,
        },
    )


@app.post("/orders")
async def create_order(
    student_id: str = Form(...), product_id: str = Form(...), qty: int = Form(1)
):
    try:
        async with httpx.AsyncClient(timeout=10) as client:
            r = await client.post(
                f"{ORDER_URL}/orders",
                json={"student_id": student_id, "product_id": product_id, "qty": qty},
            )
        if r.status_code >= 400:
            detail = r.json().get("detail", r.text)
            return RedirectResponse(f"/?err={detail}", status_code=303)
        order_id = r.json()["id"]
        return RedirectResponse(f"/?ok=Pesanan+{order_id[:8]}+dibuat", status_code=303)
    except Exception as exc:
        log.exception("gagal membuat order")
        return RedirectResponse(f"/?err={exc}", status_code=303)
