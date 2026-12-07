"use client";

import React from "react";
import Link from "next/link";
import { ArrowRight, Trash2 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { formatRupiah } from "@/lib/api";

export default function CartPage() {
  const { cart, updateCartQty, removeFromCart, clearCart } = useApp();
  const total = cart.reduce((acc, c) => acc + c.product.price * c.qty, 0);

  return (
    <AppShell title="Keranjang Belanja">
      {cart.length === 0 ? (
        <EmptyState
          title="Keranjang masih kosong"
          description="Tambahkan makanan atau minuman dari Katalog Menu sebelum melanjutkan checkout."
          action={
            <Link
              href="/menu"
              className="inline-flex items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2.5 text-sm font-semibold text-white"
            >
              Lihat Katalog Menu
            </Link>
          }
        />
      ) : (
        <div className="grid gap-6 lg:grid-cols-3">
          <div className="space-y-3 lg:col-span-2">
            {cart.map((item) => (
              <div
                key={item.product.id}
                className="flex flex-col justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900 sm:flex-row sm:items-center"
              >
                <div>
                  <p className="font-bold">{item.product.name}</p>
                  <p className="text-xs text-slate-500">
                    {formatRupiah(item.product.price)} / porsi · Maks 20 porsi
                  </p>
                </div>
                <div className="flex items-center gap-4">
                  <div className="flex items-center rounded-xl border border-slate-200 dark:border-slate-700">
                    <button
                      onClick={() => updateCartQty(item.product.id, item.qty - 1)}
                      className="px-3 py-1 font-bold"
                    >
                      -
                    </button>
                    <span className="w-8 text-center text-sm font-semibold">
                      {item.qty}
                    </span>
                    <button
                      onClick={() => updateCartQty(item.product.id, item.qty + 1)}
                      className="px-3 py-1 font-bold"
                    >
                      +
                    </button>
                  </div>
                  <p className="w-28 text-right text-sm font-bold">
                    {formatRupiah(item.product.price * item.qty)}
                  </p>
                  <button
                    onClick={() => removeFromCart(item.product.id)}
                    className="rounded-lg p-2 text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                    title="Hapus item"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}
            <button
              onClick={clearCart}
              className="text-xs font-semibold text-rose-600 hover:underline"
            >
              Kosongkan Keranjang
            </button>
          </div>

          <div className="h-fit rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <h3 className="text-base font-bold">Ringkasan Belanja</h3>
            <div className="mt-4 space-y-2 border-b border-slate-100 pb-4 text-sm dark:border-slate-800">
              <div className="flex justify-between">
                <span className="text-slate-500">Jumlah item</span>
                <span>{cart.reduce((a, b) => a + b.qty, 0)} porsi</span>
              </div>
              <div className="flex justify-between font-bold">
                <span>Total Bayar</span>
                <span className="text-emerald-600">{formatRupiah(total)}</span>
              </div>
            </div>
            <Link
              href="/checkout"
              className="mt-4 flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-600 py-3 text-sm font-semibold text-white transition hover:bg-emerald-700"
            >
              Lanjut ke Checkout <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </div>
      )}
    </AppShell>
  );
}
