"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Activity, Boxes, Package, RefreshCw, ShieldCheck } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah } from "@/lib/api";
import type { GatewayHealth, Order } from "@/lib/types";

export default function AdminDashboardPage() {
  const { user, token } = useApp();
  const [health, setHealth] = useState<GatewayHealth | null>(null);
  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      const [h, o] = await Promise.all([
        api.health(),
        api.listOrders(token, 100),
      ]);
      setHealth(h);
      setOrders(o);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat dashboard admin.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    load();
  }, [load]);

  if (user && user.role !== "admin") {
    return (
      <AppShell title="Dashboard Admin">
        <ErrorState message="Halaman ini hanya dapat diakses oleh Administrator Kantin." />
      </AppShell>
    );
  }

  const paid = orders.filter((o) => o.status === "paid");
  const failed = orders.filter((o) => o.status === "failed");
  const revenue = paid.reduce((acc, o) => acc + o.amount, 0);

  return (
    <AppShell title="Dashboard Admin">
      <div className="mb-4 flex justify-end">
        <button
          onClick={load}
          className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold dark:border-slate-800 dark:bg-slate-900"
        >
          <RefreshCw className="h-3.5 w-3.5" /> Periksa Kesehatan Layanan
        </button>
      </div>

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : (
        <div className="space-y-6">
          <div className="grid gap-4 sm:grid-cols-4">
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs text-slate-500">Total Pesanan</p>
              <p className="mt-2 text-3xl font-bold">{orders.length}</p>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs text-slate-500">Pendapatan Lunas</p>
              <p className="mt-2 text-2xl font-bold text-emerald-600">
                {formatRupiah(revenue)}
              </p>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs text-slate-500">Pembayaran Gagal</p>
              <p className="mt-2 text-3xl font-bold text-rose-600">{failed.length}</p>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs text-slate-500">Status Gateway</p>
              <div className="mt-3">
                <StatusBadge status={health?.status || "unknown"} />
              </div>
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-6 dark:border-slate-800 dark:bg-slate-900">
            <h2 className="mb-4 flex items-center gap-2 text-base font-bold">
              <Activity className="h-4 w-4 text-emerald-600" />
              Kesehatan Microservices (/healthz)
            </h2>
            <div className="grid gap-3 sm:grid-cols-5">
              {Object.entries(health?.services || {}).map(([svc, st]) => (
                <div
                  key={svc}
                  className="flex items-center justify-between rounded-xl border border-slate-100 p-3 dark:border-slate-800"
                >
                  <span className="text-sm font-semibold capitalize">{svc}</span>
                  <StatusBadge status={st} />
                </div>
              ))}
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-3">
            <Link
              href="/admin/produk"
              className="rounded-2xl border border-slate-200 bg-white p-5 transition hover:border-emerald-500 dark:border-slate-800 dark:bg-slate-900"
            >
              <Package className="h-6 w-6 text-emerald-600" />
              <h3 className="mt-3 font-bold">Manajemen Produk</h3>
              <p className="mt-1 text-xs text-slate-500">
                Tambah atau ubah harga dan status menu kantin.
              </p>
            </Link>
            <Link
              href="/admin/stok"
              className="rounded-2xl border border-slate-200 bg-white p-5 transition hover:border-emerald-500 dark:border-slate-800 dark:bg-slate-900"
            >
              <Boxes className="h-6 w-6 text-emerald-600" />
              <h3 className="mt-3 font-bold">Manajemen Stok</h3>
              <p className="mt-1 text-xs text-slate-500">
                Pantau stok dan lakukan restock di Inventory Service.
              </p>
            </Link>
            <Link
              href="/admin/audit"
              className="rounded-2xl border border-slate-200 bg-white p-5 transition hover:border-emerald-500 dark:border-slate-800 dark:bg-slate-900"
            >
              <ShieldCheck className="h-6 w-6 text-emerald-600" />
              <h3 className="mt-3 font-bold">Riwayat Audit</h3>
              <p className="mt-1 text-xs text-slate-500">
                Audit trail append-only lintas transaksi dan admin.
              </p>
            </Link>
          </div>
        </div>
      )}
    </AppShell>
  );
}
