"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { ArrowLeft, ShoppingBag, ShoppingCart } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { ErrorState, LoadingState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatRupiah } from "@/lib/api";
import type { Product } from "@/lib/types";

export default function ProductDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { addToCart } = useApp();
  const [product, setProduct] = useState<Product | null>(null);
  const [qty, setQty] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const p = await api.getProduct(id);
      setProduct(p);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Produk tidak ditemukan.");
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <AppShell title="Detail Produk">
      <Link
        href="/menu"
        className="mb-4 inline-flex items-center gap-1.5 text-sm font-medium text-slate-500 hover:text-slate-900 dark:hover:text-white"
      >
        <ArrowLeft className="h-4 w-4" /> Kembali ke Katalog
      </Link>

      {loading ? (
        <LoadingState />
      ) : error || !product ? (
        <ErrorState message={error || "Produk tidak tersedia"} onRetry={load} />
      ) : (
        <div className="mx-auto max-w-2xl rounded-3xl border border-slate-200 bg-white p-6 shadow-sm dark:border-slate-800 dark:bg-slate-900 sm:p-8">
          <div className="flex items-center justify-between">
            <span className="rounded-full bg-emerald-100 px-3 py-1 text-xs font-semibold uppercase text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
              {product.category}
            </span>
            <span className="text-xs font-mono text-slate-400">{product.id}</span>
          </div>

          <h2 className="mt-4 text-2xl font-bold">{product.name}</h2>
          <p className="mt-2 text-sm leading-relaxed text-slate-600 dark:text-slate-300">
            {product.description || "Hidangan segar pilihan Kantin Kampus."}
          </p>

          <div className="mt-6 grid grid-cols-2 gap-4 rounded-2xl bg-slate-50 p-4 dark:bg-slate-800/60">
            <div>
              <p className="text-xs text-slate-500">Harga Satuan</p>
              <p className="mt-1 text-xl font-bold text-emerald-600">
                {formatRupiah(product.price)}
              </p>
            </div>
            <div>
              <p className="text-xs text-slate-500">Stok Tersedia</p>
              <p className="mt-1 text-xl font-bold">{product.stock} porsi</p>
            </div>
          </div>

          <div className="mt-6 flex flex-wrap items-center gap-4">
            <div className="flex items-center rounded-xl border border-slate-200 dark:border-slate-700">
              <button
                onClick={() => setQty((q) => Math.max(1, q - 1))}
                className="px-3.5 py-2 text-lg font-bold"
              >
                -
              </button>
              <input
                type="number"
                min={1}
                max={Math.min(20, Math.max(1, product.stock))}
                value={qty}
                onChange={(e) =>
                  setQty(Math.min(20, Math.max(1, Number(e.target.value) || 1)))
                }
                className="w-14 bg-transparent text-center text-sm font-bold outline-none"
              />
              <button
                onClick={() => setQty((q) => Math.min(20, q + 1))}
                className="px-3.5 py-2 text-lg font-bold"
              >
                +
              </button>
            </div>
            <div className="text-sm">
              Subtotal:{" "}
              <strong className="text-emerald-600">
                {formatRupiah(product.price * qty)}
              </strong>
            </div>
          </div>

          <div className="mt-6 flex flex-wrap gap-3">
            <button
              disabled={product.stock < qty}
              onClick={() => addToCart(product, qty)}
              className="inline-flex flex-1 items-center justify-center gap-2 rounded-xl border border-emerald-600 px-4 py-3 text-sm font-semibold text-emerald-700 transition hover:bg-emerald-50 disabled:opacity-50 dark:text-emerald-300 dark:hover:bg-emerald-950/40"
            >
              <ShoppingCart className="h-4 w-4" />
              Masukkan Keranjang
            </button>
            <button
              disabled={product.stock < qty}
              onClick={() => {
                addToCart(product, qty);
                router.push("/checkout");
              }}
              className="inline-flex flex-1 items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-3 text-sm font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-50"
            >
              <ShoppingBag className="h-4 w-4" />
              Pesan Sekarang
            </button>
          </div>
        </div>
      )}
    </AppShell>
  );
}
