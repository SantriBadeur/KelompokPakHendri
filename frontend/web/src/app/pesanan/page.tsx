"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { RefreshCw } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState, ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah, formatTanggal } from "@/lib/api";
import type { Order } from "@/lib/types";

export default function OrdersHistoryPage() {
  const { token } = useApp();
  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      setOrders(await api.listOrders(token, 50));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat riwayat pesanan.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <AppShell title="Riwayat Pesanan">
      <div className="mb-4 flex justify-end">
        <button
          onClick={load}
          className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold hover:bg-slate-50 dark:border-slate-800 dark:bg-slate-900"
        >
          <RefreshCw className="h-3.5 w-3.5" /> Muat Ulang
        </button>
      </div>

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : orders.length === 0 ? (
        <EmptyState
          title="Belum ada riwayat pesanan"
          description="Pesanan yang Anda buat akan tampil di halaman ini."
          action={
            <Link
              href="/menu"
              className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white"
            >
              Pesan Sekarang
            </Link>
          }
        />
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500 dark:border-slate-800 dark:bg-slate-800/60">
              <tr>
                <th className="px-4 py-3">Waktu</th>
                <th className="px-4 py-3">ID Order</th>
                <th className="px-4 py-3">Menu</th>
                <th className="px-4 py-3">Qty</th>
                <th className="px-4 py-3">Total</th>
                <th className="px-4 py-3">Metode</th>
                <th className="px-4 py-3">Status Order</th>
                <th className="px-4 py-3">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
              {orders.map((o) => (
                <tr key={o.id} className="hover:bg-slate-50/70 dark:hover:bg-slate-800/40">
                  <td className="whitespace-nowrap px-4 py-3 text-xs text-slate-500">
                    {formatTanggal(o.created_at)}
                  </td>
                  <td className="px-4 py-3 font-mono text-xs">{o.id.slice(0, 8)}...</td>
                  <td className="px-4 py-3 font-medium">{o.product_name}</td>
                  <td className="px-4 py-3">{o.qty}</td>
                  <td className="px-4 py-3 font-semibold">{formatRupiah(o.amount)}</td>
                  <td className="px-4 py-3 uppercase text-xs">{o.payment_method}</td>
                  <td className="px-4 py-3">
                    <StatusBadge status={o.status} />
                  </td>
                  <td className="px-4 py-3">
                    <Link
                      href={`/pesanan/${o.id}`}
                      className="text-xs font-semibold text-emerald-600 hover:underline"
                    >
                      Detail →
                    </Link>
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
