package handlers

import (
	"net/http"
	"time"
)

// GET /dashboard/overview — real COUNTs only; no data means 0 / empty list.
func (s *Server) DashboardOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	count := func(q string, args ...any) int {
		var n int
		if err := s.DB.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			return 0
		}
		return n
	}

	totalUsers := count(`SELECT COUNT(*) FROM users`)
	todayUsers := count(`SELECT COUNT(*) FROM users WHERE created_at >= date_trunc('day', now())`)

	// Online users: Redis online set if populated, else distinct users with a
	// session active in the last 15 minutes; if neither source exists, 0.
	online := 0
	if s.Redis != nil {
		if n, err := s.Redis.SCard(ctx, "online_users").Result(); err == nil && n > 0 {
			online = int(n)
		}
	}
	if online == 0 {
		online = count(`SELECT COUNT(DISTINCT user_id) FROM user_sessions
			WHERE COALESCE(last_seen_at, created_at) >= now() - interval '15 minutes'`)
	}

	sportsEvents := count(`SELECT COUNT(*) FROM events WHERE kind='sports'`)
	esportsEvents := count(`SELECT COUNT(*) FROM events WHERE kind='esports'`)

	providers := []map[string]any{}
	rows, err := s.DB.Query(ctx,
		`SELECT id, name, base_url, COALESCE(status,'unknown') FROM data_providers ORDER BY name`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, name, baseURL, status string
			if err := rows.Scan(&id, &name, &baseURL, &status); err == nil {
				providers = append(providers, map[string]any{
					"id": id, "name": name, "base_url": baseURL, "status": status})
			}
		}
	}

	alerts24h := count(`SELECT COUNT(*) FROM data_alerts
		WHERE created_at >= now() - interval '24 hours' AND COALESCE(resolved,false)=false`)
	// If data_alerts does not exist, count() already returned 0 via error path.

	dbOK := s.DB.Ping(ctx) == nil
	redisOK := false
	redisErr := ""
	if s.Redis != nil {
		if _, err := s.Redis.Ping(ctx).Result(); err == nil {
			redisOK = true
		} else {
			redisErr = err.Error()
		}
	} else {
		redisErr = "redis not configured"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_users":         totalUsers,
		"today_registrations": todayUsers,
		"online_users":        online,
		"sports_events":       sportsEvents,
		"esports_events":      esportsEvents,
		"providers":           providers,
		"alerts_24h":          alerts24h,
		"services": map[string]any{
			"db":    map[string]any{"ok": dbOK},
			"redis": map[string]any{"ok": redisOK, "error": redisErr, "configured": s.Redis != nil},
		},
		"generated_at": time.Now().UTC().Format(time.RFC3339),
	})
}
