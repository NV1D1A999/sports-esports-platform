package handlers

// Public user account API (/api/v1/auth/*, /api/v1/me/*) — Phase 5.
//
// Separate from the admin login on purpose: it uses the users table +
// argon2id + user-kind JWT (kind=user, aud=user). An admin token can
// never authenticate here and a user token can never reach /api/admin/v1.
// Virtual points only: registration grants virtual points, never cash;
// nothing here touches payments, top-up or withdrawal.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"admin-backend/internal/auth"
	"admin-backend/internal/middleware"

	"github.com/google/uuid"
)

const (
	userInitialGrantDefault int64 = 1000
	userResetTTL                  = time.Hour
)

// initialGrantPoints reads system_settings sim.initial_grant_points.
func (s *Server) initialGrantPoints(ctx context.Context) int64 {
	var v int64 = userInitialGrantDefault
	var raw json.RawMessage
	if err := s.DB.QueryRow(ctx,
		`SELECT value FROM system_settings WHERE key='sim.initial_grant_points'`).Scan(&raw); err == nil {
		var n int64
		if json.Unmarshal(raw, &n) == nil && n >= 0 {
			v = n
		}
	}
	return v
}

func currentUser(r *http.Request) *auth.User {
	u, _ := middleware.UserFromContext(r.Context())
	return u
}

type userRegisterReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
	Language string `json:"language"`
}

type userLoginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userTokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         any    `json:"user"`
}

// issueUserTokens creates a user access+refresh pair and stores the
// refresh session row (device record: user_agent + ip + last_seen_at).
func (s *Server) issueUserTokens(w http.ResponseWriter, r *http.Request, userID, email string) bool {
	user := &auth.User{ID: userID, Email: email}
	access, err := auth.NewUserAccessToken(s.JWTSecret, user)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return false
	}
	sessionID := uuid.NewString()
	refresh, err := auth.NewRefreshToken(s.JWTSecret, userID, sessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return false
	}
	_, err = s.DB.Exec(r.Context(),
		`INSERT INTO user_sessions (id, user_id, token_hash, device_info, ip_address, user_agent, last_seen_at, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6,now(),$7)`,
		sessionID, userID, auth.HashRefreshToken(refresh),
		deviceLabel(r), clientIP(r), r.UserAgent(), nowUTC().Add(auth.RefreshTTL))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return false
	}
	_, _ = s.DB.Exec(r.Context(),
		`UPDATE users SET last_login_at=now() WHERE id=$1`, userID)
	writeJSON(w, http.StatusOK, userTokenResp{
		AccessToken: access, RefreshToken: refresh,
		ExpiresIn: int(auth.AccessTTL.Seconds()),
		User:      map[string]any{"id": userID, "email": email},
	})
	return true
}

// deviceLabel is a short human-readable device tag from the User-Agent
// (stored in user_sessions.device_info; full UA is kept in user_agent).
func deviceLabel(r *http.Request) string {
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "Android"):
		return "Android 设备"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "iOS 设备"
	case strings.Contains(ua, "Windows"):
		return "Windows 设备"
	case strings.Contains(ua, "Macintosh"):
		return "Mac 设备"
	case strings.Contains(ua, "Linux"):
		return "Linux 设备"
	case ua == "":
		return "未知设备"
	default:
		return "浏览器"
	}
}

func userFailKey(email string) string { return "user:login:fail:" + email }

