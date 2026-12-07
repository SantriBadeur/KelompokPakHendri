"use client";

import React, { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, ApiError, formatTanggal } from "@/lib/api";
import type { InventoryMovement, StockItem } from "@/lib/types";

export default function AdminStockPage() {
  const { user, token, pushToast } = useApp();
  const [items, setItems] = useState<StockItem[]>([]);
  const [movements, setMovements] = useState<InventoryMovement[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selectedId, setSelectedId] = useState("");
  const [delta, setDelta] = useState("20");
  const [reason, setReason] = useState("restock");

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      const res = await api.getInventory(token);
      setItems(res.items);
      setMovements(res.movements);
      if (!selectedId && res.items.length > 0) {
        setSelectedId(res.items[0].product_id);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Inventory Service tidak tersedia.");
    } finally {
      setLoading(false);
    }
  }, [token, selectedId]);

  useEffect(() => {
    load();
  }, [load]);

  async function handleAdjust(e: React.FormEvent) {
    e.preventDefault();
    if (!token || !selectedId) return;
    const numDelta = parseInt(delta, 10);
    if (!numDelta || Number.isNaN(numDelta)) {
      pushToast("error", "Perubahan stok tidak boleh 0.");
      return;
    }
    try {
      await api.adjustStock(token, selectedId, numDelta, reason);
      pushToast("success", `Stok ${selectedId} berhasil disesuaikan.`);
      await load();
    } catch (err) {
      pushToast("error", err instanceof ApiError ? err.message : "Gagal menyesuaikan stok.");
    }
  }

  if (user && user.role !== "admin") {
    return (
      <AppShell title="Manajemen Stok">
        <ErrorState message="Halaman ini khusus Administrator." />
      </AppShell>
    );
  }

  return (
    <AppShell title="Manajemen Stok">
      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : (
        <div className="space-y-6">
          <div className="grid gap-6 lg:grid-cols-3">
            <form
              onSubmit={handleAdjust}
              className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
            >
              <h2 className="text-base font-bold">Penyesuaian Stok</h2>
              <div>
                <label className="mb-1 block text-xs font-medium">Produk</label>
                <select
                  value={selectedId}
                  onChange={(e) => setSelectedId(e.target.value)}
                  className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                >
                  {items.map((it) => (
                    <option key={it.product_id} value={it.product_id}>
                      {it.product_id} — {it.product_name} (Stok: {it.stock})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium">Delta (+ tambah / - kurangi)</label>
                <input
                  type="number"
                  value={delta}
                  onChange={(e) => setDelta(e.target.value)}
                  className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium">Alasan</label>
                <input
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </div>
              <button
                type="submit"
                className="w-full rounded-xl bg-emerald-600 py-2.5 text-sm font-semibold text-white hover:bg-emerald-700"
              >
                Perbarui Stok
              </button>
            </form>

            <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900 lg:col-span-2">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500 dark:border-slate-800 dark:bg-slate-800/60">
                  <tr>
                    <th className="px-4 py-3">Kode</th>
                    <th className="px-4 py-3">Produk</th>
                    <th className="px-4 py-3">Kategori</th>
                    <th className="px-4 py-3">Stok Saat Ini</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {items.map((it) => (
                    <tr key={it.product_id}>
                      <td className="px-4 py-3 font-mono text-xs">{it.product_id}</td>
                      <td className="px-4 py-3 font-semibold">{it.product_name}</td>
                      <td className="px-4 py-3 capitalize">{it.category}</td>
                      <td className="px-4 py-3 font-bold text-emerald-600">{it.stock}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <h2 className="mb-3 text-base font-bold">Riwayat Pergerakan Stok</h2>
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-200 text-xs uppercase text-slate-500 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2">Waktu</th>
                  <th className="px-3 py-2">Produk</th>
                  <th className="px-3 py-2">Delta</th>
                  <th className="px-3 py-2">Stok Akhir</th>
                  <th className="px-3 py-2">Alasan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                {movements.map((m) => (
                  <tr key={m.id}>
                    <td className="px-3 py-2 text-xs text-slate-500">{formatTanggal(m.created_at)}</td>
                    <td className="px-3 py-2">{m.product_name || m.product_id}</td>
                    <td className={`px-3 py-2 font-bold ${m.delta < 0 ? "text-rose-600" : "text-emerald-600"}`}>
                      {m.delta > 0 ? `+${m.delta}` : m.delta}
                    </td>
                    <td className="px-3 py-2">{m.stock_after}</td>
                    <td className="px-3 py-2 text-xs uppercase">{m.reason}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </AppShell>
  );
}
