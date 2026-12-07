package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kelompok10/kantin-platform/shared/middleware"
	"github.com/kelompok10/kantin-platform/shared/observability"
)

type Gateway struct {
	orderURL        string
	paymentURL      string
	inventoryURL    string
	notificationURL string
	auditURL        string
	client          *http.Client
	logger          *slog.Logger
}

func (g *Gateway) proxy(targetBase, targetPath string, requireAuth bool, requiredRole string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if targetBase == "" {
			middleware.WriteError(w, http.StatusServiceUnavailable, "layanan tujuan belum dikonfigurasi")
			return
		}

		var claims *middleware.Claims
		if requireAuth {
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") {
				middleware.WriteError(w, http.StatusUnauthorized, "token autentikasi diperlukan")
				return
			}
			var err error
			claims, err = middleware.ParseToken(strings.TrimPrefix(auth, "Bearer "))
			if err != nil {
				middleware.WriteError(w, http.StatusUnauthorized, "token tidak valid atau kedaluwarsa")
				return
			}
			if requiredRole != "" && claims.Role != requiredRole {
				middleware.WriteError(w, http.StatusForbidden, "akses ditolak untuk peran "+claims.Role)
				return
			}
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "gagal membaca body request")
			return
		}

		fullURL := strings.TrimRight(targetBase, "/") + targetPath
		if r.URL.RawQuery != "" {
			fullURL += "?" + r.URL.RawQuery
		}

		req, err := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(body))
		if err != nil {
			middleware.WriteError(w, http.StatusBadGateway, "gagal menyiapkan request upstream")
			return
		}
		if ct := r.Header.Get("Content-Type"); ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		if idem := r.Header.Get("Idempotency-Key"); idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		req.Header.Set("X-Source-IP", middleware.ClientIP(r))
		if claims != nil {
			req.Header.Set("X-Actor-ID", claims.UserID)
			req.Header.Set("X-Actor-Role", claims.Role)
		}
		middleware.InjectOutbound(r.Context(), req)

		resp, err := g.client.Do(req)
		if err != nil {
			observability.LogWithTrace(r.Context(), g.logger, slog.LevelError, "upstream service tidak merespons",
				"upstream", fullURL, "error", err)
			middleware.WriteError(w, http.StatusBadGateway, "layanan backend sedang tidak tersedia")
			return
		}
		defer resp.Body.Close()

		for _, h := range []string{"Content-Type", "X-Request-ID", "X-Trace-ID"} {
			if v := resp.Header.Get(h); v != "" {
				w.Header().Set(h, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}

func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	targets := map[string]string{
		"order":        g.orderURL,
		"payment":      g.paymentURL,
		"inventory":    g.inventoryURL,
		"notification": g.notificationURL,
		"audit":        g.auditURL,
	}

	results := make(map[string]string, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for name, base := range targets {
		wg.Add(1)
		go func(svc, url string) {
			defer wg.Done()
			status := "unconfigured"
			if url != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
				defer cancel()
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+"/healthz", nil)
				middleware.InjectOutbound(ctx, req)
				resp, err := g.client.Do(req)
				if err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						status = "ok"
					} else {
						status = "degraded"
					}
				} else {
					status = "unreachable"
				}
			}
			mu.Lock()
			results[svc] = status
			mu.Unlock()
		}(name, base)
	}
	wg.Wait()

	overall := "ok"
	for _, st := range results {
		if st != "ok" {
			overall = "degraded"
			break
		}
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"status":   overall,
		"service":  "api-gateway",
		"services": results,
	})
}

func (g *Gateway) handleProductRoute(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.Method == http.MethodGet {
		g.proxy(g.orderURL, "/products/"+id, false, "")(w, r)
		return
	}
	g.proxy(g.orderURL, "/products/"+id, true, "admin")(w, r)
}

func (g *Gateway) handleProductsRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		g.proxy(g.orderURL, "/products", false, "")(w, r)
		return
	}
	g.proxy(g.orderURL, "/products", true, "admin")(w, r)
}

