"use client";

import React, { useCallback, useEffect, useState } from "react";
import { ExternalLink, RefreshCw, ShieldCheck } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { EmptyState, ErrorState, LoadingState, StatusBadge } from "@/components/States";
import { useApp } from "@/context/AppContext";
import { api, formatTanggal, JAEGER_URL } from "@/lib/api";
import type { AuditRecord } from "@/lib/types";

export default function AdminAuditPage() {
  const { user, token } = useApp();
  const [records, setRecords] = useState<AuditRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [actorFilter, setActorFilter] = useState("");
  const [actionFilter, setActionFilter] = useState("");
  const [traceFilter, setTraceFilter] = useState("");

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError("");
    try {
      const items = await api.listAudit(token, {
        actor_id: actorFilter.trim(),
        action: actionFilter.trim(),
        trace_id: traceFilter.trim(),
        limit: 100,
      });
      setRecords(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Audit Service tidak tersedia.");
    } finally {
      setLoading(false);
    }
  }, [token, actorFilter, actionFilter, traceFilter]);

  useEffect(() => {
    load();
  }, [load]);

  if (user && user.role !== "admin") {
    return (
      <AppShell title="Riwayat Audit">
        <ErrorState message="Riwayat audit hanya dapat diakses oleh Administrator." />
      </AppShell>
    );
  }

  return (
    <AppShell title="Riwayat Audit (Append-Only)">
      <div className="mb-4 rounded-2xl border border-emerald-200 bg-emerald-50/70 p-4 text-xs text-emerald-900 dark:border-emerald-900/50 dark:bg-emerald-950/30 dark:text-emerald-200">
        <p className="flex items-center gap-2 font-bold">
          <ShieldCheck className="h-4 w-4" /> Jaminan Integritas Audit Trail
        </p>
        <p className="mt-1">
          Catatan audit disimpan terpisah di `audit_db` dengan hak database append-only (`INSERT` & `SELECT` saja; `UPDATE` dan `DELETE` ditolak oleh PostgreSQL serta API).
        </p>
      </div>

      <div className="mb-4 grid gap-3 sm:grid-cols-4">
        <input
          value={actorFilter}
          onChange={(e) => setActorFilter(e.target.value)}
          placeholder="Filter Actor ID (mis. STU001)"
          className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-800 dark:bg-slate-900"
        />
        <input
          value={actionFilter}
          onChange={(e) => setActionFilter(e.target.value)}
          placeholder="Filter Action (mis. order.created)"
          className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-800 dark:bg-slate-900"
        />
        <input
          value={traceFilter}
          onChange={(e) => setTraceFilter(e.target.value)}
          placeholder="Filter Trace ID"
          className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-800 dark:bg-slate-900"
        />
        <button
          onClick={load}
          className="inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-700"
        >
          <RefreshCw className="h-4 w-4" /> Terapkan Filter
        </button>
      </div>

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={load} />
      ) : records.length === 0 ? (
        <EmptyState
          title="Tidak ada catatan audit"
          description="Belum ada aktivitas yang cocok dengan filter Anda."
        />
      ) : (
        <div className="space-y-3">
          {records.map((r) => (
            <div
              key={r.audit_id}
              className="rounded-2xl border border-slate-200 bg-white p-4 text-xs dark:border-slate-800 dark:bg-slate-900"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="rounded-lg bg-slate-100 px-2 py-1 font-mono font-bold dark:bg-slate-800">
                    {r.action}
                  </span>
                  <span className="font-semibold">
                    {r.actor_id} ({r.actor_role})
                  </span>
                  <span className="text-slate-500">
                    → {r.entity_type}:{r.entity_id}
                  </span>
                </div>
                <div className="flex items-center gap-2">
                  <StatusBadge status={r.result} />
                  <span className="text-slate-400">{formatTanggal(r.occurred_at)}</span>
                </div>
              </div>

              <div className="mt-2 flex flex-wrap gap-4 font-mono text-[11px] text-slate-500">
                <span>Request: {r.request_id || "-"}</span>
                <span>
                  Trace: {r.trace_id || "-"}{" "}
                  {r.trace_id && (
                    <a
                      href={`${JAEGER_URL}/trace/${r.trace_id}`}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-0.5 text-emerald-600 hover:underline"
                    >
                      Jaeger <ExternalLink className="h-3 w-3" />
                    </a>
                  )}
                </span>
                <span>IP: {r.source_ip || "-"}</span>
              </div>

              {(r.before_data || r.after_data) && (
                <div className="mt-3 grid gap-2 sm:grid-cols-2">
                  <div className="rounded-xl bg-slate-50 p-2.5 dark:bg-slate-800/60">
                    <p className="mb-1 font-semibold text-slate-500">Before</p>
                    <pre className="overflow-x-auto font-mono text-[11px]">
                      {r.before_data ? JSON.stringify(r.before_data, null, 2) : "null"}
                    </pre>
                  </div>
                  <div className="rounded-xl bg-slate-50 p-2.5 dark:bg-slate-800/60">
                    <p className="mb-1 font-semibold text-slate-500">After</p>
                    <pre className="overflow-x-auto font-mono text-[11px]">
                      {r.after_data ? JSON.stringify(r.after_data, null, 2) : "null"}
                    </pre>
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </AppShell>
  );
}
