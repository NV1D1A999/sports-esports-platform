package handlers

import (
	"net/http"
	"strings"
)

// Masking: only the last 4 digits of a card are ever returned. The full
// number is never selected from the database in the first place.

// GET /payment-profiles?user_id=
func (s *Server) ListPaymentProfiles(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if userID != "" {
		where = "WHERE user_id=$3"
		args = append(args, userID)
	}
	// 2026-12-04 fix: migration 00008 stores kind/display_name/token_ref/
	// is_verified (display_name is already a masked value, never a full
	// card/account number). Map to the legacy response shape for the UI.
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, user_id, COALESCE(kind,''), COALESCE(display_name,''),
		        COALESCE(is_verified,false), created_at
		 FROM payment_profiles `+where+` ORDER BY created_at DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, uid, kind, display string
		var verified bool
		var created any
		if err := rows.Scan(&id, &uid, &kind, &display, &verified, &created); err == nil {
			status := "unverified"
			if verified {
				status = "verified"
			}
			last4 := ""
			if r := []rune(display); len(r) >= 4 {
				last4 = string(r[len(r)-4:])
			}
			items = append(items, map[string]any{
				"id": id, "user_id": uid, "holder_name": maskName(display),
				"card_brand": kind, "card_last4": last4, "status": status, "created_at": created})
		}
	}
	var total int
	if userID != "" {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM payment_profiles WHERE user_id=$1`, userID).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM payment_profiles`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// maskName keeps only the first character of a holder name.
func maskName(name string) string {
	r := []rune(name)
	if len(r) <= 1 {
		return name
	}
	return string(r[0]) + strings.Repeat("*", len(r)-1)
}

// GET /legal-orders
func (s *Server) ListLegalOrders(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	where := "WHERE 1=1"
	args := []any{}
	if userID != "" {
		args = append(args, userID)
		where += " AND user_id=$" + itoa(len(args))
	}
	if status != "" {
		args = append(args, status)
		where += " AND status=$" + itoa(len(args))
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM legal_orders `+where, args...).Scan(&total); err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
	// 2026-12-04 fix: legal_orders has order_no/title/amount_cents and
	// no currency column; amounts are CNY cents by convention.
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, user_id, order_no, COALESCE(title,''), amount_cents, COALESCE(status,''),
		        created_at
		 FROM legal_orders `+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2),
		limitArgs...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, uid, orderNo, title, st string
		var amount int64
		var created any
		if err := rows.Scan(&id, &uid, &orderNo, &title, &amount, &st, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "user_id": uid, "order_no": orderNo, "amount": amount, "currency": "CNY",
				"status": st, "description": title, "created_at": created})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /refunds — refunds are linked to legal_orders only, never to
// simulated_bets. Virtual points are never refundable to cash.
func (s *Server) ListRefunds(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if status != "" {
		where = "WHERE r.status=$3"
		args = append(args, status)
	}
	// 2026-12-04 fix: refunds has order_id/amount_cents/reason and no
	// user_id/amount columns; user comes from the joined legal_orders row.
	rows, err := s.DB.Query(r.Context(),
		`SELECT r.id, r.order_id, lo.user_id, r.amount_cents, COALESCE(r.status,''),
		        COALESCE(r.decision_note,''), r.reviewed_by::text, r.created_at, r.updated_at
		 FROM refunds r JOIN legal_orders lo ON lo.id = r.order_id `+where+` ORDER BY r.created_at DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, orderID, uid, st, note string
		var amount int64
		var reviewedBy, created, updated any
		if err := rows.Scan(&id, &orderID, &uid, &amount, &st, &note, &reviewedBy, &created, &updated); err == nil {
			items = append(items, map[string]any{
				"id": id, "legal_order_id": orderID, "user_id": uid, "amount": amount,
				"status": st, "decision_note": note, "reviewed_by": reviewedBy,
				"created_at": created, "updated_at": updated})
		}
	}
	var total int
	if status != "" {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM refunds WHERE status=$1`, status).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM refunds`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type refundReviewReq struct {
	Decision string `json:"decision"` // approved | rejected
	Note     string `json:"note"`
}

// POST /refunds/{id}/review — finance_auditor / super_admin only (router
// enforces refunds.review). Only a pending refund can be decided.
func (s *Server) ReviewRefund(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req refundReviewReq
	if !decodeJSON(w, r, &req) {
		return
	}
	decision := strings.TrimSpace(req.Decision)
	if decision != "approved" && decision != "rejected" {
		writeErr(w, http.StatusBadRequest, "bad_request", "decision 必须是 approved 或 rejected")
		return
	}
	if decision == "rejected" && strings.TrimSpace(req.Note) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "驳回时必须填写审核意见")
		return
	}
	admin := currentAdmin(r)
	adminID := ""
	if admin != nil {
		adminID = admin.ID
	}
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE refunds SET status=$1, decision_note=$2, reviewed_by=$3, reviewed_at=now(), updated_at=now()
		 WHERE id=$4 AND status='pending'`,
		decision, nullIfEmpty(strings.TrimSpace(req.Note)), nullIfEmpty(adminID), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "审核失败")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusConflict, "not_pending", "退款不存在或已审核过")
		return
	}
	auditWrite(r.Context(), s, r, "refunds.review", "refund", id,
		map[string]any{"decision": decision, "note": req.Note})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": decision})
}
