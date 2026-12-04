package handlers

// Public read-only API (/api/v1) — Phase 3.
//
// Rules (hard):
//   - No admin JWT, no RBAC: these endpoints are public and read-only.
//   - No fake data: an empty table returns an empty list + a
//     not_configured / empty state, never invented teams, scores or odds.
//   - Missing fields are omitted from the JSON, never filled with 0.
//     (A real 0:0 score is only returned when an event_scores row exists.)
//   - Odds observed more than 10 minutes ago are marked stale/expired.
//   - Read-only: no POST/PATCH/DELETE here; writes live in public_auth.go
//     (user account) and public_sim.go (virtual-points simulation).
//   - Rate limiting: the global per-IP limiter in Router applies to all
//     routes; auth writes get an additional stricter limiter.
//   - Redis cache: list/detail/odds/leagues cached 30s (key pub:v1:*);
//     admin writes invalidate via invalidatePublicCache. If Redis is
//     unavailable the handlers fall back to the DB directly.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const publicCacheTTL = 30 * time.Second

// cacheGet returns cached JSON bytes for key, or nil.
func (s *Server) cacheGet(ctx context.Context, key string) []byte {
	if s.Redis == nil {
		return nil
	}
	b, err := s.Redis.Get(ctx, key).Bytes()
	if err != nil {
		return nil
	}
	return b
}

// cacheSet stores JSON bytes for key with the public TTL.
func (s *Server) cacheSet(ctx context.Context, key string, b []byte) {
	if s.Redis == nil {
		return
	}
	_ = s.Redis.Set(ctx, key, b, publicCacheTTL).Err()
}

