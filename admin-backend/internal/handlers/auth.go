package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"admin-backend/internal/auth"

	"github.com/google/uuid"
)

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

type loginResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Admin        any    `json:"admin"`
}

// POST /auth/login — generic 401, never reveals whether the account exists.
// Five consecutive failures lock the account (by email) for 15 minutes via Redis.
func (s *Server) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	// Rate-limit the login endpoint per IP (applied in router too).
	failKey := ""
	if s.Redis != nil && email != "" {
		failKey = "admin:login:fail:" + email
		if n, err := s.Redis.Get(r.Context(), failKey).Int(); err == nil && n >= 5 {
			writeErr(w, http.StatusTooManyRequests, "locked", "连续登录失败次数过多，已锁定 15 分钟")
			return
		}
	}

	var adminID, hash, role string
	var disabled, totpEnabled bool
	var totpSecret *string
	err := s.DB.QueryRow(r.Context(),
		`SELECT id, password_hash, role, COALESCE(disabled,false),
		        COALESCE(totp_enabled,false), totp_secret
		 FROM admin_users WHERE lower(email)=$1`, email).
		Scan(&adminID, &hash, &role, &disabled, &totpEnabled, &totpSecret)
	// Deliberately identical failure path for unknown email / bad password /
	// disabled account, so existence is not leaked.
	fail := func() {
		if s.Redis != nil && failKey != "" {
			ctx := r.Context()
			_ = s.Redis.Incr(ctx, failKey).Err()
			_ = s.Redis.Expire(ctx, failKey, 15*time.Minute).Err()
		}
		_ = logLoginAttempt(r.Context(), s, "", email, false, r)
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
	}
	if err != nil {
		fail()
		return
	}
	if disabled || !auth.VerifyPassword(req.Password, hash) {
		fail()
		return
	}
	if totpEnabled {
		secret := ""
		if totpSecret != nil {
			secret = *totpSecret
		}
		if secret == "" || !auth.ValidateTOTP(secret, strings.TrimSpace(req.TOTPCode)) {
			fail()
			return
		}
	}
	// Success: clear failure counter, issue tokens, store revocable session.
	if s.Redis != nil && failKey != "" {
		_ = s.Redis.Del(r.Context(), failKey).Err()
	}
	admin := &auth.Admin{ID: adminID, Email: email, Role: role, TOTPEnabled: totpEnabled}
	access, err := auth.NewAccessToken(s.JWTSecret, admin)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return
	}
	sessionID := uuid.NewString()
	refresh, err := auth.NewRefreshToken(s.JWTSecret, adminID, sessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return
	}
	_, err = s.DB.Exec(r.Context(),
		`INSERT INTO admin_sessions (id, admin_id, refresh_token_hash, expires_at, ip_address, user_agent)
		 VALUES ($1,$2,$3,$4,$5,$6)`,
		sessionID, adminID, auth.HashRefreshToken(refresh),
		nowUTC().Add(auth.RefreshTTL), clientIP(r), r.UserAgent())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	_ = logLoginAttempt(r.Context(), s, adminID, email, true, r)
	writeJSON(w, http.StatusOK, loginResp{
		AccessToken: access, RefreshToken: refresh, ExpiresIn: int(auth.AccessTTL.Seconds()),
		Admin: map[string]any{"id": adminID, "email": email, "role": role, "totp_enabled": totpEnabled},
	})
}

func logLoginAttempt(ctx context.Context, s *Server, adminID, email string, success bool, r *http.Request) error {
	var id any
	if adminID != "" {
		id = adminID
	}
	_, err := s.DB.Exec(ctx,
		`INSERT INTO admin_login_logs (admin_id, email, success, ip_address, user_agent)
		 VALUES ($1,$2,$3,$4,$5)`, id, email, success, clientIP(r), r.UserAgent())
	return err
}

type refreshReq struct {
	RefreshToken string `json:"refresh_token"`
}

