package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// GET /events?type=&status=&league_id=
func (s *Server) ListEvents(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	typ := strings.TrimSpace(r.URL.Query().Get("type"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	leagueID := strings.TrimSpace(r.URL.Query().Get("league_id"))
	where := "WHERE 1=1"
	args := []any{}
	if typ != "" {
		args = append(args, typ)
		where += " AND kind=$" + itoa(len(args))
	}
	if status != "" {
		args = append(args, status)
		where += " AND status=$" + itoa(len(args))
	}
	if leagueID != "" {
		args = append(args, leagueID)
		where += " AND league_id=$" + itoa(len(args))
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM events `+where, args...).Scan(&total); err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	limitArgs := append(append([]any{}, args...), pageSize, offset(page, pageSize))
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(title,''), kind, COALESCE(status,''), league_id,
		        home_team_id, away_team_id, start_time,
		        COALESCE(featured,false), COALESCE(hidden,false), created_at
		 FROM events `+where+` ORDER BY start_time DESC NULLS LAST, created_at DESC
		 LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2), limitArgs...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, title, typ, status string
		var leagueID, homeID, awayID, startsAt, createdAt any
		var featured, hidden bool
		if err := rows.Scan(&id, &title, &typ, &status, &leagueID, &homeID, &awayID, &startsAt, &featured, &hidden, &createdAt); err == nil {
			items = append(items, map[string]any{
				"id": id, "title": title, "type": typ, "status": status,
				"league_id": leagueID, "home_team_id": homeID, "away_team_id": awayID,
				"starts_at": startsAt, "featured": featured, "hidden": hidden, "created_at": createdAt})
		}
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type eventReq struct {
	Title      string `json:"title"`
	Type       string `json:"type"` // sports | esports
	Status     string `json:"status"`
	LeagueID   string `json:"league_id"`
	HomeTeamID string `json:"home_team_id"`
	AwayTeamID string `json:"away_team_id"`
	StartsAt   string `json:"starts_at"` // RFC3339, optional
	Featured   *bool  `json:"featured"`
	Hidden     *bool  `json:"hidden"`
}

// POST /events
func (s *Server) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var req eventReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Title) == "" || (req.Type != "sports" && req.Type != "esports") {
		writeErr(w, http.StatusBadRequest, "bad_request", "title 必填，type 必须是 sports 或 esports")
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "scheduled"
	}
	if status != "scheduled" && status != "live" && status != "ended" && status != "postponed" && status != "cancelled" {
		writeErr(w, http.StatusBadRequest, "bad_request", "status 非法")
		return
	}
	// start_time is NOT NULL in migration 00008, so starts_at is required.
	if strings.TrimSpace(req.StartsAt) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "starts_at 必填（RFC3339 时间）")
		return
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.StartsAt))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "starts_at 必须是 RFC3339 时间")
		return
	}
	var id string
	err = s.DB.QueryRow(r.Context(),
		`INSERT INTO events (title, kind, status, league_id, home_team_id, away_team_id, start_time, featured, hidden)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		req.Title, req.Type, status, nullIfEmpty(req.LeagueID),
		nullIfEmpty(req.HomeTeamID), nullIfEmpty(req.AwayTeamID), startsAt,
		boolVal(req.Featured), boolVal(req.Hidden)).Scan(&id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建赛事失败")
		return
	}
	auditWrite(r.Context(), s, r, "events.create", "event", id, map[string]any{"title": req.Title, "type": req.Type})
	s.invalidatePublicCache(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// PATCH /events/{id} — partial update via a JSON object of allowed fields.
func (s *Server) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var raw map[string]json.RawMessage
	if !decodeJSON(w, r, &raw) {
		return
	}
	// API field names stay type/starts_at; DB columns are kind/start_time.
	allowed := map[string]string{
		"title": "title", "type": "kind", "status": "status",
		"league_id": "league_id", "home_team_id": "home_team_id",
		"away_team_id": "away_team_id", "starts_at": "start_time",
		"featured": "featured", "hidden": "hidden",
	}
	setParts := []string{}
	args := []any{}
	for k, col := range allowed {
		v, ok := raw[k]
		if !ok {
			continue
		}
		var str string
		var b bool
		if k == "featured" || k == "hidden" {
			if err := json.Unmarshal(v, &b); err != nil {
				continue
			}
			args = append(args, b)
		} else {
			if err := json.Unmarshal(v, &str); err != nil {
				continue
			}
			args = append(args, nullIfEmpty(str))
		}
		setParts = append(setParts, col+"=$"+itoa(len(args)))
	}
	if len(setParts) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "没有可更新的字段")
		return
	}
	args = append(args, id)
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE events SET `+strings.Join(setParts, ", ")+`, updated_at=now() WHERE id=$`+itoa(len(args)), args...)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "赛事不存在")
		return
	}
	auditWrite(r.Context(), s, r, "events.update", "event", id, nil)
	s.invalidatePublicCache(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

type visibilityReq struct {
	Featured *bool `json:"featured"`
	Hidden   *bool `json:"hidden"`
}

// POST /events/{id}/visibility {featured,hidden}
func (s *Server) SetEventVisibility(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req visibilityReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Featured == nil && req.Hidden == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "featured 或 hidden 至少传一个")
		return
	}
	setParts := []string{}
	args := []any{}
	if req.Featured != nil {
		args = append(args, *req.Featured)
		setParts = append(setParts, "featured=$"+itoa(len(args)))
	}
	if req.Hidden != nil {
		args = append(args, *req.Hidden)
		setParts = append(setParts, "hidden=$"+itoa(len(args)))
	}
	args = append(args, id)
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE events SET `+strings.Join(setParts, ", ")+`, updated_at=now() WHERE id=$`+itoa(len(args)), args...)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "赛事不存在")
		return
	}
	auditWrite(r.Context(), s, r, "events.visibility", "event", id,
		map[string]any{"featured": req.Featured, "hidden": req.Hidden})
	s.invalidatePublicCache(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// GET /leagues
func (s *Server) ListLeagues(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, name, sport_id, COALESCE(country,''), created_at
		 FROM leagues ORDER BY name LIMIT $1 OFFSET $2`, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, country string
		var sportID any
		var created any
		if err := rows.Scan(&id, &name, &sportID, &country, &created); err == nil {
			items = append(items, map[string]any{"id": id, "name": name, "sport_id": sportID, "country": country, "created_at": created})
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM leagues`).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /leagues — migration 00008 requires sport_id and slug (both NOT NULL).
func (s *Server) CreateLeague(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		SportID string `json:"sport_id"`
		Slug    string `json:"slug"`
		Country string `json:"country"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.SportID) == "" || strings.TrimSpace(req.Slug) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "name、sport_id、slug 必填")
		return
	}
	var id string
	if err := s.DB.QueryRow(r.Context(),
		`INSERT INTO leagues (sport_id, slug, name, country) VALUES ($1,$2,$3,$4) RETURNING id`,
		req.SportID, strings.TrimSpace(req.Slug), req.Name, nullIfEmpty(req.Country)).Scan(&id); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建联赛失败")
		return
	}
	auditWrite(r.Context(), s, r, "leagues.create", "league", id, map[string]any{"name": req.Name})
	s.invalidatePublicCache(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// GET /teams
func (s *Server) ListTeams(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r)
	leagueID := strings.TrimSpace(r.URL.Query().Get("league_id"))
	where := ""
	args := []any{pageSize, offset(page, pageSize)}
	if leagueID != "" {
		where = "WHERE league_id=$3"
		args = append(args, leagueID)
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, name, league_id, created_at FROM teams `+where+` ORDER BY name LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name string
		var lid, created any
		if err := rows.Scan(&id, &name, &lid, &created); err == nil {
			items = append(items, map[string]any{"id": id, "name": name, "league_id": lid, "created_at": created})
		}
	}
	var total int
	if leagueID != "" {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM teams WHERE league_id=$1`, leagueID).Scan(&total)
	} else {
		_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM teams`).Scan(&total)
	}
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// POST /teams — migration 00008 requires kind (sports|esports, NOT NULL).
func (s *Server) CreateTeam(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		LeagueID string `json:"league_id"`
		Kind     string `json:"kind"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "name 必填")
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
		`INSERT INTO teams (league_id, name, kind) VALUES ($1,$2,$3) RETURNING id`,
		nullIfEmpty(req.LeagueID), req.Name, kind).Scan(&id); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建队伍失败")
		return
	}
	auditWrite(r.Context(), s, r, "teams.create", "team", id, map[string]any{"name": req.Name})
	s.invalidatePublicCache(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func boolVal(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}
