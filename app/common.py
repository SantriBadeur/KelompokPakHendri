"""Utilitas bersama: koneksi PostgreSQL, NATS JetStream, dan envelope event."""
import asyncio
import json
import logging
import os
import uuid
from datetime import datetime, timezone

import asyncpg
import nats

DB_DSN = os.getenv(
    "DB_DSN", "postgresql://kantin:kantin@localhost:5432/kantin"
)
NATS_URL = os.getenv("NATS_URL", "nats://localhost:4222")
STREAM = "KANTIN"
STREAM_SUBJECTS = ["kantin.>"]

log = logging.getLogger("kantin")


def utcnow() -> datetime:
    return datetime.now(timezone.utc)


def new_id() -> str:
    return str(uuid.uuid4())


def envelope(subject: str, data: dict) -> dict:
    """Amplop event: id unik + waktu + payload. Dipakai untuk idempotensi."""
    return {
        "event_id": new_id(),
        "subject": subject,
        "occurred_at": utcnow().isoformat(),
        "producer": os.getenv("SERVICE_NAME", "kantin-app"),
        "data": data,
    }


async def connect_db(retries: int = 40) -> asyncpg.Pool:
    last = None
    for _ in range(retries):
        try:
            return await asyncpg.create_pool(DB_DSN, min_size=1, max_size=5)
        except Exception as exc:  # PostgreSQL belum siap
            last = exc
            log.warning("PostgreSQL belum siap: %s", exc)
            await asyncio.sleep(2)
    raise RuntimeError(f"PostgreSQL tidak dapat dihubungi: {last}")


async def connect_nats(retries: int = 40):
    last = None
    for _ in range(retries):
        try:
            nc = await nats.connect(NATS_URL, max_reconnect_attempts=-1)
            js = nc.jetstream()
            try:
                await js.stream_info(STREAM)
            except Exception:
                await js.add_stream(
                    name=STREAM,
                    subjects=STREAM_SUBJECTS,
                    storage="file",
                    max_msgs=2_000_000,
                    max_age=7 * 24 * 3600,
                )
            return nc, js
        except Exception as exc:
            last = exc
            log.warning("NATS belum siap: %s", exc)
            await asyncio.sleep(2)
    raise RuntimeError(f"NATS tidak dapat dihubungi: {last}")


async def publish(js, subject: str, data: dict) -> dict:
    payload = envelope(subject, data)
    await js.publish(subject, json.dumps(payload, default=str).encode())
    log.info("publish %s event_id=%s", subject, payload["event_id"])
    return payload


async def consume(js, subject: str, durable: str, handler):
    """Loop pull-consumer yang idempoten; ack setelah handler sukses."""
    sub = await js.pull_subscribe(subject, durable=durable, stream=STREAM)
    log.info("konsumen %s menunggu %s", durable, subject)
    while True:
        try:
            msgs = await sub.fetch(20, timeout=5)
        except Exception as exc:
            if isinstance(exc, asyncio.TimeoutError) or "timeout" in str(exc).lower():
                continue
            log.exception("fetch gagal: %s", exc)
            await asyncio.sleep(2)
            continue
        for msg in msgs:
            try:
                payload = json.loads(msg.data)
                await handler(payload)
                await msg.ack()
            except Exception:
                log.exception("handler gagal, pesan di-nak")
                await msg.nak()
                await asyncio.sleep(1)
