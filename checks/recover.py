"""Menghapus event yatim yang disuntikkan checks/sabotage.py dari bronze."""
import gzip
import json

from transform.lake import Lake

ORPHAN = "00000000-0000-0000-0000-000000000000"


def main():
    lake = Lake.from_env()
    changed = 0
    for key in lake.list_keys("bronze/events/"):
        if not key.endswith(".jsonl.gz"):
            continue
        lines = gzip.decompress(lake.read_bytes(key)).decode().splitlines()
        kept = [ln for ln in lines if ln.strip() and ORPHAN not in ln]
        if len(kept) == len(lines):
            continue
        changed += 1
        if kept:
            body = gzip.compress(("\n".join(kept) + "\n").encode(), mtime=0)
            lake.write_bytes(key, body, "application/gzip")
        else:
            lake.delete_key(key)
    print(f"recover: {changed} objek bronze dibersihkan. Jalankan ulang DAG.")


if __name__ == "__main__":
    main()