// POST /auth/refresh — rotates the refresh token; old session row is revoked.
func (s *Server) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	if !decodeJSON(w, r, &req) {
		return
	}
	claims, err := auth.ParseRefreshToken(s.JWTSecret, strings.TrimSpace(req.RefreshToken))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "刷新令牌无效或已过期")
		return
	}
	var adminID, email, role string
	var revokedAt *time.Time
	err = s.DB.QueryRow(r.Context(),
		`SELECT s.admin_id, u.email, u.role, s.revoked_at
		 FROM admin_sessions s JOIN admin_users u ON u.id=s.admin_id
		 WHERE s.id=$1 AND s.refresh_token_hash=$2 AND s.expires_at > now()`,
		claims.ID, auth.HashRefreshToken(req.RefreshToken)).Scan(&adminID, &email, &role, &revokedAt)
	if err != nil || revokedAt != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "刷新令牌无效或已过期")
		return
	}
	admin := &auth.Admin{ID: adminID, Email: email, Role: role}
	access, err := auth.NewAccessToken(s.JWTSecret, admin)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "签发令牌失败")
		return
	}
	newSessionID := uuid.NewString()
	newRefresh, err := auth.NewRefreshToken(s.JWTSecret, adminID, newSessionID)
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
		`UPDATE admin_sessions SET revoked_at=now() WHERE id=$1`, claims.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO admin_sessions (id, admin_id, refresh_token_hash, expires_at, ip_address, user_agent)
		 VALUES ($1,$2,$3,$4,$5,$6)`,
		newSessionID, adminID, auth.HashRefreshToken(newRefresh),
		nowUTC().Add(auth.RefreshTTL), clientIP(r), r.UserAgent()); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建会话失败")
		return
	}
	writeJSON(w, http.StatusOK, loginResp{
		AccessToken: access, RefreshToken: newRefresh, ExpiresIn: int(auth.AccessTTL.Seconds()),
		Admin: map[string]any{"id": adminID, "email": email, "role": role},
	})
}

// POST /auth/logout — revokes the refresh token (best effort on bad input)
// and blacklists the current access token in Redis so it stops working
// immediately instead of lingering until its 15-minute expiry (case 6).
func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	// Logout tolerates an empty/missing body: revoke by access token instead.
	_ = json.NewDecoder(r.Body).Decode(&req)
	admin := currentAdmin(r)
	if admin == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	if s.Redis != nil {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			if claims, err := auth.ParseAccessTokenClaims(s.JWTSecret, strings.TrimPrefix(h, "Bearer ")); err == nil && claims.ID != "" {
				if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
					_ = s.Redis.Set(r.Context(), "admin:access:revoked:"+claims.ID, "1", ttl).Err()
				}
			}
		}
	}
	if strings.TrimSpace(req.RefreshToken) != "" {
		if claims, err := auth.ParseRefreshToken(s.JWTSecret, strings.TrimSpace(req.RefreshToken)); err == nil {
			_, _ = s.DB.Exec(r.Context(),
				`UPDATE admin_sessions SET revoked_at=now() WHERE id=$1 AND admin_id=$2`,
				claims.ID, admin.ID)
		}
	} else {
		_, _ = s.DB.Exec(r.Context(),
			`UPDATE admin_sessions SET revoked_at=now()
			 WHERE admin_id=$1 AND revoked_at IS NULL AND expires_at > now()`, admin.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// GET /auth/me
func (s *Server) Me(w http.ResponseWriter, r *http.Request) {
	admin := currentAdmin(r)
	if admin == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": admin.ID, "email": admin.Email, "role": admin.Role, "totp_enabled": admin.TOTPEnabled,
	})
}

// POST /auth/totp/setup — returns otpauth URL + secret exactly once.
// The secret is stored un-enabled; it only becomes active after verify.
func (s *Server) TOTPSetup(w http.ResponseWriter, r *http.Request) {
	admin := currentAdmin(r)
	if admin == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	if admin.TOTPEnabled {
		writeErr(w, http.StatusConflict, "totp_already_enabled", "TOTP 已启用")
		return
	}
	secret, url, err := auth.GenerateTOTPKey(admin.Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "生成 TOTP 失败")
		return
	}
	_, err = s.DB.Exec(r.Context(),
		`UPDATE admin_users SET totp_secret=$1 WHERE id=$2`, secret, admin.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存 TOTP 密钥失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_url": url})
}

type totpVerifyReq struct {
	Code string `json:"code"`
}

// POST /auth/totp/verify — enables TOTP after a valid code.
func (s *Server) TOTPVerify(w http.ResponseWriter, r *http.Request) {
	admin := currentAdmin(r)
	if admin == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req totpVerifyReq
	if !decodeJSON(w, r, &req) {
		return
	}
	var secret *string
	err := s.DB.QueryRow(r.Context(),
		`SELECT totp_secret FROM admin_users WHERE id=$1`, admin.ID).Scan(&secret)
	if err != nil || secret == nil || *secret == "" {
		writeErr(w, http.StatusBadRequest, "totp_not_setup", "请先调用 TOTP 设置接口")
		return
	}
	if !auth.ValidateTOTP(*secret, strings.TrimSpace(req.Code)) {
		writeErr(w, http.StatusUnauthorized, "invalid_totp", "验证码错误")
		return
	}
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE admin_users SET totp_enabled=true WHERE id=$1`, admin.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "启用 TOTP 失败")
		return
	}
	auditWrite(r.Context(), s, r, "auth.totp.enable", "admin_user", admin.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"totp_enabled": true})
}

type changePasswordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// POST /auth/change-password
func (s *Server) ChangePassword(w http.ResponseWriter, r *http.Request) {
	admin := currentAdmin(r)
	if admin == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
		return
	}
	var req changePasswordReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "weak_password", "新密码至少 8 位")
		return
	}
	var hash string
	err := s.DB.QueryRow(r.Context(),
		`SELECT password_hash FROM admin_users WHERE id=$1`, admin.ID).Scan(&hash)
	if err != nil || !auth.VerifyPassword(req.OldPassword, hash) {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "原密码错误")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "修改密码失败")
		return
	}
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE admin_users SET password_hash=$1, updated_at=now() WHERE id=$2`, newHash, admin.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "修改密码失败")
		return
	}
	// Revoke all other refresh sessions so a stolen session cannot persist.
	_, _ = s.DB.Exec(r.Context(),
		`UPDATE admin_sessions SET revoked_at=now() WHERE admin_id=$1 AND revoked_at IS NULL`, admin.ID)
	auditWrite(r.Context(), s, r, "auth.password.change", "admin_user", admin.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"changed": true})
}
