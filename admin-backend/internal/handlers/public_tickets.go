package handlers

// User support tickets (/api/v1/me/tickets) — 2026-12-04 工单做真。
//
// 鉴权规则（全程一致，见 docs/SUPPORT-TICKETS.md）：
//   - 只认用户 JWT（kind=user，middleware.UserAuth）；管理员 JWT 调
//     这里一律 401，反之用户 JWT 调 /api/admin/v1 也一律 401。
//   - 未登录创建工单（无 token / token 无效）一律 401，没有游客流程。
//   - 用户只能创建、查看自己的工单：列表强制 WHERE user_id=本人；
//     详情按 id + user_id 查询，别人的工单返回 404（不泄露存在性）。
// 状态沿用 customer_tickets 的 open/in_progress/resolved/closed，
// 对外同时返回中文 status_label：待处理/处理中/已回复/已关闭。
// 回复由管理员在 /api/admin/v1/tickets/{id}/reply 写入 ticket_replies，
// 用户端详情里原样展示管理员回复与状态变化；用户追加回复走
// POST /api/v1/me/tickets/{id}/replies（见本文件末尾 UserReplyTicket），
// 管理端详情用同一 ticketReplies 展示，用户回复也会出现在管理员侧。

import (
	"net/http"
	"strings"
	"time"
)

// ticketStatusLabel 把库内状态映射为中文（与管理端共用同一映射）。
func ticketStatusLabel(status string) string {
	switch status {
	case "open":
		return "待处理"
	case "in_progress":
		return "处理中"
	case "resolved":
		return "已回复"
	case "closed":
		return "已关闭"
	default:
		return status
	}
}

// parseTicketStatus 接受库内英文状态或中文标签，返回库内状态。
func parseTicketStatus(s string) (string, bool) {
	switch strings.TrimSpace(s) {
	case "open", "待处理":
		return "open", true
	case "in_progress", "处理中":
		return "in_progress", true
	case "resolved", "已回复":
		return "resolved", true
	case "closed", "已关闭":
		return "closed", true
	default:
		return "", false
	}
}

type ticketReplyOut struct {
	ID         string    `json:"id"`
	AuthorKind string    `json:"author_kind"`
	AdminID    *string   `json:"admin_id,omitempty"`
	UserID     *string   `json:"user_id,omitempty"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

// ticketReplies lists replies of one ticket, oldest first.
func (s *Server) ticketReplies(r *http.Request, ticketID string) []ticketReplyOut {
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(author_kind,''), admin_id::text, user_id::text,
		        COALESCE(content,''), created_at
		 FROM ticket_replies WHERE ticket_id=$1 ORDER BY created_at ASC`, ticketID)
	if err != nil {
		return []ticketReplyOut{}
	}
	defer rows.Close()
	out := []ticketReplyOut{}
	for rows.Next() {
		var rp ticketReplyOut
		if err := rows.Scan(&rp.ID, &rp.AuthorKind, &rp.AdminID, &rp.UserID, &rp.Content, &rp.CreatedAt); err == nil {
			out = append(out, rp)
		}
	}
	return out
}

// ticketToMap renders one customer_tickets row for both user and admin
// responses. Subject/title and body/content are both emitted so old
// clients that read either key keep working.
func ticketToMap(id, userID, userEmail, title, category, body, contact, status string, created, updated time.Time, replies []ticketReplyOut) map[string]any {
	m := map[string]any{
		"id": id, "title": title, "subject": title,
		"category": category, "body": body, "content": body,
		"status": status, "status_label": ticketStatusLabel(status),
		"created_at": created, "updated_at": updated,
		"replies": replies,
	}
	if userID != "" {
		m["user_id"] = userID
	}
	if userEmail != "" {
		m["user_email"] = userEmail
	}
	if contact != "" {
		m["contact"] = contact
	}
	return m
}

type userCreateTicketReq struct {
	Title    string `json:"title"`
	Content  string `json:"content"`
	Body     string `json:"body"`
	Contact  string `json:"contact"`
	Category string `json:"category"`
}

// POST /api/v1/me/tickets — 创建工单（必须登录，未登录由 UserAuth
// 中间件返回 401，本 handler 不再另设游客分支）。
func (s *Server) UserCreateTicket(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req userCreateTicketReq
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	// content 与 body 二选一（前端发 content，兼容发 body 的调用方）。
	body := strings.TrimSpace(req.Content)
	if body == "" {
		body = strings.TrimSpace(req.Body)
	}
	contact := strings.TrimSpace(req.Contact)
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "feedback"
	}
	if title == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "标题必填")
		return
	}
	if len(title) > 100 {
		writeErr(w, http.StatusBadRequest, "bad_request", "标题最多 100 个字符")
		return
	}
	if body == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "内容必填")
		return
	}
	if len(body) > 2000 {
		writeErr(w, http.StatusBadRequest, "bad_request", "内容最多 2000 个字符")
		return
	}
	if len(contact) > 100 {
		writeErr(w, http.StatusBadRequest, "bad_request", "联系方式最多 100 个字符")
		return
	}
	if category != "feedback" && category != "complaint" && category != "other" {
		writeErr(w, http.StatusBadRequest, "bad_request", "category 必须是 feedback、complaint 或 other")
		return
	}
	var id string
	var created, updated time.Time
	err := s.DB.QueryRow(r.Context(),
		`INSERT INTO customer_tickets (user_id, title, category, body, contact, status)
		 VALUES ($1,$2,$3,$4,$5,'open') RETURNING id, created_at, updated_at`,
		user.ID, title, category, body, nullIfEmpty(contact)).Scan(&id, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建工单失败")
		return
	}
	writeJSON(w, http.StatusCreated, ticketToMap(
		id, user.ID, user.Email, title, category, body, contact, "open",
		created, updated, []ticketReplyOut{}))
}

