"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { ArrowLeft, ExternalLink, RefreshCw } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah, formatTanggal, JAEGER_URL } from "@/lib/api";
import type { Order, Payment } from "@/lib/types";

export default function OrderDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { token } = useApp();
  const [order, setOrder] = useState<Order | null>(null);
  const [payment, setPayment] = useState<Payment | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!token) return;
    setError("");
    try {
      const o = await api.getOrder(token, id);
      setOrder(o);
      try {
        const p = await api.getPaymentByOrder(token, id);
        setPayment(p);
      } catch {
        setPayment(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat detail transaksi.");
    } finally {
      setLoading(false);
    }
  }, [token, id]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    if (!order || order.status !== "pending") return;
    const t = setInterval(load, 2500);
    return () => clearInterval(t);
  }, [order, load]);

  return (
    <AppShell title="Detail Transaksi">
      <div className="mb-4 flex items-center justify-between">
        <Link
          href="/pesanan"
          className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-500 hover:text-slate-900 dark:hover:text-white"
        >
          <ArrowLeft className="h-4 w-4" /> Kembali ke Riwayat
        </Link>
        <button
          onClick={load}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold dark:border-slate-800 dark:bg-slate-900"
        >
          <RefreshCw className="h-3.5 w-3.5" /> Perbarui
        </button>
      </div>

      {loading ? (
        <LoadingState />
      ) : error || !order ? (
        <ErrorState message={error || "Transaksi tidak ditemukan."} onRetry={load} />
      ) : (
        <div className="grid gap-6 lg:grid-cols-2">
          <div className="rounded-2xl border border-slate-200 bg-white p-6 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-bold">Informasi Pesanan</h2>
              <StatusBadge status={order.status} />
            </div>
            <dl className="mt-4 space-y-3 text-sm">
              <div className="flex justify-between">
                <dt className="text-slate-500">Order ID</dt>
                <dd className="font-mono text-xs">{order.id}</dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-slate-500">Mahasiswa</dt>
                <dd>{order.student_name} ({order.student_id})</dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-slate-500">Produk</dt>
                <dd className="font-semibold">{order.product_name} × {order.qty}</dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-slate-500">Total Pembayaran</dt>
                <dd className="font-bold text-emerald-600">{formatRupiah(order.amount)}</dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-slate-500">Waktu Dibuat</dt>
                <dd>{formatTanggal(order.created_at)}</dd>
              </div>
            </dl>
          </div>

          <div className="space-y-6">
            <div className="rounded-2xl border border-slate-200 bg-white p-6 dark:border-slate-800 dark:bg-slate-900">
              <div className="flex items-center justify-between">
                <h2 className="text-lg font-bold">Status Pembayaran</h2>
                <StatusBadge status={payment ? payment.status : order.payment_status} />
              </div>
              {payment ? (
                <dl className="mt-4 space-y-2.5 text-sm">
                  <div className="flex justify-between">
                    <dt className="text-slate-500">Payment ID</dt>
                    <dd className="font-mono text-xs">{payment.id}</dd>
                  </div>
                  <div className="flex justify-between">
                    <dt className="text-slate-500">Metode</dt>
                    <dd className="uppercase font-semibold">{payment.method}</dd>
                  </div>
                  {payment.failure_reason && (
                    <div className="rounded-xl bg-rose-50 p-3 text-xs text-rose-700 dark:bg-rose-950/40 dark:text-rose-300">
                      Alasan gagal: {payment.failure_reason}
                    </div>
                  )}
                </dl>
              ) : (
                <p className="mt-4 text-sm text-slate-500">
                  {order.status === "pending"
                    ? "Sedang menunggu Payment Service memproses event..."
                    : "Data pembayaran belum tersedia atau Payment Service sedang tidak terjangkau."}
                </p>
              )}
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-6 dark:border-slate-800 dark:bg-slate-900">
              <h2 className="text-base font-bold">Distributed Tracing (OpenTelemetry)</h2>
              <p className="mt-2 font-mono text-xs text-slate-600 dark:text-slate-300">
                Trace ID: {order.trace_id || "-"}
              </p>
              <p className="mt-1 font-mono text-xs text-slate-600 dark:text-slate-300">
                Request ID: {order.request_id || "-"}
              </p>
              {order.trace_id && (
                <a
                  href={`${JAEGER_URL}/trace/${order.trace_id}`}
                  target="_blank"
                  rel="noreferrer"
                  className="mt-3 inline-flex items-center gap-1.5 text-xs font-semibold text-emerald-600 hover:underline"
                >
                  Inspeksi Span Lintas Service di Jaeger <ExternalLink className="h-3.5 w-3.5" />
                </a>
              )}
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