// invalidatePublicCache drops all pub:v1:* keys (called after admin writes
// that change public data, so a fresh event is visible immediately
// instead of waiting out the 30s TTL).
func (s *Server) invalidatePublicCache(ctx context.Context) {
	if s.Redis == nil {
		return
	}
	var cursor uint64
	for {
		keys, next, err := s.Redis.Scan(ctx, cursor, "pub:v1:*", 100).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = s.Redis.Del(ctx, keys...).Err()
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

// writeCachedJSON serves a cached envelope when present, otherwise runs
// build, caches the encoded envelope and writes it.
func (s *Server) writeCachedJSON(w http.ResponseWriter, r *http.Request, key string, build func() (any, int)) {
	if cached := s.cacheGet(r.Context(), key); cached != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	data, status := build()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Cache", "MISS")
	w.WriteHeader(status)
	if status >= 400 {
		// Both 404 paths in this file are "event not found".
		_, _ = w.Write([]byte(`{"ok":false,"data":null,"error":{"code":"not_found","message":"赛事不存在"}}`))
		return
	}
	enc, _ := json.Marshal(envelope{OK: true, Data: data, Error: nil})
	if status < 400 {
		s.cacheSet(r.Context(), key, enc)
	}
	_, _ = w.Write(enc)
}

// eventRow is one joined event row for the public API.
type eventRow struct {
	ID           string
	Title        string
	Kind         string
	Status       string
	LeagueID     *string
	LeagueName   *string
	LeagueIcon   *string
	SportSlug    *string
	SportKind    *string
	Country      *string
	HomeTeamID   *string
	HomeTeamName *string
	HomeTeamLogo *string
	AwayTeamID   *string
	AwayTeamName *string
	AwayTeamLogo *string
	Format       *string
	StartsAt     time.Time
	Featured     bool
	UpdatedAt    time.Time
	HasScore     bool
	HomeScore    *int
	AwayScore    *int
	HomeMapScore *int
	AwayMapScore *int
	CurrentMap   *string
	PeriodScores json.RawMessage
	MapScores    json.RawMessage
	HomeRed      *int
	AwayRed      *int
	HomeYellow   *int
	AwayYellow   *int
	HomeCorners  *int
	AwayCorners  *int
	ScoreUpdated *time.Time
}

const eventSelect = `
	SELECT e.id, e.title, e.kind, e.status,
		e.league_id, l.name, l.logo_url, sp.slug, sp.kind, l.country,
		e.home_team_id, ht.name, ht.logo_url,
		e.away_team_id, at.name, at.logo_url,
		e.format, e.start_time, COALESCE(e.featured,false), e.updated_at,
		es.event_id IS NOT NULL,
		es.home_score, es.away_score,
		(es.map_scores->0->>'home')::int, (es.map_scores->0->>'away')::int,
		es.current_map, es.period_scores, es.map_scores,
		es.home_red_cards, es.away_red_cards,
		es.home_yellow_cards, es.away_yellow_cards,
		es.home_corners, es.away_corners, es.updated_at
	FROM events e
	LEFT JOIN leagues l ON l.id = e.league_id
	LEFT JOIN sports sp ON sp.id = l.sport_id
	LEFT JOIN teams ht ON ht.id = e.home_team_id
	LEFT JOIN teams at ON at.id = e.away_team_id
	LEFT JOIN event_scores es ON es.event_id = e.id`

func scanEventRow(rows pgx.Rows) (eventRow, error) {
	var er eventRow
	err := rows.Scan(
		&er.ID, &er.Title, &er.Kind, &er.Status,
		&er.LeagueID, &er.LeagueName, &er.LeagueIcon, &er.SportSlug, &er.SportKind, &er.Country,
		&er.HomeTeamID, &er.HomeTeamName, &er.HomeTeamLogo,
		&er.AwayTeamID, &er.AwayTeamName, &er.AwayTeamLogo,
		&er.Format, &er.StartsAt, &er.Featured, &er.UpdatedAt,
		&er.HasScore,
		&er.HomeScore, &er.AwayScore,
		&er.HomeMapScore, &er.AwayMapScore,
		&er.CurrentMap, &er.PeriodScores, &er.MapScores,
		&er.HomeRed, &er.AwayRed,
		&er.HomeYellow, &er.AwayYellow,
		&er.HomeCorners, &er.AwayCorners, &er.ScoreUpdated,
	)
	return er, err
}

func scanEventRowSingle(row pgx.Row) (eventRow, error) {
	var er eventRow
	err := row.Scan(
		&er.ID, &er.Title, &er.Kind, &er.Status,
		&er.LeagueID, &er.LeagueName, &er.LeagueIcon, &er.SportSlug, &er.SportKind, &er.Country,
		&er.HomeTeamID, &er.HomeTeamName, &er.HomeTeamLogo,
		&er.AwayTeamID, &er.AwayTeamName, &er.AwayTeamLogo,
		&er.Format, &er.StartsAt, &er.Featured, &er.UpdatedAt,
		&er.HasScore,
		&er.HomeScore, &er.AwayScore,
		&er.HomeMapScore, &er.AwayMapScore,
		&er.CurrentMap, &er.PeriodScores, &er.MapScores,
		&er.HomeRed, &er.AwayRed,
		&er.HomeYellow, &er.AwayYellow,
		&er.HomeCorners, &er.AwayCorners, &er.ScoreUpdated,
	)
	return er, err
}

func strOrNil(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// eventToMap renders an event row. Missing fields are omitted, never
// zero-filled: score keys appear only when an event_scores row exists;
// map scores only for esports rows that carry them; stats only in detail.
func eventToMap(er eventRow, withStats bool) map[string]any {
	m := map[string]any{
		"id":         er.ID,
		"title":      er.Title,
		"type":       er.Kind,
		"kind":       er.Kind,
		"status":     er.Status,
		"starts_at":  er.StartsAt,
		"start_time": er.StartsAt,
		"featured":   er.Featured,
		"updated_at": er.UpdatedAt,
	}
	if v := strOrNil(er.LeagueID); v != nil {
		m["league_id"] = v
	}
	if v := strOrNil(er.LeagueName); v != nil {
		m["league_name"] = v
	}
	if v := strOrNil(er.LeagueIcon); v != nil {
		m["league_icon"] = v
	}
	if v := strOrNil(er.SportSlug); v != nil {
		m["sport"] = v
		m["sport_key"] = v
	}
	if v := strOrNil(er.Country); v != nil {
		m["region"] = v
		m["country"] = v
	}
	if v := strOrNil(er.HomeTeamID); v != nil {
		m["home_team_id"] = v
	}
	if v := strOrNil(er.HomeTeamName); v != nil {
		m["home_team_name"] = v
	}
	if v := strOrNil(er.HomeTeamLogo); v != nil {
		m["home_team_logo"] = v
	}
	if v := strOrNil(er.AwayTeamID); v != nil {
		m["away_team_id"] = v
	}
	if v := strOrNil(er.AwayTeamName); v != nil {
		m["away_team_name"] = v
	}
	if v := strOrNil(er.AwayTeamLogo); v != nil {
		m["away_team_logo"] = v
	}
	if v := strOrNil(er.Format); v != nil {
		m["format"] = v
	}
	if er.HasScore {
		// A score row exists: 0 is a real score here, not a fill-in.
		if er.HomeScore != nil {
			m["home_score"] = *er.HomeScore
		}
		if er.AwayScore != nil {
			m["away_score"] = *er.AwayScore
		}
		if er.ScoreUpdated != nil {
			m["score_updated_at"] = *er.ScoreUpdated
		}
		// Esports: map score is separate from the full-time score.
		if er.Kind == "esports" {
			if er.HomeMapScore != nil {
				m["home_map_score"] = *er.HomeMapScore
			}
			if er.AwayMapScore != nil {
				m["away_map_score"] = *er.AwayMapScore
			}
			if v := strOrNil(er.CurrentMap); v != nil {
				m["current_map"] = v
			}
		}
	}
	if withStats && er.HasScore {
		stats := map[string]any{}
		if len(er.PeriodScores) > 0 && string(er.PeriodScores) != "{}" && string(er.PeriodScores) != "null" {
			var ps any
			if json.Unmarshal(er.PeriodScores, &ps) == nil {
				stats["period_scores"] = ps
			}
		}
		if len(er.MapScores) > 0 && string(er.MapScores) != "[]" && string(er.MapScores) != "null" {
			var ms any
			if json.Unmarshal(er.MapScores, &ms) == nil {
				stats["map_scores"] = ms
			}
		}
		// Football cards / corners: only when the source supplied them.
		if er.HomeRed != nil {
			stats["home_red_cards"] = *er.HomeRed
		}
		if er.AwayRed != nil {
			stats["away_red_cards"] = *er.AwayRed
		}
		if er.HomeYellow != nil {
			stats["home_yellow_cards"] = *er.HomeYellow
		}
		if er.AwayYellow != nil {
			stats["away_yellow_cards"] = *er.AwayYellow
		}
		if er.HomeCorners != nil {
			stats["home_corners"] = *er.HomeCorners
		}
		if er.AwayCorners != nil {
			stats["away_corners"] = *er.AwayCorners
		}
		if len(stats) > 0 {
			m["stats"] = stats
		}
	}
	return m
}

// mapPublicStatus maps the public status filter to DB statuses.
// Public vocabulary: live | upcoming | ended (+ scheduled/postponed/
// cancelled passed through). upcoming = scheduled (not started yet).
func mapPublicStatus(s string) (string, bool) {
	switch s {
	case "upcoming":
		return "scheduled", true
	case "finished":
		return "ended", true
	case "live", "scheduled", "ended", "postponed", "cancelled":
		return s, true
	default:
		return "", false
	}
}

// GET /api/v1/events?kind=&status=&date=&league=&q=
// kind: sports|esports; status: live|upcoming|ended (+passthrough);
// date: YYYY-MM-DD (start_time date); league: league id or slug;
// q: substring match on title / team names. Hidden events are excluded.
func (s *Server) PublicListEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	if kind == "" {
		kind = strings.TrimSpace(q.Get("type"))
	}
	status := strings.TrimSpace(q.Get("status"))
	date := strings.TrimSpace(q.Get("date"))
	league := strings.TrimSpace(q.Get("league"))
	if league == "" {
		league = strings.TrimSpace(q.Get("league_id"))
	}
	term := strings.TrimSpace(q.Get("q"))
	sport := strings.TrimSpace(q.Get("sport"))
	region := strings.TrimSpace(q.Get("region"))
	page, pageSize := pagination(r)

	cacheKey := fmt.Sprintf("pub:v1:events:%x", sha256.Sum256([]byte(
		fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%d|%d", kind, status, date, league, term, sport, region, page, pageSize))))
	s.writeCachedJSON(w, r, cacheKey, func() (any, int) {
		where := "WHERE COALESCE(e.hidden,false) = false"
		args := []any{}
		if kind == "sports" || kind == "esports" {
			args = append(args, kind)
			where += " AND e.kind=$" + itoa(len(args))
		}
		if status != "" {
			if mapped, ok := mapPublicStatus(status); ok {
				args = append(args, mapped)
				where += " AND e.status=$" + itoa(len(args))
			}
		}
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err == nil {
				args = append(args, date)
				where += " AND e.start_time::date=$" + itoa(len(args)) + "::date"
			}
		}
		if league != "" {
			args = append(args, league, league)
			where += " AND (e.league_id::text=$" + itoa(len(args)-1) + " OR l.slug=$" + itoa(len(args)) + ")"
		}
		if term != "" {
			args = append(args, "%"+term+"%")
			where += " AND (e.title ILIKE $" + itoa(len(args)) +
				" OR ht.name ILIKE $" + itoa(len(args)) +
				" OR at.name ILIKE $" + itoa(len(args)) + ")"
		}
		if sport != "" {
			args = append(args, sport)
			where += " AND sp.slug=$" + itoa(len(args))
		}
		if region != "" {
			args = append(args, region)
			where += " AND l.country=$" + itoa(len(args))
		}
		var total int
		if err := s.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM events e
			 LEFT JOIN leagues l ON l.id = e.league_id
			 LEFT JOIN teams ht ON ht.id = e.home_team_id
			 LEFT JOIN teams at ON at.id = e.away_team_id `+where, args...).Scan(&total); err != nil {
			return pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize}, http.StatusOK
		}
		limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
		rows, err := s.DB.Query(r.Context(), eventSelect+" "+where+
			` ORDER BY CASE WHEN e.status='live' THEN 0 WHEN e.status='scheduled' THEN 1 ELSE 2 END,
			 e.start_time ASC LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2), limitArgs...)
		if err != nil {
			return pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize}, http.StatusOK
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			er, err := scanEventRow(rows)
			if err != nil {
				continue
			}
			items = append(items, eventToMap(er, false))
		}
		return pageOut{Items: items, Total: total, Page: page, PageSize: pageSize}, http.StatusOK
	})
}

// GET /api/v1/events/{id} — detail: full-time / stats / history / details.
// History = past ended meetings between the same two teams (either order).
func (s *Server) PublicGetEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cacheKey := "pub:v1:event:" + id
	s.writeCachedJSON(w, r, cacheKey, func() (any, int) {
		er, err := scanEventRowSingle(s.DB.QueryRow(r.Context(), eventSelect+" WHERE e.id=$1", id))
		if err != nil {
			return nil, http.StatusNotFound
		}
		m := eventToMap(er, true)
		// Latest odds inline (same shape as /odds, may be empty).
		m["odds"] = s.latestOdds(r.Context(), id)
		// History: previous ended meetings of the same pair.
		if er.HomeTeamID != nil && er.AwayTeamID != nil {
			rows, err := s.DB.Query(r.Context(), eventSelect+`
				WHERE e.id <> $1 AND e.status='ended'
				  AND ((e.home_team_id=$2 AND e.away_team_id=$3)
				    OR (e.home_team_id=$3 AND e.away_team_id=$2))
				ORDER BY e.start_time DESC LIMIT 5`, id, *er.HomeTeamID, *er.AwayTeamID)
			if err == nil {
				defer rows.Close()
				hist := []map[string]any{}
				for rows.Next() {
					hr, err := scanEventRow(rows)
					if err != nil {
						continue
					}
					hist = append(hist, eventToMap(hr, false))
				}
				if len(hist) > 0 {
					m["history"] = hist
				}
			}
		}
		return m, http.StatusOK
	})
}

