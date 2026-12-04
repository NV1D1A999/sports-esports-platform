package handlers

import (
	"net/http"
	"strings"
)

// GET /users?q=&phone=&email=&id=
func (s *Server) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	phone := strings.TrimSpace(r.URL.Query().Get("phone"))
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))

	// Build with explicit positional placeholders.
	where := "WHERE 1=1"
	args := []any{}
	if id != "" {
		args = append(args, id)
		where += " AND id = $" + itoa(len(args))
	}
	if q != "" {
		args = append(args, "%"+q+"%")
		n := itoa(len(args))
		where += " AND (COALESCE(nickname,'') ILIKE $" + n +
			" OR COALESCE(email,'') ILIKE $" + n +
			" OR COALESCE(phone,'') ILIKE $" + n + ")"
	}
	if phone != "" {
		args = append(args, "%"+phone+"%")
		where += " AND COALESCE(phone,'') ILIKE $" + itoa(len(args))
	}
	if email != "" {
		args = append(args, "%"+email+"%")
		where += " AND COALESCE(email,'') ILIKE $" + itoa(len(args))
	}

	var total int
	if err := s.DB.QueryRow(r.Context(),
		`SELECT COUNT(*) FROM users `+where, args...).Scan(&total); err != nil {
		// Table missing etc: return an empty list, never fabricated users.
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(nickname,''), COALESCE(email,''), COALESCE(phone,''),
		        COALESCE(disabled,false), created_at
		 FROM users `+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2),
		limitArgs...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, nickname, email, phone string
		var disabled bool
		var createdAt any
		if err := rows.Scan(&id, &nickname, &email, &phone, &disabled, &createdAt); err == nil {
			items = append(items, map[string]any{
				"id": id, "nickname": nickname, "email": email, "phone": phone,
				"disabled": disabled, "created_at": createdAt})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /users/{id}
func (s *Server) GetUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var nickname, email, phone string
	var disabled bool
	var createdAt any
	err := s.DB.QueryRow(r.Context(),
		`SELECT COALESCE(nickname,''), COALESCE(email,''), COALESCE(phone,''),
		        COALESCE(disabled,false), created_at FROM users WHERE id=$1`, id).
		Scan(&nickname, &email, &phone, &disabled, &createdAt)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "用户不存在")
		return
	}
	// Virtual balance, if the wallet table exists.
	var balance *int64
	var b int64
	if err := s.DB.QueryRow(r.Context(),
		`SELECT balance_points FROM virtual_wallets WHERE user_id=$1`, id).Scan(&b); err == nil {
		balance = &b
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "nickname": nickname, "email": email, "phone": phone,
		"disabled": disabled, "created_at": createdAt, "virtual_balance_points": balance})
}

// GET /users/{id}/sessions
func (s *Server) ListUserSessions(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	id := r.PathValue("id")
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(host(ip_address),''), COALESCE(user_agent,''),
		        created_at, COALESCE(last_seen_at, created_at), expires_at
		 FROM user_sessions WHERE user_id=$1
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		id, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var sid, ip, ua string
		var created, lastSeen, expires any
		if err := rows.Scan(&sid, &ip, &ua, &created, &lastSeen, &expires); err == nil {
			items = append(items, map[string]any{
				"id": sid, "ip_address": ip, "user_agent": ua,
				"created_at": created, "last_seen_at": lastSeen, "expires_at": expires})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COUNT(*) FROM user_sessions WHERE user_id=$1`, id).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (s *Server) setUserDisabled(w http.ResponseWriter, r *http.Request, disabled bool) {
	id := r.PathValue("id")
	// Keep the boolean `disabled` column and the `status` enum in sync:
	// disabled=true -> status 'disabled'; disabled=false -> 'active'.
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE users SET disabled=$1,
		 status = CASE WHEN $1 THEN 'disabled' ELSE 'active' END,
		 updated_at=now() WHERE id=$2`, disabled, id)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "用户不存在")
		return
	}
	action := "users.enable"
	if disabled {
		action = "users.disable"
	}
	auditWrite(r.Context(), s, r, action, "user", id, map[string]any{"disabled": disabled})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "disabled": disabled})
}

// POST /users/{id}/disable
func (s *Server) DisableUser(w http.ResponseWriter, r *http.Request) { s.setUserDisabled(w, r, true) }

// POST /users/{id}/enable
func (s *Server) EnableUser(w http.ResponseWriter, r *http.Request) { s.setUserDisabled(w, r, false) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
