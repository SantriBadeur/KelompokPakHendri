import type {
  AuditRecord,
  GatewayHealth,
  InventoryMovement,
  NotificationItem,
  Order,
  Payment,
  Product,
  StockItem,
  User,
} from "./types";

export const API_URL =
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

export const JAEGER_URL =
  process.env.NEXT_PUBLIC_JAEGER_URL || "http://localhost:16686";

function randomHex(bytes: number): string {
  const arr = new Uint8Array(bytes);
  if (typeof crypto !== "undefined" && crypto.getRandomValues) {
    crypto.getRandomValues(arr);
  } else {
    for (let i = 0; i < bytes; i++) arr[i] = Math.floor(Math.random() * 256);
  }
  return Array.from(arr, (b) => b.toString(16).padStart(2, "0")).join("");
}

export function newRequestID(): string {
  if (typeof crypto !== "undefined" && crypto.randomUUID) {
    return crypto.randomUUID();
  }
  return `req-${randomHex(8)}`;
}

export function newTraceparent(): { traceparent: string; traceId: string } {
  const traceId = randomHex(16);
  const spanId = randomHex(8);
  return { traceparent: `00-${traceId}-${spanId}-01`, traceId };
}

export function formatRupiah(val: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(val || 0);
}

export function formatTanggal(iso: string): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    timeStyle: "medium",
  }).format(d);
}

export class ApiError extends Error {
  status: number;
  traceId?: string;
  requestId?: string;
  constructor(message: string, status: number, traceId?: string, requestId?: string) {
    super(message);
    this.status = status;
    this.traceId = traceId;
    this.requestId = requestId;
  }
}

async function request<T>(
  path: string,
  options: RequestInit & { token?: string | null; idempotencyKey?: string } = {}
): Promise<{ data: T; traceId: string; requestId: string }> {
  const { traceparent, traceId: genTrace } = newTraceparent();
  const reqId = newRequestID();
  const headers = new Headers(options.headers || {});
  headers.set("Content-Type", "application/json");
  headers.set("traceparent", traceparent);
  headers.set("X-Request-ID", reqId);
  if (options.token) {
    headers.set("Authorization", `Bearer ${options.token}`);
  }
  if (options.idempotencyKey) {
    headers.set("Idempotency-Key", options.idempotencyKey);
  }

  const res = await fetch(`${API_URL}${path}`, {
    ...options,
    headers,
    cache: "no-store",
  });

  const respTrace = res.headers.get("X-Trace-ID") || genTrace;
  const respReq = res.headers.get("X-Request-ID") || reqId;

  const text = await res.text();
  let parsed: Record<string, unknown> = {};
  try {
    parsed = text ? JSON.parse(text) : {};
  } catch {
    parsed = {};
  }

  if (!res.ok) {
    const msg =
      (parsed.error as string) ||
      (parsed.detail as string) ||
      `Permintaan gagal (HTTP ${res.status})`;
    throw new ApiError(msg, res.status, respTrace, respReq);
  }

  return { data: parsed as T, traceId: respTrace, requestId: respReq };
}

export const api = {
  health: () => request<GatewayHealth>("/healthz").then((r) => r.data),

  login: (identifier: string, password: string) =>
    request<{ token: string; user: User }>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ identifier, password }),
    }).then((r) => r.data),

  logout: (token: string) =>
    request<{ status: string }>("/api/v1/auth/logout", {
      method: "POST",
      token,
    }).then((r) => r.data),

  listProducts: () =>
    request<{ items: Product[]; count: number }>("/api/v1/products").then((r) => r.data.items),

  getProduct: (id: string) =>
    request<Product>(`/api/v1/products/${encodeURIComponent(id)}`).then((r) => r.data),

  createProduct: (
    token: string,
    body: { id?: string; name: string; description: string; category: string; price: number; stock: number }
  ) =>
    request<Product>("/api/v1/products", {
      method: "POST",
      token,
      body: JSON.stringify(body),
    }).then((r) => r.data),

  updateProduct: (
    token: string,
    id: string,
    body: Partial<{ name: string; description: string; category: string; price: number; stock: number; is_active: boolean }>
  ) =>
    request<Product>(`/api/v1/products/${encodeURIComponent(id)}`, {
      method: "PATCH",
      token,
      body: JSON.stringify(body),
    }).then((r) => r.data),

  createOrder: (
    token: string,
    body: { student_id: string; product_id: string; qty: number; payment_method: "qris" | "ewallet" | "card" },
    idempotencyKey: string
  ) =>
    request<Order>("/api/v1/orders", {
      method: "POST",
      token,
      idempotencyKey,
      body: JSON.stringify(body),
    }),

  listOrders: (token: string, limit = 50) =>
    request<{ items: Order[] }>(`/api/v1/orders?limit=${limit}`, { token }).then((r) => r.data.items),

  getOrder: (token: string, id: string) =>
    request<Order>(`/api/v1/orders/${encodeURIComponent(id)}`, { token }).then((r) => r.data),

  listPayments: (token: string, limit = 50) =>
    request<{ items: Payment[] }>(`/api/v1/payments?limit=${limit}`, { token }).then((r) => r.data.items),

  getPaymentByOrder: (token: string, orderId: string) =>
    request<Payment>(`/api/v1/payments/order/${encodeURIComponent(orderId)}`, { token }).then((r) => r.data),

  getInventory: (token: string) =>
    request<{ items: StockItem[]; movements: InventoryMovement[] }>("/api/v1/inventory", { token }).then((r) => r.data),

  adjustStock: (token: string, productId: string, delta: number, reason: string) =>
    request<{ product_id: string; stock_before: number; stock_after: number }>(
      `/api/v1/inventory/${encodeURIComponent(productId)}/adjust`,
      {
        method: "POST",
        token,
        body: JSON.stringify({ delta, reason }),
      }
    ).then((r) => r.data),

  listNotifications: (token: string, limit = 30) =>
    request<{ items: NotificationItem[] }>(`/api/v1/notifications?limit=${limit}`, { token }).then(
      (r) => r.data.items
    ),

  listAudit: (token: string, params: { actor_id?: string; action?: string; trace_id?: string; limit?: number } = {}) => {
    const qs = new URLSearchParams();
    if (params.actor_id) qs.set("actor_id", params.actor_id);
    if (params.action) qs.set("action", params.action);
    if (params.trace_id) qs.set("trace_id", params.trace_id);
    qs.set("limit", String(params.limit || 80));
    return request<{ items: AuditRecord[] }>(`/api/v1/audit?${qs.toString()}`, { token }).then(
      (r) => r.data.items
    );
  },
};
