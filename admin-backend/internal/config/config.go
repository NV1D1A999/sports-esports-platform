// Package config loads admin-backend configuration from environment variables.
// JWT_SECRET is mandatory: the process must refuse to start without it.
package config

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL    string
	RedisAddr      string
	JWTSecret      string
	AdminInitEmail string
	AdminInitPass  string
	AdminWebOrigin string
	UserWebOrigin  string
	Port           string
	MigrationsDir  string
	BackupDir      string
	// Odds provider (framework only, 0 yuan: no key bought).
	// ODDS_PROVIDER: "" | "noop" | "theoddsapi". Without ODDS_API_KEY
	// the provider falls back to Noop (empty + not_configured).
	OddsProvider  string
	OddsAPIKey    string
	OddsBaseURL   string
	OddsSportKeys []string
	// Mail channel for password reset (framework only, 0 yuan: nothing
	// configured). MAIL_PROVIDER: "" | "noop" | "smtp". Without it the
	// mailer is Noop: forgot-password honestly reports
	// mail_sent:false and no mail is sent. SMTP_* are only read when
	// MAIL_PROVIDER=smtp; SMTP_PASS is never logged or persisted.
	MailProvider     string
	SMTPHost         string
	SMTPPort         int
	SMTPUser         string
	SMTPPass         string
	SMTPFrom         string
	MailResetURLBase string
}

func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisAddr:        strings.TrimSpace(os.Getenv("REDIS_ADDR")),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		AdminInitEmail:   strings.TrimSpace(os.Getenv("ADMIN_INIT_EMAIL")),
		AdminInitPass:    os.Getenv("ADMIN_INIT_PASSWORD"),
		AdminWebOrigin:   strings.TrimSpace(os.Getenv("ADMIN_WEB_ORIGIN")),
		UserWebOrigin:    strings.TrimSpace(os.Getenv("USER_WEB_ORIGIN")),
		Port:             strings.TrimSpace(os.Getenv("PORT")),
		MigrationsDir:    strings.TrimSpace(os.Getenv("MIGRATIONS_DIR")),
		BackupDir:        strings.TrimSpace(os.Getenv("BACKUP_DIR")),
		OddsProvider:     strings.TrimSpace(os.Getenv("ODDS_PROVIDER")),
		OddsAPIKey:       os.Getenv("ODDS_API_KEY"),
		OddsBaseURL:      strings.TrimSpace(os.Getenv("ODDS_BASE_URL")),
		OddsSportKeys:    splitCSV(os.Getenv("ODDS_SPORT_KEYS")),
		MailProvider:     strings.TrimSpace(os.Getenv("MAIL_PROVIDER")),
		SMTPHost:         strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:         atoiDefault(os.Getenv("SMTP_PORT"), 587),
		SMTPUser:         strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPass:         os.Getenv("SMTP_PASS"),
		SMTPFrom:         strings.TrimSpace(os.Getenv("SMTP_FROM")),
		MailResetURLBase: strings.TrimSpace(os.Getenv("MAIL_RESET_URL_BASE")),
	}
	if c.JWTSecret == "" {
		return nil, errors.New("JWT_SECRET is required (missing environment variable)")
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required (missing environment variable)")
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	if c.MigrationsDir == "" {
		c.MigrationsDir = "../migrations"
	}
	if c.BackupDir == "" {
		c.BackupDir = "./backups"
	}
	return c, nil
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// atoiDefault parses s as an int; on empty/invalid input it returns def.
// A bad SMTP_PORT must never fail startup — the mailer falls back to
// Noop when its required settings are unusable.
func atoiDefault(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
	}
	if n <= 0 || n > 65535 {
		return def
	}
	return n
}
