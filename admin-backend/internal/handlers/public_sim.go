package handlers

// Public virtual-points simulation API (/api/v1/sim/*) — Phase 5.
//
// Virtual points only, labelled as such on every user-facing page.
// A simulated bet only ever references events/markets — never cash,
// top-up, withdrawal or any payment system. Settlement only credits
// virtual points to the same wallet.

import (
	"math"
	"net/http"
	"strings"
	"time"
)

const virtualPointsLabel = "虚拟积分"

// walletRow loads (or reports the absence of) the caller's wallet.
func (s *Server) loadWallet(r *http.Request, userID string) (walletID string, balance int64, ok bool) {
	err := s.DB.QueryRow(r.Context(),
		`SELECT id, balance_points FROM virtual_wallets WHERE user_id=$1`, userID).Scan(&walletID, &balance)
	return walletID, balance, err == nil
}

// GET /api/v1/sim/wallet — my virtual wallet.
func (s *Server) UserSimWallet(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	_, balance, ok := s.loadWallet(r, user.ID)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"user_id": user.ID, "balance_points": 0,
			"currency_label": virtualPointsLabel, "currency": virtualPointsLabel,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": user.ID, "balance_points": balance,
		"currency_label": virtualPointsLabel, "currency": virtualPointsLabel,
	})
}

// GET /api/v1/sim/ledger — my virtual-points ledger (append-only history).
func (s *Server) UserSimLedger(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, kind, amount_points, balance_after, COALESCE(reason,''), created_at
		 FROM virtual_ledger WHERE user_id=$1
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		user.ID, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, kind, reason string
		var amount, after int64
		var created time.Time
		if err := rows.Scan(&id, &kind, &amount, &after, &reason, &created); err == nil {
			items = append(items, map[string]any{
				"id": id, "kind": kind, "amount": amount, "amount_points": amount,
				"balance_after": after, "reason": reason, "created_at": created,
			})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM virtual_ledger WHERE user_id=$1`, user.ID).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /api/v1/sim/bets — my simulated bets (with event + market context).
func (s *Server) UserSimBets(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	page, pageSize := pagination(r)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	where := "WHERE b.user_id=$1"
	args := []any{user.ID, pageSize, offset(page, pageSize)}
	if status != "" {
		where += " AND b.status=$4"
		args = append(args, status)
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT b.id, b.event_id, COALESCE(e.title,''), b.market_id, COALESCE(m.name,''),
		        b.selection, b.stake_points, b.decimal_odds, b.status,
		        b.created_at, b.settled_at,
		        COALESCE(ss.result_points, 0), ss.id IS NOT NULL
		 FROM simulated_bets b
		 LEFT JOIN events e ON e.id = b.event_id
		 LEFT JOIN markets m ON m.id = b.market_id
		 LEFT JOIN simulated_settlements ss ON ss.bet_id = b.id `+where+`
		 ORDER BY b.created_at DESC LIMIT $2 OFFSET $3`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, eventID, title, marketID, marketName, selection, st string
		var stake int64
		var odds float64
		var created time.Time
		var settledAt *time.Time
		var resultPoints int64
		var hasSettlement bool
		// market_id may be NULL: scan into *string.
		var marketIDPtr *string
		if err := rows.Scan(&id, &eventID, &title, &marketIDPtr, &marketName, &selection,
			&stake, &odds, &st, &created, &settledAt, &resultPoints, &hasSettlement); err == nil {
			if marketIDPtr != nil {
				marketID = *marketIDPtr
			}
			item := map[string]any{
				"id": id, "event_id": eventID, "event_title": title,
				"selection": selection, "stake_points": stake,
				"decimal_odds": odds, "status": st, "created_at": created,
			}
			if marketID != "" {
				item["market_id"] = marketID
			}
			if marketName != "" {
				item["market"] = marketName
			}
			if settledAt != nil {
				item["settled_at"] = *settledAt
			}
			if hasSettlement {
				item["result_points"] = resultPoints
			}
			items = append(items, item)
		}
	}
	var total int
	if status != "" {
		_ = s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM simulated_bets WHERE user_id=$1 AND status=$2`, user.ID, status).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM simulated_bets WHERE user_id=$1`, user.ID).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /api/v1/sim/stats — my simulated profit/loss (virtual points only).
func (s *Server) UserSimStats(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var totalBets, openBets, wonBets, lostBets, voidBets int
	var totalStaked, totalReturned int64
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COUNT(*),
		        COALESCE(SUM(stake_points),0),
		        COUNT(*) FILTER (WHERE status='open'),
		        COUNT(*) FILTER (WHERE status='won'),
		        COUNT(*) FILTER (WHERE status='lost'),
		        COUNT(*) FILTER (WHERE status='void')
		 FROM simulated_bets WHERE user_id=$1`, user.ID).
		Scan(&totalBets, &totalStaked, &openBets, &wonBets, &lostBets, &voidBets)
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COALESCE(SUM(ss.result_points),0)
		 FROM simulated_settlements ss
		 JOIN simulated_bets b ON b.id = ss.bet_id
		 WHERE b.user_id=$1`, user.ID).Scan(&totalReturned)
	_, balance, _ := s.loadWallet(r, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":        user.ID,
		"currency_label": virtualPointsLabel,
		"balance_points": balance,
		"total_bets":     totalBets,
		"open_bets":      openBets,
		"won_bets":       wonBets,
		"lost_bets":      lostBets,
		"void_bets":      voidBets,
		"total_staked":   totalStaked,
		"total_returned": totalReturned,
		// P/L over settled bets only: returned (incl. stake) minus staked.
		"pnl_points": totalReturned - settledStaked(r, s, user.ID),
	})
}

