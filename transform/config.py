"""Konfigurasi pipeline (dibaca saat fungsi dipanggil agar mudah diuji)."""
import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    lake_mode: str
    lake_dir: str
    s3_endpoint: str
    s3_access_key: str
    s3_secret_key: str
    s3_bucket: str
    aws_region: str
    warehouse_dsn: str
    pii_salt: str
    dq_max_age_minutes: int


def settings() -> Settings:
    return Settings(
        lake_mode=os.getenv("LAKE_MODE", "s3").lower(),
        lake_dir=os.getenv("LAKE_DIR", "./.lake"),
        s3_endpoint=os.getenv("S3_ENDPOINT", "http://localhost:9000"),
        s3_access_key=os.getenv("S3_ACCESS_KEY", "minioadmin"),
        s3_secret_key=os.getenv("S3_SECRET_KEY", "minioadmin"),
        s3_bucket=os.getenv("S3_BUCKET", "lake"),
        aws_region=os.getenv("AWS_REGION", "us-east-1"),
        warehouse_dsn=os.getenv("WAREHOUSE_DSN", "").strip(),
        pii_salt=os.getenv("PII_SALT", "dev-salt"),
        dq_max_age_minutes=int(os.getenv("DQ_MAX_AGE_MINUTES", "60")),
    )
