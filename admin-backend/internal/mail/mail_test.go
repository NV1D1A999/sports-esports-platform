package mail

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNewEmptyConfigIsNoop(t *testing.T) {
	m := New(Config{})
	if m.Name() != "noop" {
		t.Fatalf("Name() = %q, want noop", m.Name())
	}
	if st := m.Status(); st.Configured {
		t.Fatalf("Status().Configured = true, want false (reason: %q)", st.Reason)
	}
	if got := m.ResetURL("raw-token"); got != "" {
		t.Fatalf("noop ResetURL = %q, want empty", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.SendPasswordReset(ctx, "user@example.com", "https://example.com/reset?token=x"); err != nil {
		t.Fatalf("noop SendPasswordReset returned error: %v", err)
	}
}

func TestNewUnknownProviderFallsBackToNoop(t *testing.T) {
	m := New(Config{Provider: "sendgrid"})
	if m.Status().Configured {
		t.Fatalf("unknown provider must fall back to noop (not configured)")
	}
}

func TestNewSMTPMissingHostFallsBackToNoop(t *testing.T) {
	m := New(Config{Provider: "smtp", SMTPFrom: "noreply@example.com"})
	if m.Status().Configured {
		t.Fatalf("smtp without SMTP_HOST must fall back to noop")
	}
	if !strings.Contains(m.Status().Reason, "SMTP_HOST") {
		t.Fatalf("reason = %q, want it to mention SMTP_HOST", m.Status().Reason)
	}
}

func TestNewSMTPMissingFromFallsBackToNoop(t *testing.T) {
	m := New(Config{Provider: "smtp", SMTPHost: "smtp.example.com"})
	if m.Status().Configured {
		t.Fatalf("smtp without SMTP_FROM must fall back to noop")
	}
}

func TestNewSMTPConfigured(t *testing.T) {
	m := New(Config{
		Provider:     "smtp",
		SMTPHost:     "smtp.example.com",
		SMTPFrom:     "noreply@example.com",
		ResetURLBase: "https://example.com/reset-password",
	})
	if !m.Status().Configured {
		t.Fatalf("smtp with host+from must be configured (reason: %q)", m.Status().Reason)
	}
	want := "https://example.com/reset-password?token=abc123"
	if got := m.ResetURL("abc123"); got != want {
		t.Fatalf("ResetURL = %q, want %q", got, want)
	}
}

func TestResetURLWithoutBaseIsEmpty(t *testing.T) {
	m := New(Config{Provider: "smtp", SMTPHost: "smtp.example.com", SMTPFrom: "noreply@example.com"})
	if got := m.ResetURL("abc123"); got != "" {
		t.Fatalf("ResetURL without base = %q, want empty", got)
	}
}

// No real mail is sent in this test: the target port refuses the
// connection immediately, so SendPasswordReset must fail fast with an
// error (and never claim success).
func TestSMTPSendToRefusedPortErrors(t *testing.T) {
	m := New(Config{
		Provider:     "smtp",
		SMTPHost:     "127.0.0.1",
		SMTPPort:     1,
		SMTPFrom:     "noreply@example.com",
		ResetURLBase: "https://example.com/reset-password",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.SendPasswordReset(ctx, "user@example.com", m.ResetURL("abc123")); err == nil {
		t.Fatalf("SendPasswordReset to a refused port must return an error")
	}
}