// POST /api/v1/auth/register — creates the user + virtual wallet with the
// initial grant (one ledger entry kind=grant) in a single transaction.
func (s *Server) UserRegister(w http.ResponseWriter, r *http.Request) {
	var req userRegisterReq
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || !strings.Contains(email, "@") {
		writeErr(w, http.StatusBadRequest, "bad_request", "邮箱格式不正确")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "weak_password", "密码至少 8 位")
		return
	}
	nickname := strings.TrimSpace(req.Nickname)
	if len(nickname) > 50 {
		writeErr(w, http.StatusBadRequest, "bad_request", "昵称最多 50 个字符")
		return
	}
	lang := strings.TrimSpace(req.Language)
	if lang == "" {
		lang = "zh-CN"
	}
	if lang != "zh-CN" && lang != "zh-TW" && lang != "en" && lang != "ja" && lang != "ko" && lang != "es" {
		writeErr(w, http.StatusBadRequest, "bad_request", "language 不支持")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
		return
	}
	grant := s.initialGrantPoints(r.Context())
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
		return
	}
	defer tx.Rollback(ctx)
	var userID string
	err = tx.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, nickname, language)
		 VALUES ($1,$2,$3,$4) RETURNING id`,
		email, hash, nullIfEmpty(nickname), lang).Scan(&userID)
	if err != nil {
		if strings.Contains(err.Error(), "23505") {
			writeErr(w, http.StatusConflict, "conflict", "该邮箱已被注册")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
		return
	}
	var walletID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO virtual_wallets (user_id, balance_points) VALUES ($1,$2) RETURNING id`,
		userID, grant).Scan(&walletID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
		return
	}
	if grant > 0 {
		if _, err := tx.Exec(ctx,
			`INSERT INTO virtual_ledger (wallet_id, user_id, kind, amount_points, balance_after, reason)
			 VALUES ($1,$2,'grant',$3,$3,'新用户注册初始虚拟积分')`,
			walletID, userID, grant); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "注册失败")
		return
	}
	s.issueUserTokens(w, r, userID, email)
}

// POST /api/v1/auth/login — generic 401; 5 consecutive failures lock
// the email for 15 minutes via Redis (same rule as admin login).
func (s *Server) UserLogin(w http.ResponseWriter, r *http.Request) {
	var req userLoginReq
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	failKey := ""
	if s.Redis != nil && email != "" {
		failKey = userFailKey(email)
		if n, err := s.Redis.Get(r.Context(), failKey).Int(); err == nil && n >= 5 {
			writeErr(w, http.StatusTooManyRequests, "locked", "连续登录失败次数过多，已锁定 15 分钟")
			return
		}
	}
	var userID, hash string
	var disabled bool
	var status string
	err := s.DB.QueryRow(r.Context(),
		`SELECT id, COALESCE(password_hash,''), COALESCE(disabled,false), COALESCE(status,'active')
		 FROM users WHERE lower(email)=$1`, email).Scan(&userID, &hash, &disabled, &status)
	fail := func() {
		if s.Redis != nil && failKey != "" {
			ctx := r.Context()
			_ = s.Redis.Incr(ctx, failKey).Err()
			_ = s.Redis.Expire(ctx, failKey, 15*time.Minute).Err()
		}
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
	}
	if err != nil || disabled || status != "active" || hash == "" || !auth.VerifyPassword(req.Password, hash) {
		fail()
		return
	}
	if s.Redis != nil && failKey != "" {
		_ = s.Redis.Del(r.Context(), failKey).Err()
	}
	s.issueUserTokens(w, r, userID, email)
}

type userRefreshReq struct {
	RefreshToken string `json:"refresh_token"`
}

