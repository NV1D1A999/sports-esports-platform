package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// smtpMailer sends password-reset mail through a plain SMTP server
// (the operator's own mailbox SMTP is the intended 0-yuan route).
// Standard library only; no mail SDK, no paid service.
type smtpMailer struct {
	cfg Config
}

func newSMTPMailer(cfg Config) *smtpMailer {
	if cfg.SMTPPort == 0 {
		cfg.SMTPPort = 587
	}
	return &smtpMailer{cfg: cfg}
}

func (m *smtpMailer) Name() string { return "smtp" }

func (m *smtpMailer) Status() Status {
	return Status{Name: "smtp", Configured: true, Reason: ""}
}

func (m *smtpMailer) ResetURL(token string) string {
	base := strings.TrimSpace(m.cfg.ResetURLBase)
	if base == "" || strings.TrimSpace(token) == "" {
		return ""
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "token=" + url.QueryEscape(token)
}

// SendPasswordReset delivers one plain-text reset mail. The token
// itself never appears in any log line; only the outcome is logged
// by the caller.
func (m *smtpMailer) SendPasswordReset(ctx context.Context, to, resetURL string) error {
	to = strings.TrimSpace(to)
	if to == "" || strings.TrimSpace(resetURL) == "" {
		return fmt.Errorf("mail: missing recipient or reset URL")
	}
	addr := net.JoinHostPort(m.cfg.SMTPHost, fmt.Sprint(m.cfg.SMTPPort))

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if m.cfg.SMTPPort == 465 {
		// Implicit TLS.
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: m.cfg.SMTPHost})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: dial %s: %w", m.cfg.SMTPHost, err)
	}
	c, err := smtp.NewClient(conn, m.cfg.SMTPHost)
	if err != nil {
		return fmt.Errorf("mail: smtp client: %w", err)
	}
	defer c.Close()

	if m.cfg.SMTPPort != 465 {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: m.cfg.SMTPHost}); err != nil {
				return fmt.Errorf("mail: STARTTLS: %w", err)
			}
		}
	}
	if strings.TrimSpace(m.cfg.SMTPUser) != "" {
		auth := smtp.PlainAuth("", m.cfg.SMTPUser, m.cfg.SMTPPass, m.cfg.SMTPHost)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(m.cfg.SMTPFrom); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	wc, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	msg := "From: " + m.cfg.SMTPFrom + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?UTF-8?B?6YeN572u5a+G56CB?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n" +
		"\r\n" +
		"您好，\r\n\r\n" +
		"您申请了重置体育电竞平台账号的密码。请在 1 小时内点击下面的链接完成重置：\r\n\r\n" +
		resetURL + "\r\n\r\n" +
		"如果不是您本人操作，请忽略本邮件，您的密码不会被更改。\r\n"
	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("mail: write body: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("mail: close body: %w", err)
	}
	if err := c.Quit(); err != nil {
		return fmt.Errorf("mail: QUIT: %w", err)
	}
	return nil
}
