"""Abstraksi object storage: MinIO/S3 untuk produksi, folder lokal untuk dev."""
import io
import os
from pathlib import Path

from .config import settings


class Lake:
    def __init__(self, mode: str, local_dir: str, bucket: str,
                 endpoint: str, access_key: str, secret_key: str, region: str):
        self.mode = mode
        self.bucket = bucket
        self._client = None
        if mode == "local":
            self.root = Path(local_dir).resolve()
            self.root.mkdir(parents=True, exist_ok=True)
        else:
            import boto3
            from botocore.client import Config

            self._client = boto3.client(
                "s3", endpoint_url=endpoint,
                aws_access_key_id=access_key, aws_secret_access_key=secret_key,
                region_name=region,
                config=Config(signature_version="s3v4", s3={"addressing_style": "path"}),
            )
            try:
                self._client.head_bucket(Bucket=bucket)
            except Exception:
                self._client.create_bucket(Bucket=bucket)

    @classmethod
    def from_env(cls) -> "Lake":
        s = settings()
        return cls(s.lake_mode, s.lake_dir, s.s3_bucket, s.s3_endpoint,
                   s.s3_access_key, s.s3_secret_key, s.aws_region)

    def _local_path(self, key: str) -> Path:
        return self.root / key.replace("/", os.sep)

    def list_keys(self, prefix: str) -> list[str]:
        if self.mode == "local":
            base = self._local_path(prefix)
            if prefix.endswith("/"):
                base = base
            if not base.exists():
                return []
            if base.is_file():
                return [prefix]
            return sorted(
                p.relative_to(self.root).as_posix()
                for p in base.rglob("*") if p.is_file()
            )
        keys = []
        token = None
        while True:
            kw = {"Bucket": self.bucket, "Prefix": prefix}
            if token:
                kw["ContinuationToken"] = token
            resp = self._client.list_objects_v2(**kw)
            keys.extend(o["Key"] for o in resp.get("Contents", []))
            if not resp.get("IsTruncated"):
                break
            token = resp.get("NextContinuationToken")
        return sorted(keys)

    def read_bytes(self, key: str) -> bytes:
        if self.mode == "local":
            return self._local_path(key).read_bytes()
        obj = self._client.get_object(Bucket=self.bucket, Key=key)
        return obj["Body"].read()

    def write_bytes(self, key: str, data: bytes, content_type: str = "application/octet-stream"):
        if self.mode == "local":
            path = self._local_path(key)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
            return
        self._client.put_object(
            Bucket=self.bucket, Key=key, Body=data, ContentType=content_type
        )

    def exists(self, key: str) -> bool:
        if self.mode == "local":
            return self._local_path(key).exists()
        try:
            self._client.head_object(Bucket=self.bucket, Key=key)
            return True
        except Exception:
            return False

    def delete_key(self, key: str):
        if self.mode == "local":
            path = self._local_path(key)
            if path.exists():
                path.unlink()
            return
        self._client.delete_object(Bucket=self.bucket, Key=key)
