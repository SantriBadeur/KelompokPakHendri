"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { CheckCircle2, CreditCard, Loader2, ShieldAlert } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, ApiError, formatRupiah, JAEGER_URL, newRequestID } from "@/lib/api";
import type { Order } from "@/lib/types";

export default function CheckoutPage() {
  const { user, token, cart, clearCart, pushToast, refreshNotifications } = useApp();
  const router = useRouter();
  const [method, setMethod] = useState<"qris" | "ewallet" | "card">("qris");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [createdOrders, setCreatedOrders] = useState<Order[]>([]);
  const [lastTrace, setLastTrace] = useState<{ traceId: string; requestId: string } | null>(null);

  const total = cart.reduce((acc, c) => acc + c.product.price * c.qty, 0);

  async function handleCheckout(e: React.FormEvent) {
    e.preventDefault();
    if (!token || !user || cart.length === 0) return;
    setError("");
    setSubmitting(true);

    try {
      const results: Order[] = [];
      let traceInfo: { traceId: string; requestId: string } | null = null;
      for (const item of cart) {
        if (item.qty < 1 || item.qty > 20) {
          throw new Error(`Jumlah ${item.product.name} harus 1 sampai 20.`);
        }
        const idemKey = `checkout-${user.id}-${item.product.id}-${newRequestID()}`;
        const res = await api.createOrder(
          token,
          {
            student_id: user.id,
            product_id: item.product.id,
            qty: item.qty,
            payment_method: method,
          },
          idemKey
        );
        results.push(res.data);
        traceInfo = { traceId: res.traceId, requestId: res.requestId };
      }

      setCreatedOrders(results);
      setLastTrace(traceInfo);
      clearCart();
      pushToast("success", `${results.length} pesanan berhasil dikirim ke antrean pembayaran!`);
      setTimeout(() => {
        refreshNotifications();
      }, 1500);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Gagal memproses checkout.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AppShell title="Checkout Pesanan">
      {createdOrders.length > 0 ? (
        <div className="mx-auto max-w-2xl rounded-3xl border border-emerald-200 bg-white p-8 shadow-sm dark:border-emerald-900/50 dark:bg-slate-900">
          <div className="flex items-center gap-3 text-emerald-600">
            <CheckCircle2 className="h-8 w-8" />
            <div>
              <h2 className="text-xl font-bold">Pesanan Berhasil Dibuat!</h2>
              <p className="text-xs text-slate-500">
                Event `kantin.order.created` telah dipublikasikan ke NATS JetStream.
              </p>
            </div>
          </div>

          {lastTrace && (
            <div className="mt-5 rounded-2xl bg-slate-50 p-4 text-xs dark:bg-slate-800/70">
              <p className="font-semibold text-slate-700 dark:text-slate-200">
                Distributed Tracing Context
              </p>
              <p className="mt-1 font-mono">Trace ID: {lastTrace.traceId}</p>
              <p className="font-mono">Request ID: {lastTrace.requestId}</p>
              <a
                href={`${JAEGER_URL}/trace/${lastTrace.traceId}`}
                target="_blank"
                rel="noreferrer"
                className="mt-2 inline-block font-semibold text-emerald-600 hover:underline"
              >
                Lihat Trace Transaksi di Jaeger ↗
              </a>
            </div>
          )}

          <div className="mt-5 space-y-2">
            {createdOrders.map((o) => (
              <div
                key={o.id}
                className="flex items-center justify-between rounded-xl border border-slate-200 p-3 text-sm dark:border-slate-800"
              >
                <div>
                  <p className="font-semibold">{o.product_name} ({o.qty}x)</p>
                  <p className="font-mono text-xs text-slate-500">{o.id}</p>
                </div>
                <Link
                  href={`/pesanan/${o.id}`}
                  className="rounded-xl bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white"
                >
                  Pantau Status
                </Link>
              </div>
            ))}
          </div>

          <div className="mt-6 flex gap-3">
            <button
              onClick={() => router.push("/pesanan")}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-semibold dark:border-slate-700"
            >
              Riwayat Pesanan
            </button>
            <button
              onClick={() => router.push("/menu")}
              className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white"
            >
              Pesan Lagi
            </button>
          </div>
        </div>
      ) : cart.length === 0 ? (
        <EmptyState
          title="Tidak ada item untuk checkout"
          description="Pilih makanan atau minuman terlebih dahulu dari katalog."
          action={
            <Link
              href="/menu"
              className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white"
            >
              Buka Katalog Menu
            </Link>
          }
        />
      ) : (
        <form onSubmit={handleCheckout} className="grid gap-6 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            {error && (
              <div className="flex items-center gap-2 rounded-2xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-300">
                <ShieldAlert className="h-4 w-4 shrink-0" />
                {error}
              </div>
            )}

            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <h3 className="text-base font-bold">Item Pesanan</h3>
              <div className="mt-3 divide-y divide-slate-100 dark:divide-slate-800">
                {cart.map((c) => (
                  <div key={c.product.id} className="flex justify-between py-2.5 text-sm">
                    <span>
                      {c.product.name} × {c.qty}
                    </span>
                    <span className="font-semibold">
                      {formatRupiah(c.product.price * c.qty)}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
              <h3 className="mb-3 flex items-center gap-2 text-base font-bold">
                <CreditCard className="h-4 w-4 text-emerald-600" />
                Metode Pembayaran
              </h3>
              <div className="grid gap-3 sm:grid-cols-3">
                {[
                  { id: "qris", label: "QRIS", desc: "Scan instan semua bank" },
                  { id: "ewallet", label: "E-Wallet", desc: "GoPay / OVO / Dana" },
                  { id: "card", label: "Kartu Debit/Kredit", desc: "Visa / Mastercard" },
                ].map((opt) => (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => setMethod(opt.id as "qris" | "ewallet" | "card")}
                    className={`rounded-2xl border p-4 text-left transition ${
                      method === opt.id
                        ? "border-emerald-600 bg-emerald-50/70 dark:bg-emerald-950/40"
                        : "border-slate-200 hover:bg-slate-50 dark:border-slate-800 dark:hover:bg-slate-800"
                    }`}
                  >
                    <p className="text-sm font-bold">{opt.label}</p>
                    <p className="mt-0.5 text-xs text-slate-500">{opt.desc}</p>
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="h-fit rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <h3 className="text-base font-bold">Konfirmasi Pembayaran</h3>
            <p className="mt-1 text-xs text-slate-500">
              Pemesan: {user?.name} ({user?.id})
            </p>
            <div className="mt-4 flex justify-between border-t border-slate-100 pt-4 text-base font-bold dark:border-slate-800">
              <span>Total</span>
              <span className="text-emerald-600">{formatRupiah(total)}</span>
            </div>
            <button
              type="submit"
              disabled={submitting}
              className="mt-5 flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-600 py-3 text-sm font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-60"
            >
              {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
              {submitting ? "Memproses Pesanan..." : "Bayar & Buat Pesanan"}
            </button>
          </div>
        </form>
      )}
    </AppShell>
  );
}
