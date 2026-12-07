"""Ingestor: NATS JetStream -> object storage bronze (JSONL gzip).

Setiap batch mendapat _ingested_at, _source (subject), dan _batch_id.
Ack dilakukan SETELAH objek tersimpan, sehingga pesan tidak hilang bila proses mati.
"""
import asyncio
import gzip
import io
import json
import logging
import os
import socket
import time
import uuid
from datetime import datetime, timezone

import boto3
import nats
from botocore.client import Config

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
log = logging.getLogger("ingestor")

NATS_URL = os.getenv("NATS_URL", "nats://nats:4222")
STREAM = "KANTIN"
S3_ENDPOINT = os.getenv("S3_ENDPOINT", "http://minio:9000")
S3_ACCESS_KEY = os.getenv("S3_ACCESS_KEY", "minioadmin")
S3_SECRET_KEY = os.getenv("S3_SECRET_KEY", "minioadmin")
BUCKET = os.getenv("S3_BUCKET", "lake")
BATCH_SIZE = int(os.getenv("INGEST_BATCH_SIZE", "200"))
BATCH_SECONDS = float(os.getenv("INGEST_BATCH_SECONDS", "5"))

s3 = boto3.client(
    "s3",
    endpoint_url=S3_ENDPOINT,
    aws_access_key_id=S3_ACCESS_KEY,
    aws_secret_access_key=S3_SECRET_KEY,
    region_name=os.getenv("AWS_REGION", "us-east-1"),
    config=Config(signature_version="s3v4", s3={"addressing_style": "path"}),
)


def ensure_bucket():
    try:
        s3.head_bucket(Bucket=BUCKET)
    except Exception:
        s3.create_bucket(Bucket=BUCKET)
        log.info("bucket %s dibuat", BUCKET)


async def collect(sub, want: int) -> list:
    msgs = []
    deadline = time.monotonic() + BATCH_SECONDS
    while len(msgs) < want and time.monotonic() < deadline:
        try:
            got = await sub.fetch(want - len(msgs), timeout=1)
            msgs.extend(got)
        except Exception as exc:
            if isinstance(exc, asyncio.TimeoutError) or "timeout" in str(exc).lower():
                continue
            raise
    return msgs


def write_batch(msgs: list) -> str:
    batch_id = str(uuid.uuid4())
    now = datetime.now(timezone.utc)
    records = []
    subjects = {}
    for msg in msgs:
        raw = json.loads(msg.data)
        subject = msg.subject
        subjects[subject] = subjects.get(subject, 0) + 1
        records.append(
            {
                "_ingested_at": now.isoformat(),
                "_source": subject,
                "_batch_id": batch_id,
                "_ingestor": socket.gethostname(),
                **raw,
            }
        )

    body = io.BytesIO()
    with gzip.GzipFile(fileobj=body, mode="wb", mtime=0) as gz:
        for rec in records:
            gz.write((json.dumps(rec, default=str) + "\n").encode())
    data = body.getvalue()

    key = f"bronze/events/dt={now:%Y-%m-%d}/hour={now:%H}/{batch_id}.jsonl.gz"
    s3.put_object(
        Bucket=BUCKET, Key=key, Body=data, ContentType="application/gzip",
        Metadata={"records": str(len(records)), "batch_id": batch_id},
    )

    manifest = {
        "batch_id": batch_id,
        "object": key,
        "records": len(records),
        "subjects": subjects,
        "ingested_at": now.isoformat(),
        "bytes_gzip": len(data),
    }
    s3.put_object(
        Bucket=BUCKET,
        Key=f"bronze/_manifests/{batch_id}.json",
        Body=json.dumps(manifest, indent=2).encode(),
        ContentType="application/json",
    )
    log.info("bronze %s records=%d bytes=%d", key, len(records), len(data))
    return key


async def main():
    ensure_bucket()
    nc = await nats.connect(NATS_URL, max_reconnect_attempts=-1)
    js = nc.jetstream()
    try:
        await js.stream_info(STREAM)
    except Exception:
        await js.add_stream(
            name=STREAM, subjects=["kantin.>"], storage="file", max_msgs=2_000_000
        )
    sub = await js.pull_subscribe("kantin.>", durable="ingestor", stream=STREAM)
    log.info("ingestor siap: NATS=%s bucket=%s", NATS_URL, BUCKET)

    while True:
        try:
            msgs = await collect(sub, BATCH_SIZE)
            if not msgs:
                continue
            try:
                write_batch(msgs)
            except Exception:
                log.exception("gagal menulis batch, pesan di-nak")
                for msg in msgs:
                    await msg.nak()
                await asyncio.sleep(2)
                continue
            for msg in msgs:
                await msg.ack()
        except Exception:
            log.exception("loop ingestor error")
            await asyncio.sleep(2)


if __name__ == "__main__":
    asyncio.run(main())
