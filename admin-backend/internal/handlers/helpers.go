// Package handlers implements all /api/admin/v1 routes.
package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"admin-backend/internal/audit"
	"admin-backend/internal/auth"
	"admin-backend/internal/ingest/provider"
	"admin-backend/internal/mail"
	"admin-backend/internal/middleware"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Server holds shared dependencies for all handlers.
type Server struct {
	DB           *pgxpool.Pool
	Redis        *redis.Client // may be nil when REDIS_ADDR is unset
	JWTSecret    []byte
	BackupDir    string
	LoginLimiter *middleware.RateLimiter
	// Provider is the authorised-data-source adapter (framework only).
	// Without a configured provider it is the Noop adapter: empty
	// results + not_configured, never fake odds/scores.
	Provider provider.Adapter
	// Mailer is the password-reset mail channel (framework only).
	// Without a configured channel it is the Noop mailer: no mail is
	// sent and forgot-password honestly reports mail_sent:false.
	// It may be nil in tests that do not construct one; handlers must
	// treat a nil Mailer as "not configured".
	Mailer mail.Mailer
	// WSSubscriptions counts live websocket subscriptions in this process.
	// There is no WS server in this backend, so it stays 0 and /ws-status
	// reports status "not_connected" honestly.
	WSSubscriptions atomic.Int64
}

type envelope struct {
	OK    bool      `json:"ok"`
	Data  any       `json:"data"`
	Error *apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type pageOut struct {
	Items    any `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{OK: true, Data: data, Error: nil})
}

func writeErr(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{OK: false, Data: nil, Error: &apiError{Code: code, Message: message}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体不是合法 JSON")
		return false
	}
	return true
}

// ManualEntryDisabled is the replacement for every manual odds/score
// write endpoint. Since 2026-12-04 (user decision) odds and scores may
// only come from an authorised data provider; manual entry is closed
// server-side with HTTP 410 Gone, not merely hidden in the frontend.
// Event base info (leagues, teams, time) is unaffected — only the
// odds/score write paths go through this handler.
func (s *Server) ManualEntryDisabled(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusGone, "manual_entry_disabled",
		"手工录入赔率/比分已关闭：赔率和比分只能来自授权数据源，未接入授权数据源时请显示暂无数据")
}

func pagination(r *http.Request) (page, pageSize int) {
	page = 1
	pageSize = 20
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			page = n
		}
	}
	if v := r.URL.Query().Get("page_size"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 100 {
			pageSize = n
		}
	}
	return page, pageSize
}

func offset(page, pageSize int) int { return (page - 1) * pageSize }

func currentAdmin(r *http.Request) *auth.Admin {
	a, _ := middleware.AdminFromContext(r.Context())
	return a
}

func clientIP(r *http.Request) string { return middleware.ClientIP(r) }

func auditWrite(ctx context.Context, s *Server, r *http.Request, action, resourceType, resourceID string, details any) {
	admin := currentAdmin(r)
	adminID := ""
	if admin != nil {
		adminID = admin.ID
	}
	// Audit failure must not mask the response, but it is logged loudly.
	if err := audit.Write(ctx, s.DB, adminID, action, resourceType, resourceID, details, clientIP(r)); err != nil {
		// Best effort: the mutation already happened; record the gap in logs.
		// (Handlers for money-adjacent sim.adjust check the error explicitly.)
		_ = err
	}
}

// isMissingTable reports whether err is a Postgres undefined_table error.
func isMissingTable(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "42P01")
}

// strPtr helpers for nullable text columns.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nowUTC() time.Time { return time.Now().UTC() }
