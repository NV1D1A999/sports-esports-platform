// Package mail is the seam between this backend and an outbound mail
// channel, modelled on the odds-provider framework
// (internal/ingest/provider).
//
// Rules (hard):
//   - No mail channel configured -> the Noop mailer: SendPasswordReset
//     is a no-op that returns nil, and the forgot-password endpoint
//     honestly reports mail_sent:false. It never pretends an email was
//     sent and never fabricates a delivery record.
//   - A real sender exists only behind MAIL_PROVIDER=smtp with all
//     required SMTP settings. This package ships a standard-library
//     SMTP sender; no third-party mail SDK is vendored and no paid
//     service is chosen for the operator. See .env.example for the
//     settings to fill in (your own mailbox SMTP is the 0-yuan route).
//   - Credentials live only in environment variables (SMTP_PASS etc.)
//     and are never written to the database, logs or frontend.
//   - The reset token itself is never logged. Only the send outcome
//     (success / error) is logged, without the recipient token.
package mail

import (
	"context"
	"strings"
)

// Status describes whether a mailer can actually send mail right now.
type Status struct {
	// Name is the provider slug, e.g. "smtp" or "noop".
	Name string `json:"name"`
	// Configured is false when no usable mail channel exists.
	Configured bool `json:"configured"`
	// Reason explains a not_configured state, e.g. "MAIL_PROVIDER not set".
	Reason string `json:"reason"`
}

// Mailer is the single seam every mail channel implements. Nothing
// downstream of this interface may tell which channel sent a message.
type Mailer interface {
	Name() string
	Status() Status
	// ResetURL builds the password-reset link for a raw token. It
	// returns "" when no reset-link base URL is configured, in which
	// case callers must not attempt to send (there is nothing useful
	// to send). The token is embedded as a ?token= query parameter.
	ResetURL(token string) string
	// SendPasswordReset sends the reset link to the recipient. A Noop
	// mailer returns nil without sending anything.
	SendPasswordReset(ctx context.Context, to, resetURL string) error
}

// Config is assembled from environment variables only (see
// config.Load). SMTP password is never logged or persisted.
type Config struct {
	// Provider slug: "" | "noop" | "smtp".
	Provider string
	// SMTPHost is the SMTP server hostname, e.g. smtp.qq.com.
	SMTPHost string
	// SMTPPort is the SMTP port: 587 (STARTTLS, default) or 465
	// (implicit TLS). 0 means "use the default 587".
	SMTPPort int
	// SMTPUser is the SMTP login name (usually the mailbox address).
	// Empty means "no authentication" (only for servers that allow it).
	SMTPUser string
	// SMTPPass is the SMTP login password / authorisation code.
	// Never logged, never persisted; only read from the environment.
	SMTPPass string
	// SMTPFrom is the From address shown to the recipient.
	SMTPFrom string
	// ResetURLBase is the user-web reset page URL without the token,
	// e.g. https://example.com/reset-password — the token is appended
	// as ?token=<raw>. Empty means "no link can be built".
	ResetURLBase string
}

// New picks the mailer for cfg. No provider, unknown slug, or smtp
// with required settings missing: all fall back to Noop — no mail is
// sent, the endpoint reports mail_sent:false, never an error at
// startup and never a fake delivery.
func New(cfg Config) Mailer {
	name := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch name {
	case "smtp":
		if strings.TrimSpace(cfg.SMTPHost) == "" {
			return &noop{name: "smtp", reason: "missing SMTP_HOST"}
		}
		if strings.TrimSpace(cfg.SMTPFrom) == "" {
			return &noop{name: "smtp", reason: "missing SMTP_FROM"}
		}
		return newSMTPMailer(cfg)
	case "", "noop", "none":
		return &noop{name: "noop", reason: "MAIL_PROVIDER not set (no mail channel configured)"}
	default:
		return &noop{name: name, reason: "unknown mail provider, falling back to no mail channel"}
	}
}

// noop is the no-mail-channel mailer: nothing is ever sent.
type noop struct {
	name   string
	reason string
}

func (n *noop) Name() string { return n.name }

func (n *noop) Status() Status {
	return Status{Name: n.name, Configured: false, Reason: n.reason}
}

func (n *noop) ResetURL(token string) string { return "" }

func (n *noop) SendPasswordReset(ctx context.Context, to, resetURL string) error {
	// Deliberately a no-op: without a configured channel there is
	// nothing to send, and the caller reports mail_sent:false.
	return nil
}