// GET /api/v1/me/tickets — 我的工单列表（只返回本人的工单）。
func (s *Server) UserListTickets(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	page, pageSize := pagination(r)
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	where := "WHERE t.user_id=$1"
	args := []any{user.ID, pageSize, offset(page, pageSize)}
	if statusFilter != "" {
		if st, ok := parseTicketStatus(statusFilter); ok {
			where += " AND t.status=$4"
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
		 ORDER BY t.created_at DESC LIMIT $2 OFFSET $3`, args...)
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
	if len(args) == 4 {
		_ = s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM customer_tickets WHERE user_id=$1 AND status=$2`, user.ID, args[3]).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM customer_tickets WHERE user_id=$1`, user.ID).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /api/v1/me/tickets/{id} — 我的工单详情（含管理员回复）。
// 不是本人的工单返回 404，不泄露存在性。
func (s *Server) UserGetTicket(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	id := r.PathValue("id")
	var uid, email, title, category, body, contact, status string
	var created, updated time.Time
	err := s.DB.QueryRow(r.Context(),
		`SELECT t.user_id::text, COALESCE(u.email,''), COALESCE(t.title,''),
		        COALESCE(t.category,''), COALESCE(t.body,''), COALESCE(t.contact,''),
		        COALESCE(t.status,''), t.created_at, t.updated_at
		 FROM customer_tickets t
		 LEFT JOIN users u ON u.id = t.user_id
		 WHERE t.id=$1 AND t.user_id=$2`, id, user.ID).
		Scan(&uid, &email, &title, &category, &body, &contact, &status, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	writeJSON(w, http.StatusOK, ticketToMap(
		id, uid, email, title, category, body, contact, status,
		created, updated, s.ticketReplies(r, id)))
}

type userReplyTicketReq struct {
	Content string `json:"content"`
	Body    string `json:"body"`
}

// POST /api/v1/me/tickets/{id}/replies — 用户追加回复（2026-12-05）。
//
// 规则：
//   - 只认用户 JWT；未登录由 UserAuth 中间件返回 401。
//   - 只能给自己的工单追加回复：按 id + user_id 查询，别人的工单
//     返回 404，不泄露存在性。
//   - 已关闭（closed）的工单不接受追加回复，返回 400 ticket_closed；
//     如需继续沟通请新建工单，或请管理员重开。
//   - 状态流转：用户对“已回复”（resolved）的工单追加回复，说明对答
//     复不满意或有补充，工单回到处理中（in_progress）；open /
//     in_progress 状态不动。管理员回复的流转见 tickets.go（open →
//     in_progress），两边互不干扰。
//   - 回复写入 ticket_replies（author_kind='user'，记 user_id）；
//     管理端详情共用 ticketReplies 展示，用户回复会出现在管理员侧。
func (s *Server) UserReplyTicket(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	id := r.PathValue("id")
	var req userReplyTicketReq
	if !decodeJSON(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Content)
	if text == "" {
		text = strings.TrimSpace(req.Body)
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "回复内容必填")
		return
	}
	if len(text) > 2000 {
		writeErr(w, http.StatusBadRequest, "bad_request", "回复内容最多 2000 个字符")
		return
	}
	var status string
	err := s.DB.QueryRow(r.Context(),
		`SELECT status FROM customer_tickets WHERE id=$1 AND user_id=$2`, id, user.ID).Scan(&status)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	if status == "closed" {
		writeErr(w, http.StatusBadRequest, "ticket_closed", "工单已关闭，无法追加回复；如需继续沟通请新建工单")
		return
	}
	var replyID string
	var createdAt time.Time
	err = s.DB.QueryRow(r.Context(),
		`INSERT INTO ticket_replies (ticket_id, user_id, author_kind, content)
		 VALUES ($1,$2,'user',$3) RETURNING id, created_at`,
		id, user.ID, text).Scan(&replyID, &createdAt)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "追加回复失败")
		return
	}
	var statusAfter string
	err = s.DB.QueryRow(r.Context(),
		`UPDATE customer_tickets
		 SET status = CASE WHEN status='resolved' THEN 'in_progress' ELSE status END,
		     updated_at=now()
		 WHERE id=$1 RETURNING status`, id).Scan(&statusAfter)
	if err != nil {
		statusAfter = status
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": replyID, "ticket_id": id, "author_kind": "user",
		"user_id": user.ID, "content": text, "created_at": createdAt,
		"status": statusAfter, "status_label": ticketStatusLabel(statusAfter),
	})
}