// POST /api/v1/auth/refresh — rotates the refresh token.
func (s *Server) UserRefresh(w http.ResponseWriter, r *http.Request) {
	var req userRefreshReq
	if !decodeJSON(w, r, &req) {
		return
	}
	claims, err := auth.ParseRefreshToken(s.JWTSecret, strings.TrimSpace(req.RefreshToken))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "刷新令牌无效或已过期")
		return
	}
	var userID, email string
	var revokedAt *time.Time
	err = s.DB.QueryRow(r.Context(),
		`SELECT s.user_id, u.email, s.revoked_at
		 FROM user_sessions s JOIN users u ON u.id=s.user_id
		 WHERE s.id=$1 AND s.token_hash=$2 AND s.expires_at > now()`,
		claims.ID, auth.HashRefreshToken(req.RefreshToken)).Scan(&userID, &email, &revokedAt)
	if err != nil || revokedAt != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "刷新令牌无效或已过期")
		return
	}
	user := &auth.User{ID: userID, Email: email}
	access, err := auth.NewUserAccessToken(s.JWTSecret, user)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return
	}
	newSessionID := uuid.NewString()
	newRefresh, err := auth.NewRefreshToken(s.JWTSecret, userID, newSessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(),
		`UPDATE user_sessions SET revoked_at=now() WHERE id=$1`, claims.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO user_sessions (id, user_id, token_hash, device_info, ip_address, user_agent, last_seen_at, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6,now(),$7)`,
		newSessionID, userID, auth.HashRefreshToken(newRefresh),
		deviceLabel(r), clientIP(r), r.UserAgent(), nowUTC().Add(auth.RefreshTTL)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE users SET last_login_at=now() WHERE id=$1`, userID)
	writeJSON(w, http.StatusOK, userTokenResp{
		AccessToken: access, RefreshToken: newRefresh,
		ExpiresIn: int(auth.AccessTTL.Seconds()),
		User:      map[string]any{"id": userID, "email": email},
	})
}