// settledStaked sums stakes of settled (non-open) bets for P/L math.
func settledStaked(r *http.Request, s *Server, userID string) int64 {
	var n int64
	_ = s.DB.QueryRow(r.Context(),
		`SELECT COALESCE(SUM(stake_points),0) FROM simulated_bets
		 WHERE user_id=$1 AND status <> 'open'`, userID).Scan(&n)
	return n
}

type placeBetReq struct {
	MarketID  string `json:"market_id"`
	Selection string `json:"selection"`
	Stake     int64  `json:"stake_points"`
}

// POST /api/v1/sim/bets — place a simulated bet (virtual points only).
// The odds are taken from the latest snapshot for the selection — the
// client never dictates the odds. Rejects: unknown market, event not
// open for betting (ended/cancelled/postponed/hidden), no odds snapshot,
// stale odds (>10 min), non-positive stake, insufficient balance.
func (s *Server) UserPlaceBet(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req placeBetReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.MarketID) == "" || strings.TrimSpace(req.Selection) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "market_id 与 selection 必填")
		return
	}
	if req.Stake <= 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "stake_points 必须大于 0")
		return
	}
	ctx := r.Context()
	var eventID, eventStatus string
	var hidden bool
	err := s.DB.QueryRow(ctx,
		`SELECT m.event_id, e.status, COALESCE(e.hidden,false)
		 FROM markets m JOIN events e ON e.id = m.event_id
		 WHERE m.id=$1`, req.MarketID).Scan(&eventID, &eventStatus, &hidden)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "盘口不存在")
		return
	}
	if hidden || eventStatus == "ended" || eventStatus == "cancelled" || eventStatus == "postponed" {
		writeErr(w, http.StatusBadRequest, "event_closed", "该赛事已不可投注（已结束/取消/延期）")
		return
	}
	var odds float64
	var observed time.Time
	err = s.DB.QueryRow(ctx,
		`SELECT decimal_odds, observed_at FROM odds_snapshots
		 WHERE market_id=$1 AND selection=$2
		 ORDER BY observed_at DESC LIMIT 1`, req.MarketID, req.Selection).Scan(&odds, &observed)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "no_odds", "该选项暂无赔率")
		return
	}
	if time.Since(observed) > 10*time.Minute {
		writeErr(w, http.StatusBadRequest, "stale_odds", "赔率已过期（超过 10 分钟），请等待更新")
		return
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "下单失败")
		return
	}
	defer tx.Rollback(ctx)
	var walletID string
	var balance int64
	err = tx.QueryRow(ctx,
		`SELECT id, balance_points FROM virtual_wallets WHERE user_id=$1 FOR UPDATE`, user.ID).Scan(&walletID, &balance)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "insufficient_balance", "虚拟积分余额不足")
		return
	}
	if balance < req.Stake {
		writeErr(w, http.StatusBadRequest, "insufficient_balance", "虚拟积分余额不足")
		return
	}
	newBalance := balance - req.Stake
	if _, err := tx.Exec(ctx,
		`UPDATE virtual_wallets SET balance_points=$1, updated_at=now() WHERE id=$2`,
		newBalance, walletID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "下单失败")
		return
	}
	var betID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO simulated_bets (user_id, event_id, market_id, selection, stake_points, decimal_odds, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'open') RETURNING id`,
		user.ID, eventID, req.MarketID, req.Selection, req.Stake, odds).Scan(&betID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "下单失败")
		return
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO virtual_ledger (wallet_id, user_id, kind, amount_points, balance_after, reason)
		 VALUES ($1,$2,'stake',$3,$4,$5)`,
		walletID, user.ID, -req.Stake, newBalance, "模拟投注 "+req.Selection); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "下单失败")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "下单失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": betID, "event_id": eventID, "market_id": req.MarketID,
		"selection": req.Selection, "stake_points": req.Stake,
		"decimal_odds": odds, "status": "open",
		"balance_after": newBalance, "currency_label": virtualPointsLabel,
	})
}

// payoutFor computes the virtual-points return for a settled bet:
// won -> round(stake*odds); lost -> 0; void -> stake back.
func payoutFor(stake int64, odds float64, result string) int64 {
	switch result {
	case "won":
		return int64(math.Round(float64(stake) * odds))
	case "void":
		return stake
	default:
		return 0
	}
}
