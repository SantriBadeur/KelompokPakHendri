"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Search, ShoppingCart } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState, ErrorState, LoadingState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah } from "@/lib/api";
import type { Product } from "@/lib/types";

export default function MenuCatalogPage() {
  const { addToCart } = useApp();
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState<string>("semua");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const items = await api.listProducts();
      setProducts(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat katalog menu.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const filtered = products.filter((p) => {
    const matchCat = category === "semua" || p.category === category;
    const matchQ =
      p.name.toLowerCase().includes(search.toLowerCase()) ||
      p.description.toLowerCase().includes(search.toLowerCase());
    return matchCat && matchQ;
  });

  return (
    <AppShell title="Katalog Menu">
      <div className="mb-6 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="relative flex-1 sm:max-w-sm">
          <Search className="pointer-events-none absolute left-3.5 top-3 h-4 w-4 text-slate-400" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Cari nasi ayam, es teh..."
            className="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-3 text-sm outline-none focus:border-emerald-600 dark:border-slate-800 dark:bg-slate-900"
          />
        </div>
        <div className="flex flex-wrap gap-2">
          {["semua", "makanan", "minuman", "snack"].map((cat) => (
            <button
              key={cat}
              onClick={() => setCategory(cat)}
              className={`rounded-xl px-3.5 py-2 text-xs font-semibold capitalize transition ${
                category === cat
                  ? "bg-emerald-600 text-white"
                  : "border border-slate-200 bg-white text-slate-600 hover:bg-slate-100 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300"
              }`}
            >
              {cat}
            </button>
          ))}
        </div>
      </div>

      {loading ? (
        <LoadingState text="Memuat katalog makanan dan minuman..." />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : filtered.length === 0 ? (
        <EmptyState
          title="Menu tidak ditemukan"
          description="Coba ubah kata kunci pencarian atau pilih kategori lain."
        />
      ) : (
        <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.map((p) => (
            <div
              key={p.id}
              className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 shadow-sm transition hover:shadow-md dark:border-slate-800 dark:bg-slate-900"
            >
              <div>
                <div className="flex items-center justify-between">
                  <span className="rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-semibold capitalize text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
                    {p.category}
                  </span>
                  <span
                    className={`text-xs font-medium ${
                      p.stock > 0 ? "text-slate-500" : "text-rose-600"
                    }`}
                  >
                    {p.stock > 0 ? `Stok ${p.stock}` : "Stok Habis"}
                  </span>
                </div>
                <Link href={`/menu/${p.id}`}>
                  <h3 className="mt-3 text-lg font-bold hover:text-emerald-600">{p.name}</h3>
                </Link>
                <p className="mt-1 line-clamp-2 text-sm text-slate-500 dark:text-slate-400">
                  {p.description || "Menu favorit Kantin Kampus."}
                </p>
              </div>

              <div className="mt-5 flex items-center justify-between border-t border-slate-100 pt-4 dark:border-slate-800">
                <span className="text-lg font-bold text-emerald-600">
                  {formatRupiah(p.price)}
                </span>
                <div className="flex gap-2">
                  <Link
                    href={`/menu/${p.id}`}
                    className="rounded-xl border border-slate-200 px-3 py-2 text-xs font-semibold hover:bg-slate-50 dark:border-slate-700 dark:hover:bg-slate-800"
                  >
                    Detail
                  </Link>
                  <button
                    disabled={p.stock <= 0}
                    onClick={() => addToCart(p, 1)}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    <ShoppingCart className="h-3.5 w-3.5" />
                    Tambah
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </AppShell>
  );
}
