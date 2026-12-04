// Package middleware provides CORS, security headers, in-memory token-bucket
// rate limiting, request logging (never logs passwords or secrets) and
// server-side RBAC permission checks.
package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"admin-backend/internal/auth"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type ctxKey string

const AdminCtxKey ctxKey = "admin"
const UserCtxKey ctxKey = "user"

// RolePermissions is the fallback permission map, kept in sync with the
// migration seed. The DB table admin_role_permissions is authoritative when
// present; this map is only used if that table cannot be read.
var RolePermissions = map[string][]string{
	// Kept in sync with migrations/00008_admin.sql seed and docs/PERMISSIONS.md.
	// (2026-12-04 fix: the old map gave event_admin users.view, data_admin
	// no events.view, support_admin no refunds.view, finance_auditor no
	// users.view/data.view — all diverging from the seeded matrix.)
	"super_admin": {"dashboard.view", "users.view", "users.manage", "events.view", "events.manage",
		"data.view", "data.manage", "sim.view", "sim.adjust", "tickets.view", "tickets.manage",
		"admins.view", "admins.manage", "settings.view", "settings.manage", "audit.view",
		"refunds.view", "refunds.review"},
	"event_admin":     {"dashboard.view", "events.view", "events.manage", "data.view"},
	"data_admin":      {"dashboard.view", "data.view", "data.manage", "events.view"},
	"support_admin":   {"dashboard.view", "users.view", "tickets.view", "tickets.manage", "refunds.view"},
	"finance_auditor": {"dashboard.view", "sim.view", "refunds.view", "refunds.review", "audit.view", "users.view", "data.view"},
}

func hasPermissionFallback(role, perm string) bool {
	for _, p := range RolePermissions[role] {
		if p == perm {
			return true
		}
	}
	return false
}

