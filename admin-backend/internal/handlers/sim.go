package handlers

import (
	"net/http"
	"strings"
)

// Virtual points only. This module never touches real money, payments or
// cash-out: virtual_wallets / virtual_ledger are isolated from any payment
// system by design.

// GET /sim/wallets
func (s *Server) ListSimWallets(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if userID != "" {
		where = "WHERE user_id=$3"
		args = append(args, userID)
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT user_id, balance_points, updated_at FROM virtual_wallets `+where+
			` ORDER BY updated_at DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var uid string
		var balance int64
		var updated any
		if err := rows.Scan(&uid, &balance, &updated); err == nil {
			items = append(items, map[string]any{"user_id": uid, "balance_points": balance, "updated_at": updated})
		}
	}
	var total int
	if userID != "" {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM virtual_wallets WHERE user_id=$1`, userID).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM virtual_wallets`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /sim/ledger?user_id=
func (s *Server) ListSimLedger(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if userID != "" {
		where = "WHERE user_id=$3"
		args = append(args, userID)
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, user_id, amount_points, balance_after, COALESCE(reason,''), operator_id::text, created_at
		 FROM virtual_ledger `+where+` ORDER BY created_at DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, uid, reason string
		var delta, after int64
		var adminID, created any
		if err := rows.Scan(&id, &uid, &delta, &after, &reason, &adminID, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "user_id": uid, "delta_points": delta, "balance_after": after,
				"reason": reason, "admin_id": adminID, "created_at": created})
		}
	}
	var total int
	if userID != "" {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM virtual_ledger WHERE user_id=$1`, userID).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM virtual_ledger`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /sim/bets
func (s *Server) ListSimBets(w http.ResponseWriter, r *http.Request) {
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
	if err := s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM simulated_bets `+where, args...).Scan(&total); err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, user_id, event_id, stake_points, COALESCE(status,''), created_at
		 FROM simulated_bets `+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2),
		limitArgs...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, uid, eventID, st string
		var points int64
		var created any
		if err := rows.Scan(&id, &uid, &eventID, &points, &st, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "user_id": uid, "event_id": eventID,
				"points": points, "status": st, "created_at": created})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /sim/settlements
func (s *Server) ListSimSettlements(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT ss.id, ss.bet_id, b.user_id, ss.result_points, b.status, ss.created_at
		 FROM simulated_settlements ss JOIN simulated_bets b ON b.id = ss.bet_id
		 ORDER BY ss.created_at DESC LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, betID, uid, result string
		var points int64
		var created any
		if err := rows.Scan(&id, &betID, &uid, &points, &result, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "bet_id": betID, "user_id": uid,
				"points": points, "result": result, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM simulated_settlements`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type adjustReq struct {
	UserID      string `json:"user_id"`
	DeltaPoints int64  `json:"delta_points"`
	Reason      string `json:"reason"`
	Confirm     bool   `json:"confirm"`
}

// POST /sim/adjust — reason required, confirm must be true, balance never
// goes negative. Ledger append + wallet update + audit in one transaction.
func (s *Server) AdjustSimWallet(w http.ResponseWriter, r *http.Request) {
	var req adjustReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.UserID) == "" || strings.TrimSpace(req.Reason) == "" || !req.Confirm {
		writeErr(w, http.StatusBadRequest, "bad_request", "user_id 与 reason 必填，且 confirm 必须为 true")
		return
	}
	if req.DeltaPoints == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "delta_points 不能为 0")
		return
	}
	admin := currentAdmin(r)
	adminID := ""
	if admin != nil {
		adminID = admin.ID
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
		return
	}
	defer tx.Rollback(ctx)
	var balance int64
	err = tx.QueryRow(ctx,
		`SELECT balance_points FROM virtual_wallets WHERE user_id=$1 FOR UPDATE`, req.UserID).Scan(&balance)
	if err != nil {
		// No wallet row yet: only a positive delta can create one.
		if req.DeltaPoints < 0 {
			writeErr(w, http.StatusBadRequest, "insufficient_balance", "余额不足，余额不允许变负")
			return
		}
		balance = 0
		if _, err := tx.Exec(ctx,
			`INSERT INTO virtual_wallets (user_id, balance_points) VALUES ($1, 0)
			 ON CONFLICT (user_id) DO NOTHING`, req.UserID); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
			return
		}
	}
	newBalance := balance + req.DeltaPoints
	if newBalance < 0 {
		writeErr(w, http.StatusBadRequest, "insufficient_balance", "余额不足，余额不允许变负")
		return
	}
	if _, err := tx.Exec(ctx,
		`UPDATE virtual_wallets SET balance_points=$1, updated_at=now() WHERE user_id=$2`,
		newBalance, req.UserID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
		return
	}
	// 2026-12-04 fix: virtual_ledger in migration 00008 has
	// (wallet_id, user_id, kind, amount_points, balance_after, reason,
	// operator_id) — the old insert used delta_points/admin_id columns
	// that do not exist and always failed.
	var walletID string
	if err := tx.QueryRow(ctx,
		`SELECT id FROM virtual_wallets WHERE user_id=$1`, req.UserID).Scan(&walletID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
		return
	}
	var ledgerID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO virtual_ledger (wallet_id, user_id, kind, amount_points, balance_after, reason, operator_id)
		 VALUES ($1,$2,'adjustment',$3,$4,$5,$6) RETURNING id`,
		walletID, req.UserID, req.DeltaPoints, newBalance, req.Reason, nullIfEmpty(adminID)).Scan(&ledgerID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
		return
	}
	// Audit inside the same transaction so the adjustment is never un-audited.
	if _, err := tx.Exec(ctx,
		`INSERT INTO admin_audit_logs (admin_id, action, resource_type, resource_id, details, ip_address)
		 VALUES ($1,'sim.adjust','virtual_wallet',$2,$3::jsonb,$4)`,
		nullIfEmpty(adminID), req.UserID,
		`{"delta_points":`+itoa64(req.DeltaPoints)+`,"balance_after":`+itoa64(newBalance)+`,"ledger_id":"`+ledgerID+`"}`,
		clientIP(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "写审计日志失败，调整已回滚")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "调整失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": req.UserID, "delta_points": req.DeltaPoints,
		"balance_after": newBalance, "ledger_id": ledgerID})
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}
