package handlers

import (
	"net/http"
	"strings"

	"admin-backend/internal/middleware"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Router builds the full route table: public /api/v1 (no admin JWT) plus
// /api/admin/v1 (admin JWT + RBAC), using only the standard library mux
// (Go 1.22+ patterns). Every protected route enforces its RBAC permission
// server-side via middleware.RequirePermission.
func (s *Server) Router(pool *pgxpool.Pool, jwtSecret []byte, corsOrigin string, userWebOrigin string, limiter *middleware.RateLimiter) http.Handler {
	mux := http.NewServeMux()
	base := "/api/admin/v1"
	pub := "/api/v1"

	// Public (no auth): health probes.
	mux.HandleFunc("GET /healthz", s.Healthz)
	mux.HandleFunc("GET /readyz", s.Readyz)

	// ---- Public read-only API (Phase 3) — no admin JWT, no RBAC. ----
	mux.HandleFunc("GET "+pub+"/events", s.PublicListEvents)
	mux.HandleFunc("GET "+pub+"/events/{id}", s.PublicGetEvent)
	mux.HandleFunc("GET "+pub+"/events/{id}/odds", s.PublicEventOdds)
	mux.HandleFunc("GET "+pub+"/leagues", s.PublicListLeagues)
	mux.HandleFunc("GET "+pub+"/providers/status", s.PublicProvidersStatus)
	// Phase 4: honest WS status (not_connected — no WS server in backend).
	mux.HandleFunc("GET "+pub+"/ws-status", s.PublicWSStatus)

	// ---- Public user account API (Phase 5) ----
	// Auth writes get a stricter per-IP limiter (30/min) on top of the
	// global limiter. The primary anti-stuffing control is the per-email
	// 5-failures/15-min lockout in the login handler itself; the IP
	// limiter is a secondary brake (30/min still blocks floods while
	// letting a normal NAT / test client through).
	authLimiter := middleware.NewRateLimiter(30, 30)
	authWrite := func(h http.HandlerFunc) http.Handler { return authLimiter.Limit(h) }
	mux.Handle("POST "+pub+"/auth/register", authWrite(s.UserRegister))
	mux.Handle("POST "+pub+"/auth/login", authWrite(s.UserLogin))
	mux.Handle("POST "+pub+"/auth/refresh", authWrite(s.UserRefresh))
	mux.Handle("POST "+pub+"/auth/forgot-password", authWrite(s.UserForgotPassword))
	mux.Handle("POST "+pub+"/auth/reset-password", authWrite(s.UserResetPassword))

	// Authenticated user routes (user-kind JWT, never admin JWT).
	userAuthMW := middleware.UserAuth(jwtSecret, pool, s.Redis)
	userOnly := func(h http.HandlerFunc) http.Handler { return userAuthMW(h) }
	mux.Handle("POST "+pub+"/auth/logout", userOnly(s.UserLogout))
	mux.Handle("POST "+pub+"/auth/change-password", userOnly(s.UserChangePassword))
	mux.Handle("GET "+pub+"/me", userOnly(s.UserMe))
	mux.Handle("PATCH "+pub+"/me", userOnly(s.UserUpdateMe))
	mux.Handle("GET "+pub+"/me/devices", userOnly(s.UserDevices))
	mux.Handle("GET "+pub+"/me/favorites", userOnly(s.UserFavorites))
	mux.Handle("POST "+pub+"/me/favorites", userOnly(s.UserAddFavorite))
	mux.Handle("DELETE "+pub+"/me/favorites/{event_id}", userOnly(s.UserRemoveFavorite))
	mux.Handle("GET "+pub+"/sim/wallet", userOnly(s.UserSimWallet))
	mux.Handle("GET "+pub+"/sim/ledger", userOnly(s.UserSimLedger))
	mux.Handle("GET "+pub+"/sim/bets", userOnly(s.UserSimBets))
	mux.Handle("GET "+pub+"/sim/stats", userOnly(s.UserSimStats))
	mux.Handle("POST "+pub+"/sim/bets", userOnly(s.UserPlaceBet))
	// User support tickets (2026-12-04 工单做真)：只认用户 JWT，
	// 未登录一律 401，无游客流程；用户只能看到自己的工单。
	mux.Handle("POST "+pub+"/me/tickets", userOnly(s.UserCreateTicket))
	mux.Handle("GET "+pub+"/me/tickets", userOnly(s.UserListTickets))
	mux.Handle("GET "+pub+"/me/tickets/{id}", userOnly(s.UserGetTicket))
	mux.Handle("POST "+pub+"/me/tickets/{id}/replies", userOnly(s.UserReplyTicket))

	// Public auth endpoints. Login is additionally protected by the
	// Redis 5-failures/15-min lockout in the handler itself.
	mux.HandleFunc("POST "+base+"/auth/login", s.Login)
	mux.HandleFunc("POST "+base+"/auth/refresh", s.Refresh)

	// Authenticated routes.
	authMW := middleware.Auth(jwtSecret, pool, s.Redis)
	perm := func(p string) func(http.Handler) http.Handler {
		return middleware.RequirePermission(pool, p)
	}
	// chain applies auth then permission then the handler.
	chain := func(p string, h http.HandlerFunc) http.Handler {
		return authMW(perm(p)(h))
	}
	authOnly := func(h http.HandlerFunc) http.Handler { return authMW(h) }

	mux.Handle("POST "+base+"/auth/logout", authOnly(s.Logout))
	mux.Handle("GET "+base+"/auth/me", authOnly(s.Me))
	mux.Handle("POST "+base+"/auth/totp/setup", authOnly(s.TOTPSetup))
	mux.Handle("POST "+base+"/auth/totp/verify", authOnly(s.TOTPVerify))
	mux.Handle("POST "+base+"/auth/change-password", authOnly(s.ChangePassword))

	mux.Handle("GET "+base+"/dashboard/overview", chain("dashboard.view", s.DashboardOverview))

	mux.Handle("GET "+base+"/users", chain("users.view", s.ListUsers))
	mux.Handle("GET "+base+"/users/{id}", chain("users.view", s.GetUser))
	mux.Handle("GET "+base+"/users/{id}/sessions", chain("users.view", s.ListUserSessions))
	mux.Handle("POST "+base+"/users/{id}/disable", chain("users.manage", s.DisableUser))
	mux.Handle("POST "+base+"/users/{id}/enable", chain("users.manage", s.EnableUser))

	mux.Handle("GET "+base+"/events", chain("events.view", s.ListEvents))
	mux.Handle("POST "+base+"/events", chain("events.manage", s.CreateEvent))
	mux.Handle("PATCH "+base+"/events/{id}", chain("events.manage", s.UpdateEvent))
	// 2026-12-04: manual score entry closed (HTTP 410). Scores come
	// only from an authorised provider; see ManualEntryDisabled.
	mux.Handle("PATCH "+base+"/events/{id}/score", chain("events.manage", s.ManualEntryDisabled))
	mux.Handle("POST "+base+"/events/{id}/visibility", chain("events.manage", s.SetEventVisibility))
	mux.Handle("GET "+base+"/sports", chain("events.view", s.ListSports))
	mux.Handle("POST "+base+"/sports", chain("events.manage", s.CreateSport))
	mux.Handle("GET "+base+"/leagues", chain("events.view", s.ListLeagues))
	mux.Handle("POST "+base+"/leagues", chain("events.manage", s.CreateLeague))
	mux.Handle("GET "+base+"/teams", chain("events.view", s.ListTeams))
	mux.Handle("POST "+base+"/teams", chain("events.manage", s.CreateTeam))

	mux.Handle("GET "+base+"/providers", chain("data.view", s.ListProviders))
	mux.Handle("POST "+base+"/providers", chain("data.manage", s.CreateProvider))
	mux.Handle("POST "+base+"/providers/{id}/test", chain("data.manage", s.TestProvider))
	mux.Handle("GET "+base+"/providers/{id}/logs", chain("data.view", s.ListProviderLogs))
	mux.Handle("GET "+base+"/odds", chain("data.view", s.ListOdds))
	// 2026-12-04: manual odds/market entry closed (HTTP 410). Odds
	// come only from an authorised provider; see ManualEntryDisabled.
	mux.Handle("POST "+base+"/odds", chain("data.manage", s.ManualEntryDisabled))
	mux.Handle("POST "+base+"/markets", chain("data.manage", s.ManualEntryDisabled))
	mux.Handle("GET "+base+"/ws-status", chain("data.view", s.WSStatus))
	mux.Handle("GET "+base+"/data/alerts", chain("data.view", s.ListDataAlerts))

	mux.Handle("GET "+base+"/sim/wallets", chain("sim.view", s.ListSimWallets))
	mux.Handle("GET "+base+"/sim/ledger", chain("sim.view", s.ListSimLedger))
	mux.Handle("GET "+base+"/sim/bets", chain("sim.view", s.ListSimBets))
	mux.Handle("GET "+base+"/sim/settlements", chain("sim.view", s.ListSimSettlements))
	mux.Handle("POST "+base+"/sim/adjust", chain("sim.adjust", s.AdjustSimWallet))
	mux.Handle("POST "+base+"/sim/bets/{id}/settle", chain("sim.adjust", s.SettleSimBet))

	mux.Handle("GET "+base+"/tickets", chain("tickets.view", s.ListTickets))
	mux.Handle("GET "+base+"/tickets/{id}", chain("tickets.view", s.GetTicket))
	mux.Handle("POST "+base+"/tickets/{id}/reply", chain("tickets.manage", s.ReplyTicket))
	mux.Handle("PATCH "+base+"/tickets/{id}/status", chain("tickets.manage", s.UpdateTicketStatus))

	mux.Handle("GET "+base+"/admins", chain("admins.view", s.ListAdmins))
	mux.Handle("POST "+base+"/admins", chain("admins.manage", s.CreateAdmin))
	mux.Handle("PATCH "+base+"/admins/{id}/disable", chain("admins.manage", s.DisableAdmin))
	mux.Handle("POST "+base+"/admins/{id}/roles", chain("admins.manage", s.SetAdminRole))
	mux.Handle("GET "+base+"/admins/{id}/logins", chain("admins.view", s.ListAdminLogins))
	mux.Handle("GET "+base+"/audit-logs", chain("audit.view", s.ListAuditLogs))

	mux.Handle("GET "+base+"/settings", chain("settings.view", s.GetSettings))
	mux.Handle("PATCH "+base+"/settings", chain("settings.manage", s.UpdateSettings))
	mux.Handle("GET "+base+"/settings/logs", chain("settings.view", s.ListSettingsLogs))
	mux.Handle("POST "+base+"/settings/backup", chain("settings.manage", s.Backup))

	mux.Handle("GET "+base+"/payment-profiles", chain("refunds.view", s.ListPaymentProfiles))
	mux.Handle("GET "+base+"/legal-orders", chain("refunds.view", s.ListLegalOrders))
	mux.Handle("GET "+base+"/refunds", chain("refunds.view", s.ListRefunds))
	mux.Handle("POST "+base+"/refunds/{id}/review", chain("refunds.review", s.ReviewRefund))

	// Global middleware: CORS (admin-web + user-web origins) ->
	// security headers -> request log -> rate limit.
	var h http.Handler = mux
	h = limiter.Limit(h)
	h = middleware.RequestLogger(h)
	h = middleware.SecurityHeaders(h)
	origins := []string{corsOrigin}
	for _, o := range strings.Split(userWebOrigin, ",") {
		if strings.TrimSpace(o) != "" {
			origins = append(origins, strings.TrimSpace(o))
		}
	}
	h = middleware.CORS(origins...)(h)
	return h
}
