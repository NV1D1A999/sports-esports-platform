package handlers

import (
	"net/http"
	"strings"

	"admin-backend/internal/auth"
)

// GET /admins
func (s *Server) ListAdmins(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, email, role, COALESCE(disabled,false), COALESCE(totp_enabled,false), created_at
		 FROM admin_users ORDER BY created_at DESC LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, email, role string
		var disabled, totp bool
		var created any
		if err := rows.Scan(&id, &email, &role, &disabled, &totp, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "email": email, "role": role,
				"disabled": disabled, "totp_enabled": totp, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM admin_users`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /admins {email,password,role} — password >= 8 chars, Argon2id.
func (s *Server) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || !strings.Contains(email, "@") {
		writeErr(w, http.StatusBadRequest, "bad_request", "email 非法")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "weak_password", "密码至少 8 位")
		return
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = "support_admin"
	}
	validRoles := map[string]bool{
		"super_admin": true, "event_admin": true, "data_admin": true,
		"support_admin": true, "finance_auditor": true,
	}
	if !validRoles[role] {
		writeErr(w, http.StatusBadRequest, "bad_request", "role 非法")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建管理员失败")
		return
	}
	var id string
	err = s.DB.QueryRow(r.Context(),
		`INSERT INTO admin_users (email, password_hash, role) VALUES ($1,$2,$3) RETURNING id`,
		email, hash, role).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "23505") {
			writeErr(w, http.StatusConflict, "conflict", "该邮箱已存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "创建管理员失败")
		return
	}
	auditWrite(r.Context(), s, r, "admins.create", "admin_user", id, map[string]any{"email": email, "role": role})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "email": email, "role": role})
}

// PATCH /admins/{id}/disable — toggles disabled via {"disabled": true/false}.
func (s *Server) DisableAdmin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Disabled *bool `json:"disabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	disabled := true
	if req.Disabled != nil {
		disabled = *req.Disabled
	}
	admin := currentAdmin(r)
	if admin != nil && admin.ID == id {
		writeErr(w, http.StatusBadRequest, "bad_request", "不能禁用自己的账号")
		return
	}
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE admin_users SET disabled=$1, updated_at=now() WHERE id=$2`, disabled, id)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	// Revoke live sessions of a disabled admin immediately.
	if disabled {
		_, _ = s.DB.Exec(r.Context(),
			`UPDATE admin_sessions SET revoked_at=now() WHERE admin_id=$1 AND revoked_at IS NULL`, id)
	}
	auditWrite(r.Context(), s, r, "admins.disable", "admin_user", id, map[string]any{"disabled": disabled})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "disabled": disabled})
}

// POST /admins/{id}/roles {role}
func (s *Server) SetAdminRole(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Role string `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	role := strings.TrimSpace(req.Role)
	validRoles := map[string]bool{
		"super_admin": true, "event_admin": true, "data_admin": true,
		"support_admin": true, "finance_auditor": true,
	}
	if !validRoles[role] {
		writeErr(w, http.StatusBadRequest, "bad_request", "role 非法")
		return
	}
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE admin_users SET role=$1, updated_at=now() WHERE id=$2`, role, id)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	auditWrite(r.Context(), s, r, "admins.role", "admin_user", id, map[string]any{"role": role})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "role": role})
}

// GET /admins/{id}/logins
func (s *Server) ListAdminLogins(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	id := r.PathValue("id")
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(email,''), success, COALESCE(host(ip_address),''), created_at
		 FROM admin_login_logs WHERE admin_id=$1 OR email=(SELECT email FROM admin_users WHERE id=$1)
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, id, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var lid, email, ip string
		var success bool
		var created any
		if err := rows.Scan(&lid, &email, &success, &ip, &created); err == nil {
			items = append(items, map[string]any{
				"id": lid, "email": email, "success": success, "ip_address": ip, "created_at": created})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: len(items), Page: page, PageSize: pageSize})
}

// GET /audit-logs — read-only. There is deliberately no DELETE/UPDATE route.
func (s *Server) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	adminID := strings.TrimSpace(r.URL.Query().Get("admin_id"))
	action := strings.TrimSpace(r.URL.Query().Get("action"))
	where := "WHERE 1=1"
	args := []any{}
	if adminID != "" {
		args = append(args, adminID)
		where += " AND admin_id=$" + itoa(len(args))
	}
	if action != "" {
		args = append(args, action)
		where += " AND action=$" + itoa(len(args))
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM admin_audit_logs `+where, args...).Scan(&total); err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
	rows, err := s.DB.Query(r.Context(),
		`SELECT id::text, admin_id::text, action, COALESCE(resource_type,''), COALESCE(resource_id,''),
		        details, COALESCE(host(ip_address),''), created_at
		 FROM admin_audit_logs `+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2),
		limitArgs...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, act, rtype, rid, ip string
		var adminIDVal any
		var details, created any
		if err := rows.Scan(&id, &adminIDVal, &act, &rtype, &rid, &details, &ip, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "admin_id": adminIDVal, "action": act, "resource_type": rtype,
				"resource_id": rid, "details": details, "ip_address": ip, "created_at": created})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}