func (g *Gateway) handleMe(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		middleware.WriteError(w, http.StatusUnauthorized, "token diperlukan")
		return
	}
	claims, err := middleware.ParseToken(strings.TrimPrefix(auth, "Bearer "))
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "token tidak valid")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"id":      claims.UserID,
		"name":    claims.Name,
		"email":   claims.Email,
		"role":    claims.Role,
		"faculty": claims.Faculty,
	})
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "api-gateway")
	logger := observability.InitLogger(serviceName)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, err := observability.InitTracer(ctx, serviceName)
	if err != nil {
		logger.Warn("tracer init gagal", "error", err)
	} else {
		defer func() { _ = shutdownTracer(context.Background()) }()
	}

	gw := &Gateway{
		orderURL:        getEnv("ORDER_URL", "http://order:8001"),
		paymentURL:      getEnv("PAYMENT_URL", "http://payment:8002"),
		inventoryURL:    getEnv("INVENTORY_URL", "http://inventory:8003"),
		notificationURL: getEnv("NOTIFICATION_URL", "http://notification:8004"),
		auditURL:        getEnv("AUDIT_URL", "http://audit:8005"),
		client:          &http.Client{Timeout: 8 * time.Second},
		logger:          logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", gw.handleHealth)
	mux.HandleFunc("GET /api/v1/auth/me", gw.handleMe)
	mux.HandleFunc("POST /api/v1/auth/login", gw.proxy(gw.orderURL, "/auth/login", false, ""))
	mux.HandleFunc("POST /api/v1/auth/logout", gw.proxy(gw.orderURL, "/auth/logout", true, ""))

	mux.HandleFunc("GET /api/v1/products", gw.handleProductsRoot)
	mux.HandleFunc("POST /api/v1/products", gw.handleProductsRoot)
	mux.HandleFunc("GET /api/v1/products/{id}", gw.handleProductRoute)
	mux.HandleFunc("PATCH /api/v1/products/{id}", gw.handleProductRoute)

	mux.HandleFunc("GET /api/v1/orders", gw.proxy(gw.orderURL, "/orders", true, ""))
	mux.HandleFunc("POST /api/v1/orders", gw.proxy(gw.orderURL, "/orders", true, ""))
	mux.HandleFunc("GET /api/v1/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		g.proxy(gw.orderURL, "/orders/"+r.PathValue("id"), true, "")(w, r)
	})

	mux.HandleFunc("GET /api/v1/payments", gw.proxy(gw.paymentURL, "/payments", true, ""))
	mux.HandleFunc("POST /api/v1/payments", gw.proxy(gw.paymentURL, "/payments", true, ""))
	mux.HandleFunc("GET /api/v1/payments/order/{orderId}", func(w http.ResponseWriter, r *http.Request) {
		g.proxy(gw.paymentURL, "/payments/order/"+r.PathValue("orderId"), true, "")(w, r)
	})

	mux.HandleFunc("GET /api/v1/inventory", gw.proxy(gw.inventoryURL, "/inventory", true, ""))
	mux.HandleFunc("POST /api/v1/inventory/{productId}/adjust", func(w http.ResponseWriter, r *http.Request) {
		g.proxy(gw.inventoryURL, "/inventory/"+r.PathValue("productId")+"/adjust", true, "admin")(w, r)
	})

	mux.HandleFunc("GET /api/v1/notifications", gw.proxy(gw.notificationURL, "/notifications", true, ""))
	mux.HandleFunc("GET /api/v1/audit", gw.proxy(gw.auditURL, "/audit", true, "admin"))
	mux.HandleFunc("PUT /api/v1/audit/{id}", gw.proxy(gw.auditURL, "/audit/"+rPathPlaceholder, true, "admin"))
	mux.HandleFunc("DELETE /api/v1/audit/{id}", gw.proxy(gw.auditURL, "/audit/"+rPathPlaceholder, true, "admin"))

	handler := middleware.CORS(middleware.Timeout(10*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8080"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("api-gateway berjalan", "port", getEnv("PORT", "8080"))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server berhenti", "error", err)
		os.Exit(1)
	}
}

const rPathPlaceholder = "immutable"

func getEnv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
