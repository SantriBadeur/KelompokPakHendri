"""Skrip verifikasi end-to-end saat seluruh stack (3 node atau lokal) sedang berjalan.

Penggunaan:
  GATEWAY_URL=http://<NODE1_IP>:8080 JAEGER_URL=http://<NODE3_IP>:16686 python scripts/verify_stack.py
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request
import uuid

GATEWAY = os.getenv("GATEWAY_URL", "http://localhost:8080").rstrip("/")
JAEGER = os.getenv("JAEGER_URL", "http://localhost:16686").rstrip("/")


def req(method: str, url: str, body=None, headers=None):
    hdrs = {"Content-Type": "application/json", **(headers or {})}
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(url, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(r, timeout=8) as resp:
            return resp.status, json.loads(resp.read().decode() or "{}"), dict(resp.headers)
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read().decode() or "{}"), dict(e.headers)


def main():
    print("1. Cek /healthz Gateway...")
    code, health, _ = req("GET", f"{GATEWAY}/healthz")
    assert code == 200, f"Healthz gagal: {code} {health}"
    print("   Health:", json.dumps(health))

    print("2. Login Mahasiswa (STU001)...")
    code, login_res, _ = req("POST", f"{GATEWAY}/api/v1/auth/login", {
        "identifier": "shanaya@student.ac.id",
        "password": "mahasiswa123",
    })
    assert code == 200, f"Login gagal: {code} {login_res}"
    stu_token = login_res["token"]

    print("3. Buat pesanan + uji idempotency key...")
    idem_key = f"verify-{uuid.uuid4()}"
    trace_id = uuid.uuid4().hex
    traceparent = f"00-{trace_id}-{uuid.uuid4().hex[:16]}-01"
    headers = {
        "Authorization": f"Bearer {stu_token}",
        "Idempotency-Key": idem_key,
        "traceparent": traceparent,
        "X-Request-ID": str(uuid.uuid4()),
    }
    code1, ord1, _ = req("POST", f"{GATEWAY}/api/v1/orders", {
        "student_id": "STU001",
        "product_id": "PRD-001",
        "qty": 2,
        "payment_method": "qris",
    }, headers=headers)
    assert code1 in (200, 201), f"Create order gagal: {code1} {ord1}"
    code2, ord2, _ = req("POST", f"{GATEWAY}/api/v1/orders", {
        "student_id": "STU001",
        "product_id": "PRD-001",
        "qty": 2,
        "payment_method": "qris",
    }, headers=headers)
    assert ord1["id"] == ord2["id"], "Idempotency key gagal: terbuat 2 order!"
    print(f"   Order ID={ord1['id']} TraceID={trace_id}")

    print("4. Menunggu alur event async (Payment -> Inventory -> Notification)...")
    time.sleep(3)
    _, detail, _ = req("GET", f"{GATEWAY}/api/v1/orders/{ord1['id']}", headers={"Authorization": f"Bearer {stu_token}"})
    print("   Order status:", detail.get("status"), "Payment status:", detail.get("payment_status"))

    print("5. Login Admin & cek audit trail append-only...")
    code, adm_res, _ = req("POST", f"{GATEWAY}/api/v1/auth/login", {
        "identifier": "admin@kantin.ac.id",
        "password": "admin123",
    })
    assert code == 200, f"Admin login gagal: {code}"
    adm_token = adm_res["token"]

    code, audit_list, _ = req("GET", f"{GATEWAY}/api/v1/audit?trace_id={trace_id}", headers={"Authorization": f"Bearer {adm_token}"})
    assert code == 200 and audit_list.get("count", 0) >= 1, f"Audit tidak tercatat: {audit_list}"
    print(f"   Audit tercatat: {audit_list['count']} record untuk trace_id={trace_id}")

    code, _, _ = req("DELETE", f"{GATEWAY}/api/v1/audit/{audit_list['items'][0]['audit_id']}", headers={"Authorization": f"Bearer {adm_token}"})
    assert code == 405, f"Audit DELETE seharusnya ditolak 405, dapat {code}"
    print("   Audit DELETE ditolak (HTTP 405 Method Not Allowed).")

    print("6. Cek trace di Jaeger API...")
    try:
        j_code, j_data, _ = req("GET", f"{JAEGER}/api/traces/{trace_id}")
        print(f"   Jaeger HTTP {j_code}, traces={len(j_data.get('data', []))}")
    except Exception as exc:
        print(f"   Peringatan: Jaeger belum bisa diakses ({exc})")

    print("SELESAI: Semua pemeriksaan API SISTER lolos!")


if __name__ == "__main__":
    main()
