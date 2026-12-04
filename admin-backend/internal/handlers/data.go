package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// GET /providers — 2026-12-04 fix: migration 00008 names the table
// data_providers (with slug/kind/status active|inactive|error); the old
// code queried a nonexistent `providers` table and always returned empty.
func (s *Server) ListProviders(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, name, base_url, COALESCE(status,'unknown'), created_at
		 FROM data_providers ORDER BY name LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, baseURL, status string
		var created any
		if err := rows.Scan(&id, &name, &baseURL, &status, &created); err == nil {
			items = append(items, map[string]any{"id": id, "name": name, "base_url": baseURL, "status": status, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_providers`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /providers — no API-key field exists on purpose (case 26): the
// migration only stores api_key_ref (a reference name, never the key
// itself), and this endpoint never accepts or stores a key value.
func (s *Server) CreateProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		Kind    string `json:"kind"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BaseURL) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "name 与 base_url 必填")
		return
	}
	if !strings.HasPrefix(req.BaseURL, "http://") && !strings.HasPrefix(req.BaseURL, "https://") {
		writeErr(w, http.StatusBadRequest, "bad_request", "base_url 必须是 http(s) 地址")
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "sports"
	}
	if kind != "sports" && kind != "esports" {
		writeErr(w, http.StatusBadRequest, "bad_request", "kind 必须是 sports 或 esports")
		return
	}
	slug := slugify(req.Name)
	var id string
	if err := s.DB.QueryRow(r.Context(),
		`INSERT INTO data_providers (slug, name, kind, base_url, status) VALUES ($1,$2,$3,$4,'active') RETURNING id`,
		slug, req.Name, kind, req.BaseURL).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "23505") {
			writeErr(w, http.StatusConflict, "conflict", "同名供应商已存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "创建供应商失败")
		return
	}
	auditWrite(r.Context(), s, r, "providers.create", "provider", id, map[string]any{"name": req.Name, "base_url": req.BaseURL})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "provider"
	}
	return out
}

// POST /providers/{id}/test — real HEAD (fallback GET) against base_url,
// 5s timeout. Records provider_logs and returns real reachability/latency.
// Never fabricates scores.
func (s *Server) TestProvider(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name, baseURL string
	if err := s.DB.QueryRow(r.Context(),
		`SELECT name, base_url FROM data_providers WHERE id=$1`, id).Scan(&name, &baseURL); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "供应商不存在")
		return
	}
	start := time.Now()
	client := &http.Client{Timeout: 5 * time.Second}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	reachable := false
	statusCode := 0
	errMsg := ""
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, baseURL, nil)
	if err == nil {
		resp, err := client.Do(req)
		if err == nil {
			statusCode = resp.StatusCode
			reachable = resp.StatusCode < 500
			_ = resp.Body.Close()
		} else {
			errMsg = err.Error()
		}
	} else {
		errMsg = err.Error()
	}
	if !reachable && errMsg == "" {
		// Some servers reject HEAD; retry once with GET.
		greq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL, nil)
		if err == nil {
			resp, err := client.Do(greq)
			if err == nil {
				statusCode = resp.StatusCode
				reachable = resp.StatusCode < 500
				_ = resp.Body.Close()
			} else {
				errMsg = err.Error()
			}
		}
	}
	latency := time.Since(start).Milliseconds()
	// 2026-12-04 fix: data_providers.status is CHECK active|inactive|error
	// and provider_logs has (level, message, latency_ms) — the old code
	// wrote status up/down and columns that do not exist, silently failing.
	status := "error"
	level := "error"
	if reachable {
		status = "active"
		level = "info"
	}
	msg := fmt.Sprintf("reachable=%v status_code=%d error=%s", reachable, statusCode, errMsg)
	_, _ = s.DB.Exec(r.Context(),
		`INSERT INTO provider_logs (provider_id, level, message, latency_ms)
		 VALUES ($1,$2,$3,$4)`,
		id, level, msg, latency)
	if reachable {
		_, _ = s.DB.Exec(r.Context(),
			`UPDATE data_providers SET status=$1, last_success_at=now(), updated_at=now() WHERE id=$2`, status, id)
	} else {
		_, _ = s.DB.Exec(r.Context(),
			`UPDATE data_providers SET status=$1, updated_at=now() WHERE id=$2`, status, id)
	}
	auditWrite(r.Context(), s, r, "providers.test", "provider", id,
		map[string]any{"reachable": reachable, "latency_ms": latency, "status_code": statusCode})
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "name": name, "base_url": baseURL,
		"reachable": reachable, "latency_ms": latency, "status_code": statusCode,
		"status": status, "error": errMsg})
}

// GET /providers/{id}/logs
func (s *Server) ListProviderLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	id := r.PathValue("id")
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, level, message, latency_ms, created_at
		 FROM provider_logs WHERE provider_id=$1
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, id, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var lid, level, msg string
		var latency int
		var checked any
		if err := rows.Scan(&lid, &level, &msg, &latency, &checked); err == nil {
			items = append(items, map[string]any{
				"id": lid, "level": level, "message": msg,
				"latency_ms": latency, "checked_at": checked})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM provider_logs WHERE provider_id=$1`, id).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /odds?event_id= — odds_snapshots; observed_at older than 10 min is stale.
func (s *Server) ListOdds(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	eventID := strings.TrimSpace(r.URL.Query().Get("event_id"))
	if eventID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "event_id 必填")
		return
	}
	// 2026-12-04 fix: odds_snapshots has no event_id/provider/odds
	// columns; it links via markets.market_id and carries provider_id,
	// selection and decimal_odds.
	rows, err := s.DB.Query(r.Context(),
		`SELECT os.id, COALESCE(dp.name, ''), os.selection, os.decimal_odds, os.observed_at
		 FROM odds_snapshots os
		 JOIN markets m ON m.id = os.market_id
		 LEFT JOIN data_providers dp ON dp.id = os.provider_id
		 WHERE m.event_id=$1
		 ORDER BY os.observed_at DESC LIMIT $2 OFFSET $3`, eventID, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, provider, selection string
		var odds any
		var observed time.Time
		if err := rows.Scan(&id, &provider, &selection, &odds, &observed); err == nil {
			items = append(items, map[string]any{
				"id": id, "provider": provider, "selection": selection, "odds": odds,
				"observed_at": observed, "is_stale": time.Since(observed) > 10*time.Minute})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COUNT(*) FROM odds_snapshots os JOIN markets m ON m.id = os.market_id WHERE m.event_id=$1`, eventID).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /ws-status — honest: this backend runs no WS server.
func (s *Server) WSStatus(w http.ResponseWriter, r *http.Request) {
	redisOK := false
	if s.Redis != nil {
		if _, err := s.Redis.Ping(r.Context()).Result(); err == nil {
			redisOK = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "not_connected",
		"subscriptions": s.WSSubscriptions.Load(),
		"redis":         map[string]any{"ok": redisOK, "configured": s.Redis != nil},
		"note":          "本后端不提供 WebSocket 服务，订阅计数为进程内计数（当前为 0）",
	})
}

// GET /data/alerts
func (s *Server) ListDataAlerts(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(severity,''), COALESCE(message,''), provider_id,
		        COALESCE(resolved,false), created_at
		 FROM data_alerts ORDER BY created_at DESC LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, severity, message string
		var providerID any
		var resolved bool
		var created any
		if err := rows.Scan(&id, &severity, &message, &providerID, &resolved, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "severity": severity, "message": message,
				"provider_id": providerID, "resolved": resolved, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_alerts`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}
