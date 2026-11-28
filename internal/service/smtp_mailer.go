package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/mozrix/portfolio/internal/domain"
)

// ErrSMTPNotConfigured indicates that outbound mail settings are incomplete.
var ErrSMTPNotConfigured = errors.New("SMTP delivery is not configured")

// SMTPConfig holds parameters required for outbound SMTP email delivery.
type SMTPConfig struct {
	Host          string
	Port          int
	Username      string
	Password      string
	SenderEmail   string
	ReceiverEmail string
}

// SMTPMailer sends contact form messages using Go's standard net/smtp package.
type SMTPMailer struct {
	cfg    SMTPConfig
	logger *slog.Logger
}

// NewSMTPMailer creates a new SMTPMailer.
func NewSMTPMailer(cfg SMTPConfig, logger *slog.Logger) *SMTPMailer {
	return &SMTPMailer{
		cfg:    cfg,
		logger: logger,
	}
}

// SendContactEmail delivers a validated ContactMessage to the configured receiver.
func (m *SMTPMailer) SendContactEmail(ctx context.Context, msg domain.ContactMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if m.cfg.Host == "" || m.cfg.ReceiverEmail == "" || m.cfg.Port <= 0 {
		return ErrSMTPNotConfigured
	}

	sender := strings.TrimSpace(m.cfg.SenderEmail)
	if sender == "" {
		sender = strings.TrimSpace(m.cfg.Username)
	}
	if sender == "" {
		sender = m.cfg.ReceiverEmail
	}

	envelopeFrom := sender
	if parsed, err := mail.ParseAddress(sender); err == nil {
		envelopeFrom = parsed.Address
	}

	safeName := sanitizeHeader(msg.Name)
	safeEmail := sanitizeHeader(msg.Email)
	safeSubject := sanitizeHeader(msg.Subject)

	body := buildRFC822Message(sender, m.cfg.ReceiverEmail, safeName, safeEmail, safeSubject, msg.Message)
	addr := net.JoinHostPort(m.cfg.Host, fmt.Sprintf("%d", m.cfg.Port))

	var auth smtp.Auth
	if m.cfg.Username != "" && m.cfg.Password != "" {
		auth = smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
	}

	if err := sendMailContext(ctx, addr, m.cfg.Host, m.cfg.Port == 465, auth, envelopeFrom, m.cfg.ReceiverEmail, body); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	m.logger.Info("contact email delivered",
		slog.String("smtp_host", m.cfg.Host),
		slog.Int("smtp_port", m.cfg.Port),
	)

	return nil
}

func sendMailContext(
	ctx context.Context,
	addr string,
	host string,
	implicitTLS bool,
	auth smtp.Auth,
	from string,
	to string,
	message []byte,
) error {
	deadline := time.Now().Add(30 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok {
		deadline = ctxDeadline
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}

	var conn net.Conn
	var err error

	if implicitTLS {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config: &tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			},
		}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()

	if !implicitTLS {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			return errors.New("SMTP server does not advertise STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return err
		}
	}

	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}

	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}

func sanitizeHeader(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	return strings.TrimSpace(value)
}

func buildRFC822Message(from, to, senderName, replyTo, subject, message string) []byte {
	fromHeader := from
	if parsed, err := mail.ParseAddress(from); err == nil {
		fromHeader = (&mail.Address{Name: "Mozrix Portfolio", Address: parsed.Address}).String()
	}

	replyToHeader := replyTo
	if parsed, err := mail.ParseAddress(replyTo); err == nil {
		replyToHeader = (&mail.Address{Name: senderName, Address: parsed.Address}).String()
	}

	headers := []string{
		fmt.Sprintf("From: %s", fromHeader),
		fmt.Sprintf("To: %s", to),
		fmt.Sprintf("Reply-To: %s", replyToHeader),
		fmt.Sprintf("Subject: %s", mime.QEncoding.Encode("utf-8", "[Portfolio] "+subject)),
		fmt.Sprintf("Date: %s", time.Now().UTC().Format(time.RFC1123Z)),
		fmt.Sprintf("Message-ID: <%d.mozrix-portfolio@localhost>", time.Now().UnixNano()),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}

	plainBody := fmt.Sprintf(
		"New contact inquiry via Mozrix Portfolio\r\n"+
			"========================================\r\n"+
			"Name    : %s\r\n"+
			"Email   : %s\r\n"+
			"Subject : %s\r\n\r\n"+
			"Message:\r\n%s\r\n",
		senderName,
		replyTo,
		subject,
		strings.ReplaceAll(strings.ReplaceAll(message, "\r\n", "\n"), "\n", "\r\n"),
	)

	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + plainBody)
}