// latestOdds returns the newest snapshot per (market, selection) for an
// event, with provider name, observed_at and the 10-minute stale flag.
// Empty when the event has no odds — never invented.
func (s *Server) latestOdds(ctx context.Context, eventID string) []map[string]any {
	rows, err := s.DB.Query(ctx,
		`SELECT DISTINCT ON (o.market_id, o.selection)
		        o.id, m.id, m.name, COALESCE(m.market_type,''),
		        o.selection, o.decimal_odds,
		        COALESCE(dp.name, ''), o.observed_at
		 FROM odds_snapshots o
		 JOIN markets m ON m.id = o.market_id
		 LEFT JOIN data_providers dp ON dp.id = o.provider_id
		 WHERE m.event_id=$1
		 ORDER BY o.market_id, o.selection, o.observed_at DESC`, eventID)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var oid, marketID, marketName, marketType, selection, provider string
		var odds float64
		var observed time.Time
		if err := rows.Scan(&oid, &marketID, &marketName, &marketType, &selection, &odds, &provider, &observed); err != nil {
			continue
		}
		stale := time.Since(observed) > 10*time.Minute
		item := map[string]any{
			"id": oid, "market_id": marketID, "market": marketName,
			"selection": selection, "odds": odds,
			"observed_at": observed, "is_stale": stale,
			"status": map[bool]string{true: "expired", false: "valid"}[stale],
		}
		if marketType != "" {
			item["market_type"] = marketType
		}
		if provider != "" {
			item["provider"] = provider
		}
		out = append(out, item)
	}
	return out
}

