"use client";

import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api } from "@/lib/api";
import type { CartItem, NotificationItem, Product, User } from "@/lib/types";

interface ToastMessage {
  id: string;
  type: "success" | "error" | "info";
  text: string;
}

interface AppContextValue {
  user: User | null;
  token: string | null;
  ready: boolean;
  theme: "light" | "dark";
  toggleTheme: () => void;
  login: (identifier: string, password: string) => Promise<User>;
  logout: () => Promise<void>;
  cart: CartItem[];
  addToCart: (product: Product, qty?: number) => void;
  updateCartQty: (productId: string, qty: number) => void;
  removeFromCart: (productId: string) => void;
  clearCart: () => void;
  notifications: NotificationItem[];
  refreshNotifications: () => Promise<void>;
  toasts: ToastMessage[];
  pushToast: (type: "success" | "error" | "info", text: string) => void;
}

const AppContext = createContext<AppContextValue | undefined>(undefined);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [theme, setTheme] = useState<"light" | "dark">("light");
  const [cart, setCart] = useState<CartItem[]>([]);
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);

  const pushToast = useCallback((type: "success" | "error" | "info", text: string) => {
    const id = Math.random().toString(36).slice(2);
    setToasts((prev) => [...prev, { id, type, text }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 4500);
  }, []);

  useEffect(() => {
    try {
      const savedToken = localStorage.getItem("kantin_token");
      const savedUser = localStorage.getItem("kantin_user");
      const savedCart = localStorage.getItem("kantin_cart");
      const savedTheme = localStorage.getItem("kantin_theme") as "light" | "dark" | null;
      if (savedToken && savedUser) {
        setToken(savedToken);
        setUser(JSON.parse(savedUser));
      }
      if (savedCart) {
        setCart(JSON.parse(savedCart));
      }
      if (savedTheme === "dark") {
        setTheme("dark");
        document.documentElement.classList.add("dark");
      }
    } catch {
      // Abaikan localStorage corrupt
    }
    setReady(true);
  }, []);

  useEffect(() => {
    if (!ready) return;
    localStorage.setItem("kantin_cart", JSON.stringify(cart));
  }, [cart, ready]);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => {
      const next = prev === "light" ? "dark" : "light";
      localStorage.setItem("kantin_theme", next);
      document.documentElement.classList.toggle("dark", next === "dark");
      return next;
    });
  }, []);

  const refreshNotifications = useCallback(async () => {
    if (!token) return;
    try {
      const list = await api.listNotifications(token, 20);
      setNotifications(list);
    } catch {
      // Layanan notifikasi mungkin sedang dimatikan saat demo
    }
  }, [token]);

  useEffect(() => {
    if (!token) {
      setNotifications([]);
      return;
    }
    refreshNotifications();
    const timer = setInterval(refreshNotifications, 8000);
    return () => clearInterval(timer);
  }, [token, refreshNotifications]);

  const login = useCallback(async (identifier: string, password: string) => {
    const res = await api.login(identifier, password);
    setToken(res.token);
    setUser(res.user);
    localStorage.setItem("kantin_token", res.token);
    localStorage.setItem("kantin_user", JSON.stringify(res.user));
    pushToast("success", `Selamat datang, ${res.user.name}`);
    return res.user;
  }, [pushToast]);

  const logout = useCallback(async () => {
    if (token) {
      try {
        await api.logout(token);
      } catch {
        // Tetap hapus sesi lokal meski gateway gagal
      }
    }
    setToken(null);
    setUser(null);
    localStorage.removeItem("kantin_token");
    localStorage.removeItem("kantin_user");
    pushToast("info", "Anda telah keluar dari aplikasi.");
  }, [token, pushToast]);

  const addToCart = useCallback(
    (product: Product, qty = 1) => {
      setCart((prev) => {
        const idx = prev.findIndex((c) => c.product.id === product.id);
        if (idx >= 0) {
          const updated = [...prev];
          const nextQty = Math.min(20, updated[idx].qty + qty);
          updated[idx] = { product, qty: nextQty };
          return updated;
        }
        return [...prev, { product, qty: Math.min(20, Math.max(1, qty)) }];
      });
      pushToast("success", `${product.name} ditambahkan ke keranjang.`);
    },
    [pushToast]
  );

  const updateCartQty = useCallback((productId: string, qty: number) => {
    if (qty <= 0) {
      setCart((prev) => prev.filter((c) => c.product.id !== productId));
      return;
    }
    setCart((prev) =>
      prev.map((c) =>
        c.product.id === productId ? { ...c, qty: Math.min(20, qty) } : c
      )
    );
  }, []);

  const removeFromCart = useCallback((productId: string) => {
    setCart((prev) => prev.filter((c) => c.product.id !== productId));
  }, []);

  const clearCart = useCallback(() => {
    setCart([]);
  }, []);

  return (
    <AppContext.Provider
      value={{
        user,
        token,
        ready,
        theme,
        toggleTheme,
        login,
        logout,
        cart,
        addToCart,
        updateCartQty,
        removeFromCart,
        clearCart,
        notifications,
        refreshNotifications,
        toasts,
        pushToast,
      }}
    >
      {children}
    </AppContext.Provider>
  );
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error("useApp harus digunakan di dalam AppProvider");
  return ctx;
}