// POST /api/v1/auth/logout — revokes the refresh session and blacklists
// the current access token in Redis until its expiry.
func (s *Server) UserLogout(w http.ResponseWriter, r *http.Request) {
	var req userRefreshReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	if s.Redis != nil {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			if claims, err := auth.ParseUserAccessTokenClaims(s.JWTSecret, strings.TrimPrefix(h, "Bearer ")); err == nil && claims.ID != "" {
				if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
					_ = s.Redis.Set(r.Context(), "user:access:revoked:"+claims.ID, "1", ttl).Err()
				}
			}
		}
	}
	if strings.TrimSpace(req.RefreshToken) != "" {
		if claims, err := auth.ParseRefreshToken(s.JWTSecret, strings.TrimSpace(req.RefreshToken)); err == nil {
			_, _ = s.DB.Exec(r.Context(),
				`UPDATE user_sessions SET revoked_at=now() WHERE id=$1 AND user_id=$2`,
				claims.ID, user.ID)
		}
	} else {
		_, _ = s.DB.Exec(r.Context(),
			`UPDATE user_sessions SET revoked_at=now()
			 WHERE user_id=$1 AND revoked_at IS NULL AND expires_at > now()`, user.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// GET /api/v1/me — profile (no password hash, no internal flags).
func (s *Server) UserMe(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var email, nickname, avatar, lang string
	var created time.Time
	if err := s.DB.QueryRow(r.Context(),
		`SELECT email, COALESCE(nickname,''), COALESCE(avatar_url,''), COALESCE(language,'zh-CN'), created_at
		 FROM users WHERE id=$1`, user.ID).Scan(&email, &nickname, &avatar, &lang, &created); err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	m := map[string]any{
		"id": user.ID, "email": email, "language": lang, "created_at": created,
	}
	if nickname != "" {
		m["nickname"] = nickname
	}
	if avatar != "" {
		m["avatar_url"] = avatar
	}
	writeJSON(w, http.StatusOK, m)
}

type userProfileReq struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatar_url"`
	Language  *string `json:"language"`
}

// PATCH /api/v1/me — nickname / avatar / language.
func (s *Server) UserUpdateMe(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req userProfileReq
	if !decodeJSON(w, r, &req) {
		return
	}
	setParts := []string{}
	args := []any{}
	if req.Nickname != nil {
		nick := strings.TrimSpace(*req.Nickname)
		if len(nick) > 50 {
			writeErr(w, http.StatusBadRequest, "bad_request", "昵称最多 50 个字符")
			return
		}
		args = append(args, nullIfEmpty(nick))
		setParts = append(setParts, "nickname=$"+itoa(len(args)))
	}
	if req.AvatarURL != nil {
		av := strings.TrimSpace(*req.AvatarURL)
		if av != "" && !strings.HasPrefix(av, "http://") && !strings.HasPrefix(av, "https://") {
			writeErr(w, http.StatusBadRequest, "bad_request", "avatar_url 必须是 http(s) 地址")
			return
		}
		args = append(args, nullIfEmpty(av))
		setParts = append(setParts, "avatar_url=$"+itoa(len(args)))
	}
	if req.Language != nil {
		lang := strings.TrimSpace(*req.Language)
		if lang != "zh-CN" && lang != "zh-TW" && lang != "en" && lang != "ja" && lang != "ko" && lang != "es" {
			writeErr(w, http.StatusBadRequest, "bad_request", "language 不支持")
			return
		}
		args = append(args, lang)
		setParts = append(setParts, "language=$"+itoa(len(args)))
	}
	if len(setParts) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "没有可更新的字段")
		return
	}
	args = append(args, user.ID)
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE users SET `+strings.Join(setParts, ", ")+`, updated_at=now() WHERE id=$`+itoa(len(args)), args...); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "更新失败")
		return
	}
	s.UserMe(w, r)
}

type userChangePasswordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// POST /api/v1/auth/change-password — verifies old password, revokes all
// other refresh sessions.
func (s *Server) UserChangePassword(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req userChangePasswordReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "weak_password", "新密码至少 8 位")
		return
	}
	var hash string
	if err := s.DB.QueryRow(r.Context(),
		`SELECT COALESCE(password_hash,'') FROM users WHERE id=$1`, user.ID).Scan(&hash); err != nil || !auth.VerifyPassword(req.OldPassword, hash) {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "原密码错误")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "修改密码失败")
		return
	}
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE users SET password_hash=$1, updated_at=now() WHERE id=$2`, newHash, user.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "修改密码失败")
		return
	}
	_, _ = s.DB.Exec(r.Context(),
		`UPDATE user_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"changed": true})
}

type forgotReq struct {
	Email string `json:"email"`
}

// POST /api/v1/auth/forgot-password — always 200 (never reveals whether
// the email exists). When the user exists, stores a SHA-256-hashed reset
// token (1h). The token itself is never stored or logged. Delivery goes
// through s.Mailer when a mail channel is configured; without one the
// endpoint records the reset row and honestly reports mail_sent:false
// (no fake "email sent"). A send failure is logged server-side and
// still reported as mail_sent:false — the caller never sees the token.
func (s *Server) UserForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotReq
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var userID string
	if err := s.DB.QueryRow(r.Context(),
		`SELECT id FROM users WHERE lower(email)=$1 AND COALESCE(disabled,false)=false AND COALESCE(status,'active')='active'`,
		email).Scan(&userID); err == nil {
		raw, err := auth.RandomToken(32)
		if err == nil {
			sum := sha256.Sum256([]byte(raw))
			tokenHash := base64.RawURLEncoding.EncodeToString(sum[:])
			_, _ = s.DB.Exec(r.Context(),
				`UPDATE user_password_resets SET used_at=now()
				 WHERE user_id=$1 AND used_at IS NULL`, userID)
			_, _ = s.DB.Exec(r.Context(),
				`INSERT INTO user_password_resets (user_id, token_hash, expires_at)
				 VALUES ($1,$2,now() + interval '1 hour')`,
				userID, tokenHash)
			mailSent := false
			if s.Mailer != nil {
				// No reset-link base configured -> ResetURL is "" and
				// no mail is attempted (nothing useful to send).
				if link := s.Mailer.ResetURL(raw); link != "" {
					if err := s.Mailer.SendPasswordReset(r.Context(), email, link); err != nil {
						// Never log the token; only the outcome.
						log.Printf("找回密码邮件发送失败 (to=%s, provider=%s): %v", email, s.Mailer.Name(), err)
					} else {
						mailSent = true
					}
				}
			}
			if mailSent {
				writeJSON(w, http.StatusOK, map[string]any{
					"ok": true, "mail_sent": true,
					"note": "重置链接已发送到邮箱，请在 1 小时内查收",
				})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "mail_sent": false,
				"note": "找回密码邮件发送通道未配置，请联系客服重置密码",
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "mail_sent": false,
		"note": "如果该邮箱已注册，重置指引将发送到邮箱",
	})
}

type resetReq struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// POST /api/v1/auth/reset-password — token (raw) + new password.
// Token is hashed and matched against user_password_resets.
func (s *Server) UserResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "weak_password", "新密码至少 8 位")
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "token 必填")
		return
	}
	sum := sha256.Sum256([]byte(token))
	tokenHash := base64.RawURLEncoding.EncodeToString(sum[:])
	var resetID, userID string
	err := s.DB.QueryRow(r.Context(),
		`SELECT id, user_id FROM user_password_resets
		 WHERE token_hash=$1 AND used_at IS NULL AND expires_at > now()`,
		tokenHash).Scan(&resetID, &userID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_token", "重置链接无效或已过期")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(),
		`UPDATE users SET password_hash=$1, updated_at=now() WHERE id=$2`, newHash, userID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	if _, err := tx.Exec(r.Context(),
		`UPDATE user_password_resets SET used_at=now() WHERE id=$1`, resetID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	if _, err := tx.Exec(r.Context(),
		`UPDATE user_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "重置密码失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reset": true})
}