// HasPermission checks admin_role_permissions in the DB; on any DB error it
// falls back to the built-in role map above. super_admin always passes.
func HasPermission(ctx context.Context, pool *pgxpool.Pool, role, perm string) bool {
	if role == "super_admin" {
		return true
	}
	if pool != nil {
		var n int
		// 2026-12-04 fix: admin_role_permissions has role_id/permission_id
		// UUID columns, not role/permission text columns; the old query
		// always errored and silently fell back to the built-in map.
		err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM admin_role_permissions arp
			 JOIN admin_roles r ON r.id = arp.role_id
			 JOIN admin_permissions p ON p.id = arp.permission_id
			 WHERE r.name=$1 AND p.name=$2`,
			role, perm).Scan(&n)
		if err == nil {
			return n > 0
		}
		// Table missing / DB error: fall through to the built-in map.
	}
	return hasPermissionFallback(role, perm)
}

// AdminFromContext returns the authenticated admin, if any.
func AdminFromContext(ctx context.Context) (*auth.Admin, bool) {
	a, ok := ctx.Value(AdminCtxKey).(*auth.Admin)
	return a, ok
}

// CORS allows only the configured origins (admin-web + user-web).
// No origin configured means no cross-origin access (same-origin /
// server-to-server only). Accepts one or more origins.
func CORS(allowedOrigins ...string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range allowedOrigins {
		o = strings.TrimSpace(o)
		if o != "" {
			allowed[o] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Vary", "Origin")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders sets a conservative set of response headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// RequestLogger logs method, path, status and duration only.
// It never logs request bodies, passwords, tokens or secrets.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rw.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// ---- Token-bucket rate limiter (in-memory, per key) ----

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

type RateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	rate       float64 // tokens per second
	burst      float64
	cleanEvery time.Duration
	lastClean  time.Time
}

func NewRateLimiter(ratePerMin, burst int) *RateLimiter {
	return &RateLimiter{
		buckets:    map[string]*bucket{},
		rate:       float64(ratePerMin) / 60.0,
		burst:      float64(burst),
		cleanEvery: 5 * time.Minute,
		lastClean:  time.Now(),
	}
}

func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastClean) > l.cleanEvery {
		for k, b := range l.buckets {
			if now.Sub(b.lastRefill) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastClean = now
	}
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, lastRefill: now}
		l.buckets[key] = b
	}
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.lastRefill = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Limit wraps a handler with per-IP rate limiting.
func (l *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if !l.Allow(ip) {
			writeJSONError(w, http.StatusTooManyRequests, "rate_limited", "请求过于频繁，请稍后再试")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	// Only trust X-Forwarded-For when behind a known proxy setup; here we
	// take the first entry if present, else RemoteAddr. It is used solely
	// for rate limiting and audit metadata, never for authorization.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.Index(xff, ","); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	ip := r.RemoteAddr
	if i := strings.LastIndex(ip, ":"); i >= 0 {
		return ip[:i]
	}
	return ip
}

// ClientIP is the exported accessor for handlers (audit logging).
func ClientIP(r *http.Request) string { return clientIP(r) }

// Auth verifies the Bearer access token and loads the admin's current
// role / disabled state from the DB. A disabled admin is rejected.
// rdb may be nil (Redis unconfigured); when present, access tokens
// blacklisted at logout are rejected even before their 15-minute expiry.
func Auth(secret []byte, pool *pgxpool.Pool, rdb *redis.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			claims, err := auth.ParseAccessToken(secret, strings.TrimPrefix(h, "Bearer "))
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			if rdb != nil && claims.JTI != "" {
				if n, err := rdb.Exists(r.Context(), "admin:access:revoked:"+claims.JTI).Result(); err == nil && n > 0 {
					writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
					return
				}
			}
			// Re-check the DB so a disabled admin / role change takes effect
			// without waiting for token expiry.
			var role string
			var disabled bool
			var totpEnabled bool
			err = pool.QueryRow(r.Context(),
				`SELECT role, COALESCE(disabled,false), COALESCE(totp_enabled,false)
				 FROM admin_users WHERE id=$1`, claims.ID).Scan(&role, &disabled, &totpEnabled)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			if disabled {
				writeJSONError(w, http.StatusForbidden, "forbidden", "账号已被禁用")
				return
			}
			admin := &auth.Admin{ID: claims.ID, Email: claims.Email, Role: role, TOTPEnabled: totpEnabled}
			ctx := context.WithValue(r.Context(), AdminCtxKey, admin)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserFromContext returns the authenticated public user, if any.
func UserFromContext(ctx context.Context) (*auth.User, bool) {
	u, ok := ctx.Value(UserCtxKey).(*auth.User)
	return u, ok
}

// UserAuth verifies a Bearer *user* access token (kind=user) and loads the
// user's current disabled state from the users table. Admin tokens are
// rejected here (ParseUserAccessToken requires kind=user). A disabled or
// suspended user is rejected. rdb may be nil; when present, access tokens
// blacklisted at logout are rejected even before expiry.
func UserAuth(secret []byte, pool *pgxpool.Pool, rdb *redis.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			raw := strings.TrimPrefix(h, "Bearer ")
			claims, err := auth.ParseUserAccessToken(secret, raw)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			if rdb != nil && claims.JTI != "" {
				if n, err := rdb.Exists(r.Context(), "user:access:revoked:"+claims.JTI).Result(); err == nil && n > 0 {
					writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
					return
				}
			}
			var status string
			var disabled bool
			err = pool.QueryRow(r.Context(),
				`SELECT COALESCE(status,'active'), COALESCE(disabled,false)
				 FROM users WHERE id=$1`, claims.ID).Scan(&status, &disabled)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			if disabled || status != "active" {
				writeJSONError(w, http.StatusForbidden, "forbidden", "账号已被禁用")
				return
			}
			// Note: user_sessions stores the *refresh* token hash, so the
			// access token cannot address a session row here; last_seen_at
			// is stamped at login / refresh instead (see public_auth.go).
			ctx := context.WithValue(r.Context(), UserCtxKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePermission enforces one RBAC permission server-side on every
// protected route. The frontend is never trusted for authorization.
func RequirePermission(pool *pgxpool.Pool, perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			admin, ok := AdminFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
				return
			}
			if !HasPermission(r.Context(), pool, admin.Role, perm) {
				writeJSONError(w, http.StatusForbidden, "forbidden", "无权访问该功能")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// writeJSONError is a small local copy so middleware does not import handlers
// (handlers import middleware; this avoids an import cycle).
func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"ok":false,"data":null,"error":{"code":"` + code + `","message":"` + escapeJSON(message) + `"}}`))
}

func escapeJSON(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}
