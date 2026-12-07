"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { RefreshCw } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState, ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah, formatTanggal } from "@/lib/api";
import type { Payment } from "@/lib/types";

export default function PaymentStatusPage() {
  const { token } = useApp();
  const [payments, setPayments] = useState<Payment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      setPayments(await api.listPayments(token, 50));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Payment Service tidak merespons.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <AppShell title="Status Pembayaran">
      <div className="mb-4 flex justify-end">
        <button
          onClick={load}
          className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold dark:border-slate-800 dark:bg-slate-900"
        >
          <RefreshCw className="h-3.5 w-3.5" /> Segarkan
        </button>
      </div>

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : payments.length === 0 ? (
        <EmptyState
          title="Belum ada transaksi pembayaran"
          description="Riwayat pembayaran QRIS, e-wallet, dan kartu akan tampil di sini."
        />
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500 dark:border-slate-800 dark:bg-slate-800/60">
              <tr>
                <th className="px-4 py-3">Waktu</th>
                <th className="px-4 py-3">Order ID</th>
                <th className="px-4 py-3">Menu</th>
                <th className="px-4 py-3">Nominal</th>
                <th className="px-4 py-3">Metode</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">Keterangan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
              {payments.map((p) => (
                <tr key={p.id}>
                  <td className="whitespace-nowrap px-4 py-3 text-xs text-slate-500">
                    {formatTanggal(p.created_at)}
                  </td>
                  <td className="px-4 py-3 font-mono text-xs">
                    <Link href={`/pesanan/${p.order_id}`} className="text-emerald-600 hover:underline">
                      {p.order_id.slice(0, 8)}...
                    </Link>
                  </td>
                  <td className="px-4 py-3">{p.product_name} ({p.qty}x)</td>
                  <td className="px-4 py-3 font-semibold">{formatRupiah(p.amount)}</td>
                  <td className="px-4 py-3 uppercase text-xs">{p.method}</td>
                  <td className="px-4 py-3">
                    <StatusBadge status={p.status} />
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-500">
                    {p.failure_reason || "Lunas"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </AppShell>
  );
}
