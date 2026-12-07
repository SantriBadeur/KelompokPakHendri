"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowRight, Bell, ClipboardList, UtensilsCrossed } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah, formatTanggal } from "@/lib/api";
import type { Order, Product } from "@/lib/types";

export default function StudentDashboardPage() {
  const { user, token, notifications } = useApp();
  const [orders, setOrders] = useState<Order[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadData = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      const [ordList, prodList] = await Promise.all([
        api.listOrders(token, 10),
        api.listProducts(),
      ]);
      setOrders(ordList);
      setProducts(prodList);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat dashboard.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const paidOrders = orders.filter((o) => o.status === "paid");
  const totalSpent = paidOrders.reduce((acc, o) => acc + o.amount, 0);

  return (
    <AppShell title="Dashboard Mahasiswa">
      {loading ? (
        <LoadingState text="Menyiapkan ringkasan kantin..." />
      ) : error ? (
        <ErrorState message={error} onRetry={loadData} />
      ) : (
        <div className="space-y-6">
          {/* Welcome banner */}
          <div className="rounded-3xl bg-gradient-to-r from-emerald-600 to-teal-600 p-6 text-white shadow-lg">
            <p className="text-xs font-semibold uppercase tracking-wider text-emerald-100">
              {user?.faculty} · {user?.id}
            </p>
            <h2 className="mt-1 text-2xl font-bold">Halo, {user?.name}</h2>
            <p className="mt-1 text-sm text-emerald-50">
              Pesan makanan dan minuman kantin secara cepat dengan pelacakan transaksi real-time.
            </p>
            <div className="mt-4 flex flex-wrap gap-3">
              <Link
                href="/menu"
                className="inline-flex items-center gap-2 rounded-xl bg-white px-4 py-2 text-sm font-semibold text-emerald-700 transition hover:bg-emerald-50"
              >
                <UtensilsCrossed className="h-4 w-4" />
                Jelajahi Katalog Menu
              </Link>
              <Link
                href="/pesanan"
                className="inline-flex items-center gap-2 rounded-xl border border-white/30 bg-white/10 px-4 py-2 text-sm font-semibold text-white transition hover:bg-white/20"
              >
                <ClipboardList className="h-4 w-4" />
                Lihat Riwayat Pesanan
              </Link>
            </div>
          </div>

          {/* Summary KPI */}
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs font-medium text-slate-500">Total Pesanan Anda</p>
              <p className="mt-2 text-3xl font-bold">{orders.length}</p>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs font-medium text-slate-500">Total Transaksi Berhasil</p>
              <p className="mt-2 text-3xl font-bold text-emerald-600">
                {formatRupiah(totalSpent)}
              </p>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <p className="text-xs font-medium text-slate-500">Notifikasi Masuk</p>
              <p className="mt-2 text-3xl font-bold">{notifications.length}</p>
            </div>
          </div>

          <div className="grid gap-6 lg:grid-cols-3">
            {/* Recent orders */}
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900 lg:col-span-2">
              <div className="mb-4 flex items-center justify-between">
                <h3 className="text-base font-bold">Pesanan Terakhir</h3>
                <Link
                  href="/pesanan"
                  className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-600 hover:underline"
                >
                  Semua pesanan <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              {orders.length === 0 ? (
                <p className="py-6 text-center text-sm text-slate-500">
                  Belum ada pesanan. Mulai pesan dari Katalog Menu!
                </p>
              ) : (
                <div className="space-y-3">
                  {orders.slice(0, 5).map((o) => (
                    <Link
                      key={o.id}
                      href={`/pesanan/${o.id}`}
                      className="flex items-center justify-between rounded-xl border border-slate-100 p-3 transition hover:bg-slate-50 dark:border-slate-800 dark:hover:bg-slate-800/50"
                    >
                      <div>
                        <p className="text-sm font-semibold">
                          {o.product_name} ({o.qty}x)
                        </p>
                        <p className="text-xs text-slate-500">{formatTanggal(o.created_at)}</p>
                      </div>
                      <div className="text-right">
                        <p className="text-sm font-bold">{formatRupiah(o.amount)}</p>
                        <StatusBadge status={o.status} />
                      </div>
                    </Link>
                  ))}
                </div>
              )}
            </div>

            {/* Notifications */}
            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <div className="mb-4 flex items-center gap-2">
                <Bell className="h-4 w-4 text-emerald-600" />
                <h3 className="text-base font-bold">Notifikasi Terbaru</h3>
              </div>
              {notifications.length === 0 ? (
                <p className="py-6 text-center text-sm text-slate-500">
                  Belum ada notifikasi pembayaran.
                </p>
              ) : (
                <div className="space-y-3">
                  {notifications.slice(0, 4).map((n) => (
                    <div
                      key={n.id}
                      className="rounded-xl bg-slate-50 p-3 text-xs dark:bg-slate-800/70"
                    >
                      <div className="flex items-center justify-between font-semibold">
                        <span>{n.title}</span>
                        <StatusBadge status={n.status} />
                      </div>
                      <p className="mt-1 text-slate-600 dark:text-slate-300">{n.message}</p>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* Menu highlight */}
          <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-base font-bold">Menu Populer Hari Ini</h3>
              <Link
                href="/menu"
                className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-600 hover:underline"
              >
                Lihat seluruh menu ({products.length}) <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </div>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {products.slice(0, 3).map((p) => (
                <Link
                  key={p.id}
                  href={`/menu/${p.id}`}
                  className="rounded-2xl border border-slate-200 p-4 transition hover:border-emerald-500 dark:border-slate-800"
                >
                  <div className="flex items-center justify-between">
                    <span className="rounded-lg bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold uppercase text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                      {p.category}
                    </span>
                    <span className="text-xs text-slate-500">Stok: {p.stock}</span>
                  </div>
                  <p className="mt-2 font-bold">{p.name}</p>
                  <p className="mt-1 text-sm font-semibold text-emerald-600">
                    {formatRupiah(p.price)}
                  </p>
                </Link>
              ))}
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