// GET /api/v1/events/{id}/odds — odds with source, update time and validity.
func (s *Server) PublicEventOdds(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cacheKey := "pub:v1:odds:" + id
	s.writeCachedJSON(w, r, cacheKey, func() (any, int) {
		var exists bool
		if err := s.DB.QueryRow(r.Context(),
			`SELECT EXISTS(SELECT 1 FROM events WHERE id=$1)`, id).Scan(&exists); err != nil || !exists {
			return nil, http.StatusNotFound
		}
		return map[string]any{"event_id": id, "items": s.latestOdds(r.Context(), id)}, http.StatusOK
	})
}

// GET /api/v1/leagues?kind= — public league list (empty when none).
func (s *Server) PublicListLeagues(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	page, pageSize := pagination(r)
	cacheKey := fmt.Sprintf("pub:v1:leagues:%s:%d:%d", kind, page, pageSize)
	s.writeCachedJSON(w, r, cacheKey, func() (any, int) {
		where := ""
		args := []any{pageSize, offset(page, pageSize)}
		if kind == "sports" || kind == "esports" {
			where = "WHERE sp.kind=$3"
			args = append(args, kind)
		}
		rows, err := s.DB.Query(r.Context(),
			`SELECT l.id, l.slug, l.name, COALESCE(l.country,''), COALESCE(l.logo_url,''),
			        sp.slug, sp.kind
			 FROM leagues l JOIN sports sp ON sp.id = l.sport_id `+where+`
			 ORDER BY l.name LIMIT $1 OFFSET $2`, args...)
		if err != nil {
			return pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize}, http.StatusOK
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var lid, slug, name, country, logo, sportSlug, sportKind string
			if err := rows.Scan(&lid, &slug, &name, &country, &logo, &sportSlug, &sportKind); err == nil {
				item := map[string]any{
					"id": lid, "slug": slug, "name": name,
					"sport": sportSlug, "kind": sportKind,
				}
				if country != "" {
					item["country"] = country
				}
				if logo != "" {
					item["logo_url"] = logo
				}
				items = append(items, item)
			}
		}
		var total int
		if kind == "sports" || kind == "esports" {
			_ = s.DB.QueryRow(r.Context(),
				`SELECT COUNT(*) FROM leagues l JOIN sports sp ON sp.id=l.sport_id WHERE sp.kind=$1`, kind).Scan(&total)
		} else {
			_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM leagues`).Scan(&total)
		}
		return pageOut{Items: items, Total: total, Page: page, PageSize: pageSize}, http.StatusOK
	})
}

// GET /api/v1/providers/status — provider states + last update time.
// No providers configured -> items [] + status "not_configured".
// The "framework" object reports the odds-provider adapter state
// (internal/ingest/provider): without ODDS_API_KEY it is
// not_configured, and no odds/scores are served from anywhere else.
func (s *Server) PublicProvidersStatus(w http.ResponseWriter, r *http.Request) {
	cacheKey := "pub:v1:providers"
	s.writeCachedJSON(w, r, cacheKey, func() (any, int) {
		rows, err := s.DB.Query(r.Context(),
			`SELECT id, slug, name, kind, COALESCE(status,'unknown'), last_success_at, updated_at
			 FROM data_providers ORDER BY name`)
		if err != nil {
			return map[string]any{"status": "not_configured", "items": []any{}}, http.StatusOK
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var pid, slug, name, kind, status string
			var lastOK, updated *time.Time
			if err := rows.Scan(&pid, &slug, &name, &kind, &status, &lastOK, &updated); err == nil {
				item := map[string]any{
					"id": pid, "slug": slug, "name": name, "kind": kind, "status": status,
				}
				if lastOK != nil {
					item["last_success_at"] = *lastOK
				}
				if updated != nil {
					item["updated_at"] = *updated
				}
				items = append(items, item)
			}
		}
		overall := "not_configured"
		if len(items) > 0 {
			overall = "configured"
		}
		framework := map[string]any{"name": "noop", "configured": false, "reason": "no data provider configured"}
		if s.Provider != nil {
			st := s.Provider.Status()
			framework = map[string]any{"name": st.Name, "configured": st.Configured, "reason": st.Reason}
		}
		return map[string]any{"status": overall, "items": items, "framework": framework}, http.StatusOK
	})
}

// GET /api/v1/ws-status — Phase 4: reuse the honest status endpoint.
// This backend runs no WebSocket server, so it reports not_connected
// instead of faking a live connection. Live updates on the user web
// therefore run over real API polling (30s), stated on the page.
func (s *Server) PublicWSStatus(w http.ResponseWriter, r *http.Request) {
	s.WSStatus(w, r)
}
