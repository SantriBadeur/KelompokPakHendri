"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, ApiError, formatRupiah } from "@/lib/api";
import type { Product } from "@/lib/types";

export default function AdminProductsPage() {
  const { user, token, pushToast } = useApp();
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [name, setName] = useState("");
  const [category, setCategory] = useState("makanan");
  const [price, setPrice] = useState("15000");
  const [stock, setStock] = useState("50");
  const [description, setDescription] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setProducts(await api.listProducts());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat produk.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    const numPrice = Number(price);
    const numStock = Number(stock);
    if (!name.trim() || numPrice <= 0 || numStock < 0) {
      pushToast("error", "Nama, harga > 0, dan stok >= 0 wajib valid.");
      return;
    }
    setSaving(true);
    try {
      await api.createProduct(token, {
        name: name.trim(),
        category,
        price: numPrice,
        stock: numStock,
        description: description.trim(),
      });
      pushToast("success", "Produk baru ditambahkan dan tercatat di Audit Service.");
      setName("");
      setDescription("");
      await load();
    } catch (err) {
      pushToast("error", err instanceof ApiError ? err.message : "Gagal menambah produk.");
    } finally {
      setSaving(false);
    }
  }

  async function handleQuickPriceBump(p: Product) {
    if (!token) return;
    try {
      await api.updateProduct(token, p.id, { price: p.price + 1000 });
      pushToast("success", `Harga ${p.name} diperbarui (+Rp 1.000).`);
      await load();
    } catch (err) {
      pushToast("error", err instanceof ApiError ? err.message : "Gagal mengubah harga.");
    }
  }

  if (user && user.role !== "admin") {
    return (
      <AppShell title="Manajemen Produk">
        <ErrorState message="Halaman ini khusus Administrator." />
      </AppShell>
    );
  }

  return (
    <AppShell title="Manajemen Produk">
      <div className="grid gap-6 lg:grid-cols-3">
        <form
          onSubmit={handleCreate}
          className="h-fit space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
        >
          <h2 className="flex items-center gap-2 text-base font-bold">
            <Plus className="h-4 w-4 text-emerald-600" /> Tambah Menu Baru
          </h2>
          <div>
            <label className="mb-1 block text-xs font-medium">Nama Produk</label>
            <input
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Contoh: Soto Ayam Lamongan"
              className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-xs font-medium">Kategori</label>
              <select
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="makanan">Makanan</option>
                <option value="minuman">Minuman</option>
                <option value="snack">Snack</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium">Stok Awal</label>
              <input
                type="number"
                min={0}
                value={stock}
                onChange={(e) => setStock(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium">Harga (Rp)</label>
            <input
              type="number"
              min={500}
              value={price}
              onChange={(e) => setPrice(e.target.value)}
              className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium">Deskripsi</label>
            <textarea
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </div>
          <button
            type="submit"
            disabled={saving}
            className="w-full rounded-xl bg-emerald-600 py-2.5 text-sm font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
          >
            {saving ? "Menyimpan..." : "Simpan Produk"}
          </button>
        </form>

        <div className="lg:col-span-2">
          {loading ? (
            <LoadingState />
          ) : error ? (
            <ErrorState message={error} onRetry={load} />
          ) : (
            <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500 dark:border-slate-800 dark:bg-slate-800/60">
                  <tr>
                    <th className="px-4 py-3">ID</th>
                    <th className="px-4 py-3">Nama</th>
                    <th className="px-4 py-3">Kategori</th>
                    <th className="px-4 py-3">Harga</th>
                    <th className="px-4 py-3">Stok</th>
                    <th className="px-4 py-3">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {products.map((p) => (
                    <tr key={p.id}>
                      <td className="px-4 py-3 font-mono text-xs">{p.id}</td>
                      <td className="px-4 py-3 font-semibold">{p.name}</td>
                      <td className="px-4 py-3 capitalize">{p.category}</td>
                      <td className="px-4 py-3">{formatRupiah(p.price)}</td>
                      <td className="px-4 py-3">{p.stock}</td>
                      <td className="px-4 py-3">
                        <button
                          onClick={() => handleQuickPriceBump(p)}
                          className="rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold hover:bg-slate-50 dark:border-slate-700"
                        >
                          +Rp 1.000
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </AppShell>
  );
}
