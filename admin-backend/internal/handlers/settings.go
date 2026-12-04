package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// GET /settings — returns all key/value settings as an object.
func (s *Server) GetSettings(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `SELECT key, value FROM system_settings ORDER BY key`)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var k string
		var v any
		if err := rows.Scan(&k, &v); err == nil {
			out[k] = v
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// PATCH /settings — upserts the supplied keys. Values are stored as JSONB
// when possible, otherwise as text.
func (s *Server) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req map[string]any
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "没有要更新的配置")
		return
	}
	for k, v := range req {
		// Store the JSON encoding of the value; reading returns it verbatim.
		b, _ := json.Marshal(v)
		if _, err := s.DB.Exec(r.Context(),
			`INSERT INTO system_settings (key, value, updated_at) VALUES ($1, $2::jsonb, now())
			 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`,
			k, string(b)); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "更新配置失败")
			return
		}
	}
	auditWrite(r.Context(), s, r, "settings.update", "settings", "", req)
	writeJSON(w, http.StatusOK, map[string]any{"updated": len(req)})
}

// GET /settings/logs — audit trail for settings changes.
func (s *Server) ListSettingsLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id::text, admin_id::text, action, details, COALESCE(host(ip_address),''), created_at
		 FROM admin_audit_logs WHERE action LIKE 'settings.%'
		 ORDER BY created_at DESC LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, action, ip string
		var adminID, details, created any
		if err := rows.Scan(&id, &adminID, &action, &details, &ip, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "admin_id": adminID, "action": action,
				"details": details, "ip_address": ip, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COUNT(*) FROM admin_audit_logs WHERE action LIKE 'settings.%'`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /settings/backup — runs pg_dump only if the binary exists in the
// container; otherwise returns 501 honestly instead of faking success.
func (s *Server) Backup(w http.ResponseWriter, r *http.Request) {
	pgDump, err := exec.LookPath("pg_dump")
	if err != nil {
		auditWrite(r.Context(), s, r, "settings.backup.unavailable", "settings", "",
			map[string]any{"reason": "pg_dump not found in container"})
		writeErr(w, http.StatusNotImplemented, "backup_unavailable",
			"容器内未安装 pg_dump，无法执行备份（未生成任何备份文件）")
		return
	}
	if err := os.MkdirAll(s.BackupDir, 0o750); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建备份目录失败")
		return
	}
	name := "backup-" + time.Now().Format("20060102-150405") + ".sql"
	path := filepath.Join(s.BackupDir, name)
	cmd := exec.CommandContext(r.Context(), pgDump, os.Getenv("DATABASE_URL"), "-f", path)
	// pg_dump accepts a connection string as its dbname argument.
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		writeErr(w, http.StatusInternalServerError, "internal",
			"pg_dump 执行失败："+strings.TrimSpace(string(out)))
		return
	}
	auditWrite(r.Context(), s, r, "settings.backup", "settings", "", map[string]any{"file": name})
	writeJSON(w, http.StatusOK, map[string]any{"file": name, "path": path})
}

// GET /healthz — liveness, no auth.
func (s *Server) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// GET /readyz — readiness: DB (and Redis if configured) must respond.
func (s *Server) Readyz(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.Ping(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "not_ready", "数据库不可用")
		return
	}
	if s.Redis != nil {
		if _, err := s.Redis.Ping(r.Context()).Result(); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "not_ready", "Redis 不可用")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}
