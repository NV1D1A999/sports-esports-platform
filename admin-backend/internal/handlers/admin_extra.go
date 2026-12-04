package handlers

// Admin write endpoints added in Phase 3/5 so the admin web can create
// the data the public API serves, without touching SQL by hand:
// sports (needed before leagues) and simulated-bet settlement. All are
// RBAC-guarded in the router and invalidate the public Redis cache
// after a successful write. Markets, odds snapshots and event scores
// are NOT writable here any more (see NOTE below): they come only from
// an authorised data provider via internal/ingest/provider.

import (
	"net/http"
	"strings"
)

// GET /sports
func (s *Server) ListSports(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, slug, name, kind, created_at FROM sports ORDER BY name LIMIT $1 OFFSET $2`,
		pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, slug, name, kind string
		var created any
		if err := rows.Scan(&id, &slug, &name, &kind, &created); err == nil {
			items = append(items, map[string]any{"id": id, "slug": slug, "name": name, "kind": kind, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM sports`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /sports {slug,name,kind}
func (s *Server) CreateSport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Slug) == "" || strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "slug 与 name 必填")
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
	var id string
	if err := s.DB.QueryRow(r.Context(),
		`INSERT INTO sports (slug, name, kind) VALUES ($1,$2,$3) RETURNING id`,
		strings.TrimSpace(req.Slug), req.Name, kind).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "23505") {
			writeErr(w, http.StatusConflict, "conflict", "同 slug 运动已存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "创建运动失败")
		return
	}
	auditWrite(r.Context(), s, r, "sports.create", "sport", id, map[string]any{"name": req.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// NOTE (2026-12-04): the manual odds/score write endpoints that used
// to live here — POST /markets, POST /odds, PATCH /events/{id}/score —
// were removed. Odds and scores may only come from an authorised data
// provider (see internal/ingest/provider). The router now points those
// paths at Server.ManualEntryDisabled (HTTP 410 Gone). Tables and
// migrations were NOT deleted: odds_snapshots / event_scores / markets
// remain the read store for provider-ingested snapshots.

type settleBetReq struct {
	Result string `json:"result"` // won | lost | void
}

// POST /api/admin/v1/sim/bets/{id}/settle {result} — settle one open
// simulated bet. Virtual points only: won pays round(stake*odds),
// lost pays 0, void refunds the stake. Writes the settlement row,
// the ledger entry and the wallet credit in one transaction.
func (s *Server) SettleSimBet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req settleBetReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Result != "won" && req.Result != "lost" && req.Result != "void" {
		writeErr(w, http.StatusBadRequest, "bad_request", "result 必须是 won、lost 或 void")
		return
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
		return
	}
	defer tx.Rollback(ctx)
	var userID string
	var stake int64
	var odds float64
	var status string
	err = tx.QueryRow(ctx,
		`SELECT user_id, stake_points, decimal_odds, status FROM simulated_bets WHERE id=$1 FOR UPDATE`,
		id).Scan(&userID, &stake, &odds, &status)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "模拟投注不存在")
		return
	}
	if status != "open" {
		writeErr(w, http.StatusConflict, "already_settled", "该投注已结算")
		return
	}
	payout := payoutFor(stake, odds, req.Result)
	var walletID string
	var balance int64
	if err := tx.QueryRow(ctx,
		`SELECT id, balance_points FROM virtual_wallets WHERE user_id=$1 FOR UPDATE`, userID).Scan(&walletID, &balance); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
		return
	}
	newBalance := balance + payout
	if payout > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE virtual_wallets SET balance_points=$1, updated_at=now() WHERE id=$2`,
			newBalance, walletID); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
			return
		}
		kind := "payout"
		reason := "模拟投注结算：赢"
		if req.Result == "void" {
			kind = "refund"
			reason = "模拟投注结算：作废退回"
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO virtual_ledger (wallet_id, user_id, kind, amount_points, balance_after, reason)
			 VALUES ($1,$2,$3,$4,$5,$6)`,
			walletID, userID, kind, payout, newBalance, reason); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
			return
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO simulated_settlements (bet_id, result_points, settled_by)
		 VALUES ($1,$2,$3)`,
		id, payout, nullIfEmpty(currentAdminID(r))); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
		return
	}
	if _, err := tx.Exec(ctx,
		`UPDATE simulated_bets SET status=$1, settled_at=now() WHERE id=$2`,
		req.Result, id); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "结算失败")
		return
	}
	auditWrite(ctx, s, r, "sim.settle", "simulated_bet", id,
		map[string]any{"result": req.Result, "result_points": payout})
	s.invalidatePublicCache(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "result": req.Result, "result_points": payout,
		"balance_after": newBalance,
	})
}

func currentAdminID(r *http.Request) string {
	admin := currentAdmin(r)
	if admin == nil {
		return ""
	}
	return admin.ID
}
