// Package mail sends transactional plain-text emails over SMTP with STARTTLS.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mailer sends plain-text emails.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Config configures the SMTP relay.
type Config struct {
	Host string
	Port int
	User string
	Pass string
	From string
}

// SMTPClient sends emails via net/smtp with STARTTLS when advertised by the server.
type SMTPClient struct {
	cfg Config
}

// NewSMTPClient creates an SMTPClient with the given configuration.
func NewSMTPClient(cfg Config) *SMTPClient {
	if cfg.Port <= 0 {
		cfg.Port = 587
	}
	return &SMTPClient{cfg: cfg}
}

func sanitizeHeader(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(s))
}

func (c *SMTPClient) Send(ctx context.Context, to, subject, body string) error {
	fromHeader := sanitizeHeader(c.cfg.From)
	fromAddr, err := mail.ParseAddress(fromHeader)
	if err != nil {
		return fmt.Errorf("mail: invalid From address: %w", err)
	}
	toClean := sanitizeHeader(to)
	toAddr, err := mail.ParseAddress(toClean)
	if err != nil {
		return fmt.Errorf("mail: invalid To address: %w", err)
	}
	domain := "localhost"
	if _, d, ok := strings.Cut(fromAddr.Address, "@"); ok && d != "" {
		domain = d
	}

	addr := net.JoinHostPort(c.cfg.Host, strconv.Itoa(c.cfg.Port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: dial %s: %w", addr, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)

	client, err := smtp.NewClient(conn, c.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: smtp client: %w", err)
	}
	defer client.Close()

	if err := client.Hello(domain); err != nil {
		return fmt.Errorf("mail: ehlo: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: c.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	if c.cfg.User != "" || c.cfg.Pass != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(smtp.PlainAuth("", c.cfg.User, c.cfg.Pass, c.cfg.Host)); err != nil {
				return fmt.Errorf("mail: auth: %w", err)
			}
		}
	}
	if err := client.Mail(fromAddr.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := client.Rcpt(toAddr.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}

	msgID := newMessageID(domain)
	encodedSubject := mime.BEncoding.Encode("utf-8", sanitizeHeader(subject))
	crlfBody := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		fromHeader, toAddr.Address, encodedSubject, msgID, time.Now().UTC().Format(time.RFC1123Z), crlfBody)

	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: close data: %w", err)
	}
	return client.Quit()
}

func newMessageID(domain string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("<%s.%d@%s>", hex.EncodeToString(b[:]), time.Now().UnixNano(), domain)
}

// VerificationMessage builds the Polish verification email for a pending registration.
func VerificationMessage(baseURL, token string) (subject, body string) {
	link := strings.TrimRight(baseURL, "/") + "/register/" + token
	subject = "Homie — potwierdź rejestrację"
	body = fmt.Sprintf("Cześć!\n\nAby dokończyć rejestrację w Homie, otwórz poniższy link (ważny 24 godziny):\n%s\n\nJeśli to nie Ty zakładałeś konto, zignoruj tę wiadomość.\n", link)
	return subject, body
}

// ResetMessage builds the Polish password reset email.
func ResetMessage(baseURL, token string) (subject, body string) {
	link := strings.TrimRight(baseURL, "/") + "/reset/" + token
	subject = "Homie — reset hasła"
	body = fmt.Sprintf("Cześć!\n\nAby ustawić nowe hasło w Homie, otwórz poniższy link (ważny 1 godzinę):\n%s\n\nJeśli nie prosiłeś o reset hasła, zignoruj tę wiadomość.\n", link)
	return subject, body
}

// DuplicateAlertMessage builds the Polish alert email when someone tries to register an existing login.
func DuplicateAlertMessage(login string) (subject, body string) {
	subject = "Homie — próba rejestracji na Twój login"
	body = fmt.Sprintf("Cześć!\n\nKtoś próbował założyć konto na Twój login (%s). Twoje obecne konto i hasło pozostają bez zmian.\n\nJeśli to nie Ty, możesz zignorować tę wiadomość.\n", login)
	return subject, body
}
