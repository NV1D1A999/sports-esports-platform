package handlers

// Admin tickets (/api/admin/v1/tickets) — 管理员工单。
//
// RBAC（路由层 chain，复用现有权限，不另设旁路）：
//   - 列表/详情需 tickets.view；回复/改状态需 tickets.manage。
//   - tickets.manage 只有 support_admin 与 super_admin 持有
//     （见 migrations/00008 种子与 docs/PERMISSIONS.md），
//     event_admin / data_admin / finance_auditor 调回复或改状态
//     一律 403。
// 回复落库到 ticket_replies（author_kind='admin'，记 admin_id）；
// 回复时若工单还是 open，自动转 in_progress（处理中），并与回复
// 一起记一条 admin_audit_logs（tickets.reply，含操作人 admin_id
// 与改后状态）；改状态单独记 tickets.status。两处都不改
// customer_tickets 的旧列含义，只读 body/contact 等 00011 新增列。

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// GET /tickets — 列表：标题/内容/联系方式/用户邮箱/状态（中文标签）齐全。
func (s *Server) ListTickets(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if statusFilter != "" {
		if st, ok := parseTicketStatus(statusFilter); ok {
			where = "WHERE t.status=$3"
			args = append(args, st)
		}
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT t.id, t.user_id::text, COALESCE(u.email,''), COALESCE(t.title,''),
		        COALESCE(t.category,''), COALESCE(t.body,''), COALESCE(t.contact,''),
		        COALESCE(t.status,''), t.created_at, t.updated_at,
		        (SELECT COUNT(*) FROM ticket_replies tr WHERE tr.ticket_id=t.id)
		 FROM customer_tickets t
		 LEFT JOIN users u ON u.id = t.user_id `+where+`
		 ORDER BY t.created_at DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, uid, email, title, category, body, contact, status string
		var created, updated time.Time
		var replyCount int
		if err := rows.Scan(&id, &uid, &email, &title, &category, &body, &contact,
			&status, &created, &updated, &replyCount); err == nil {
			m := ticketToMap(id, uid, email, title, category, body, contact, status, created, updated, []ticketReplyOut{})
			m["reply_count"] = replyCount
			items = append(items, m)
		}
	}
	var total int
	if len(args) == 3 {
		_ = s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM customer_tickets WHERE status=$1`, args[2]).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM customer_tickets`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /tickets/{id} — 工单详情 + 全部回复。
func (s *Server) GetTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var uid, email, title, category, body, contact, status string
	var created, updated time.Time
	err := s.DB.QueryRow(r.Context(),
		`SELECT t.user_id::text, COALESCE(u.email,''), COALESCE(t.title,''),
		        COALESCE(t.category,''), COALESCE(t.body,''), COALESCE(t.contact,''),
		        COALESCE(t.status,''), t.created_at, t.updated_at
		 FROM customer_tickets t
		 LEFT JOIN users u ON u.id = t.user_id
		 WHERE t.id=$1`, id).
		Scan(&uid, &email, &title, &category, &body, &contact, &status, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	writeJSON(w, http.StatusOK, ticketToMap(
		id, uid, email, title, category, body, contact, status,
		created, updated, s.ticketReplies(r, id)))
}

// POST /tickets/{id}/reply — 管理员回复。接受 body 或 content 任一字段。
// 回复落库后，若工单还是 open 则自动转 in_progress；审计记操作人。
func (s *Server) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Body    string `json:"body"`
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Body)
	if text == "" {
		text = strings.TrimSpace(req.Content)
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "回复内容必填")
		return
	}
	admin := currentAdmin(r)
	adminID := ""
	if admin != nil {
		adminID = admin.ID
	}
	var replyID string
	err := s.DB.QueryRow(r.Context(),
		`INSERT INTO ticket_replies (ticket_id, admin_id, author_kind, content) VALUES ($1,$2,'admin',$3) RETURNING id`,
		id, nullIfEmpty(adminID), text).Scan(&replyID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	// open 的工单被回复后进入处理中；已是处理中/已回复/已关闭的不动。
	var statusAfter string
	err = s.DB.QueryRow(r.Context(),
		`UPDATE customer_tickets
		 SET status = CASE WHEN status='open' THEN 'in_progress' ELSE status END,
		     updated_at=now()
		 WHERE id=$1 RETURNING status`, id).Scan(&statusAfter)
	if err != nil {
		statusAfter = ""
	}
	auditWrite(r.Context(), s, r, "tickets.reply", "ticket", id,
		map[string]any{"reply_id": replyID, "status": statusAfter, "status_label": ticketStatusLabel(statusAfter)})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": replyID, "status": statusAfter, "status_label": ticketStatusLabel(statusAfter),
	})
}

// PATCH /tickets/{id}/status — 改状态。接受英文状态或中文标签。
func (s *Server) UpdateTicketStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var raw map[string]json.RawMessage
	if !decodeJSON(w, r, &raw) {
		return
	}
	var status string
	if v, ok := raw["status"]; ok {
		_ = json.Unmarshal(v, &status)
	}
	parsed, ok := parseTicketStatus(status)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "status 非法（open/in_progress/resolved/closed 或 待处理/处理中/已回复/已关闭）")
		return
	}
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE customer_tickets SET status=$1, updated_at=now() WHERE id=$2`, parsed, id)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	auditWrite(r.Context(), s, r, "tickets.status", "ticket", id,
		map[string]any{"status": parsed, "status_label": ticketStatusLabel(parsed)})
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "status": parsed, "status_label": ticketStatusLabel(parsed),
	})
}