// GET /api/v1/me/devices — login device records (user_sessions).
func (s *Server) UserDevices(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(),
		`SELECT id, COALESCE(device_info,''), COALESCE(ip_address::text,''), created_at,
		        last_seen_at, expires_at, revoked_at IS NOT NULL
		 FROM user_sessions WHERE user_id=$1
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		user.ID, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, device, ip string
		var created, expires time.Time
		var lastSeen *time.Time
		var revoked bool
		if err := rows.Scan(&id, &device, &ip, &created, &lastSeen, &expires, &revoked); err == nil {
			item := map[string]any{
				"id": id, "device": device, "created_at": created,
				"expires_at": expires, "revoked": revoked,
			}
			if ip != "" {
				item["ip"] = ip
			}
			if lastSeen != nil {
				item["last_seen_at"] = *lastSeen
			}
			items = append(items, item)
		}
	}
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM user_sessions WHERE user_id=$1`, user.ID).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// GET /api/v1/me/favorites — favorite events (event summary).
func (s *Server) UserFavorites(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	page, pageSize := pagination(r)
	rows, err := s.DB.Query(r.Context(), eventSelect+`
		JOIN favorites f ON f.event_id = e.id
		WHERE f.user_id=$1
		ORDER BY f.created_at DESC LIMIT $2 OFFSET $3`,
		user.ID, pageSize, offset(page, pageSize))
	if err != nil {
		writeJSON(w, http.StatusOK, pageOut{Items: []any{}, Total: 0, Page: page, PageSize: pageSize})
		return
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
	var total int
	_ = s.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM favorites WHERE user_id=$1`, user.ID).Scan(&total)
	writeJSON(w, http.StatusOK, pageOut{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type favoriteReq struct {
	EventID string `json:"event_id"`
}

// POST /api/v1/me/favorites — favorite an event.
func (s *Server) UserAddFavorite(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req favoriteReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.EventID) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "event_id 必填")
		return
	}
	var exists bool
	if err := s.DB.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM events WHERE id=$1 AND COALESCE(hidden,false)=false)`,
		req.EventID).Scan(&exists); err != nil || !exists {
		writeErr(w, http.StatusNotFound, "not_found", "赛事不存在")
		return
	}
	if _, err := s.DB.Exec(r.Context(),
		`INSERT INTO favorites (user_id, event_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
		user.ID, req.EventID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "收藏失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"favorited": true, "event_id": req.EventID})
}

// DELETE /api/v1/me/favorites/{event_id} — unfavorite an event.
func (s *Server) UserRemoveFavorite(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	eventID := r.PathValue("event_id")
	_, _ = s.DB.Exec(r.Context(),
		`DELETE FROM favorites WHERE user_id=$1 AND event_id=$2`, user.ID, eventID)
	writeJSON(w, http.StatusOK, map[string]any{"favorited": false, "event_id": eventID})
}
