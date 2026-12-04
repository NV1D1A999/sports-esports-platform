// Package auth provides Argon2id password hashing, JWT access/refresh
// tokens and TOTP (RFC 6238) helpers. Secrets are never logged.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 7 * 24 * time.Hour
)

// Admin is the authenticated administrator carried in request context.
type Admin struct {
	ID          string
	Email       string
	Role        string
	TOTPEnabled bool
	Disabled    bool
	// JTI is the access token's JWT ID (RegisteredClaims.ID). Logout
	// blacklists it in Redis so a logged-out access token stops working
	// before its 15-minute expiry (integration case 6).
	JTI string
}

// Claims for access tokens.
type Claims struct {
	AdminID string `json:"sub"`
	Email   string `json:"email"`
	Role    string `json:"role"`
	jwt.RegisteredClaims
}

// RefreshClaims for refresh tokens; the JWT ID is the admin_sessions row id.
type RefreshClaims struct {
	AdminID string `json:"sub"`
	jwt.RegisteredClaims
}

// ---- Argon2id ----

const (
	argonTime    = 1
	argonMemory  = 64 * 1024 // 64 MiB
	argonThreads = 4
	argonKeyLen  = 32
	saltLen      = 16
)

// HashPassword hashes with Argon2id and returns the encoded form
// $argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

// VerifyPassword checks a password against an encoded Argon2id hash.
// Unknown/legacy formats fail closed (return false, no error leak).
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ---- JWT ----

func NewAccessToken(secret []byte, a *Admin) (string, error) {
	now := time.Now()
	claims := Claims{
		AdminID: a.ID,
		Email:   a.Email,
		Role:    a.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func NewRefreshToken(secret []byte, adminID, sessionID string) (string, error) {
	now := time.Now()
	claims := RefreshClaims{
		AdminID: adminID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        sessionID,
			ExpiresAt: jwt.NewNumericDate(now.Add(RefreshTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func ParseAccessToken(secret []byte, tokenStr string) (*Admin, error) {
	var claims Claims
	tok, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid access token")
	}
	return &Admin{ID: claims.AdminID, Email: claims.Email, Role: claims.Role, JTI: claims.ID}, nil
}

// ParseAccessTokenClaims returns the full access-token claims (used by
// logout to learn the token's ID and expiry for blacklist TTL).
func ParseAccessTokenClaims(secret []byte, tokenStr string) (*Claims, error) {
	var claims Claims
	tok, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid access token")
	}
	return &claims, nil
}

func ParseRefreshToken(secret []byte, tokenStr string) (*RefreshClaims, error) {
	var claims RefreshClaims
	tok, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid refresh token")
	}
	return &claims, nil
}

// HashRefreshToken stores only a SHA-256 digest of refresh tokens in the DB.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%x", sum)
}

// NewSessionID returns a random opaque id (uuid via crypto/rand hex is fine
// here; handlers use google/uuid for the DB primary key instead).
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ---- User (public /api/v1) tokens ----
// User tokens are deliberately distinct from admin tokens: they carry
// kind="user" and aud="user", and are only accepted by the user auth
// middleware. An admin token (no kind) can never pass as a user token
// and vice versa — the two logins are never interchangeable.

type User struct {
	ID    string
	Email string
	JTI   string
}

type UserClaims struct {
	UserID string `json:"sub"`
	Email  string `json:"email"`
	Kind   string `json:"kind"`
	jwt.RegisteredClaims
}

func NewUserAccessToken(secret []byte, u *User) (string, error) {
	now := time.Now()
	claims := UserClaims{
		UserID: u.ID,
		Email:  u.Email,
		Kind:   "user",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			Audience:  jwt.ClaimStrings{"user"},
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func ParseUserAccessToken(secret []byte, tokenStr string) (*User, error) {
	var claims UserClaims
	tok, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid user access token")
	}
	if claims.Kind != "user" {
		return nil, errors.New("not a user token")
	}
	return &User{ID: claims.UserID, Email: claims.Email, JTI: claims.ID}, nil
}

func ParseUserAccessTokenClaims(secret []byte, tokenStr string) (*UserClaims, error) {
	var claims UserClaims
	tok, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid user access token")
	}
	if claims.Kind != "user" {
		return nil, errors.New("not a user token")
	}
	return &claims, nil
}

// ---- TOTP ----

// GenerateTOTPKey creates a new TOTP key for an admin. The secret is
// returned to the caller exactly once (setup endpoint); it must be stored
// (un-enabled) and only marked enabled after a successful verify.
func GenerateTOTPKey(email string) (secret, otpauthURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "BETBOOM Admin",
		AccountName: email,
		Period:      30,
		Digits:      6,
	})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

// ValidateTOTP checks a 6-digit code against the stored secret.
func ValidateTOTP(secret, code string) bool {
	if len(code) != 6 {
		return false
	}
	return totp.Validate(code, secret)
}
