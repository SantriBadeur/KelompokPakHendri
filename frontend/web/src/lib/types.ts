export type UserRole = "student" | "admin";

export interface User {
  id: string;
  name: string;
  email: string;
  role: UserRole;
  faculty: string;
}

export interface Product {
  id: string;
  name: string;
  description: string;
  category: "makanan" | "minuman" | "snack";
  price: number;
  stock: number;
  image_url: string;
  is_active: boolean;
  updated_at: string;
}

export interface CartItem {
  product: Product;
  qty: number;
}

export interface Order {
  id: string;
  student_id: string;
  student_name: string;
  faculty: string;
  product_id: string;
  product_name: string;
  category: string;
  qty: number;
  unit_price: number;
  amount: number;
  payment_method: "qris" | "ewallet" | "card";
  status: "pending" | "paid" | "failed" | "cancelled";
  payment_status: string;
  trace_id: string;
  request_id: string;
  created_at: string;
  updated_at: string;
}

export interface Payment {
  id: string;
  order_id: string;
  student_id: string;
  student_name: string;
  faculty: string;
  product_id: string;
  product_name: string;
  category: string;
  qty: number;
  amount: number;
  method: "qris" | "ewallet" | "card";
  status: "completed" | "failed";
  failure_reason: string;
  trace_id: string;
  request_id: string;
  created_at: string;
}

export interface StockItem {
  product_id: string;
  product_name: string;
  category: string;
  stock: number;
  updated_at: string;
}

export interface InventoryMovement {
  id: string;
  order_id: string | null;
  product_id: string;
  product_name: string;
  category: string;
  delta: number;
  stock_after: number;
  reason: string;
  created_at: string;
}

export interface NotificationItem {
  id: string;
  event_id: string;
  order_id: string;
  student_id: string;
  channel: string;
  title: string;
  message: string;
  status: "sent" | "failed";
  error_detail: string;
  trace_id: string;
  request_id: string;
  created_at: string;
}

export interface AuditRecord {
  audit_id: string;
  actor_id: string;
  actor_role: string;
  action: string;
  entity_type: string;
  entity_id: string;
  before_data: Record<string, unknown> | null;
  after_data: Record<string, unknown> | null;
  source_ip: string;
  request_id: string;
  trace_id: string;
  occurred_at: string;
  result: "success" | "failure" | "denied";
}

export interface GatewayHealth {
  status: string;
  service: string;
  services: Record<string, string>;
}
