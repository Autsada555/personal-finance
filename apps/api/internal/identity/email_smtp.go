package identity

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type SMTPConfig struct {
	Host      string
	Port      int
	Username  string
	Password  string
	From      string
	WebOrigin string
}
type SMTPEmailSender struct{ config SMTPConfig }

func NewSMTPEmailSender(config SMTPConfig) (*SMTPEmailSender, error) {
	if strings.TrimSpace(config.Host) == "" || config.Port < 1 || config.Port > 65535 {
		return nil, errors.New("SMTP host and port are invalid")
	}
	from, err := mail.ParseAddress(config.From)
	if err != nil || from.Address != config.From {
		return nil, errors.New("SMTP from address is invalid")
	}
	origin, err := url.Parse(config.WebOrigin)
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return nil, errors.New("email web origin is invalid")
	}
	if (config.Username == "") != (config.Password == "") {
		return nil, errors.New("SMTP username and password must be configured together")
	}
	return &SMTPEmailSender{config: config}, nil
}
func (s *SMTPEmailSender) SendPasswordReset(ctx context.Context, recipient, token string) error {
	return s.send(ctx, recipient, "Reset your personal-finance password", "Use this private, single-use link within 30 minutes:\r\n\r\n"+s.config.WebOrigin+"/reset-password?token="+url.QueryEscape(token))
}
func (s *SMTPEmailSender) SendVerification(ctx context.Context, recipient, token string) error {
	return s.send(ctx, recipient, "Verify your personal-finance email", "Use this private, single-use link within 24 hours:\r\n\r\n"+s.config.WebOrigin+"/verify-email?token="+url.QueryEscape(token))
}
func (s *SMTPEmailSender) send(ctx context.Context, recipient, subject, body string) error {
	address, err := mail.ParseAddress(recipient)
	if err != nil || address.Address != recipient {
		return errors.New("recipient email is invalid")
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.config.Host, strconv.Itoa(s.config.Port)))
	if err != nil {
		return fmt.Errorf("connect SMTP: %w", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	_ = connection.SetDeadline(deadline)
	client, err := smtp.NewClient(connection, s.config.Host)
	if err != nil {
		connection.Close()
		return fmt.Errorf("start SMTP: %w", err)
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP server does not offer STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("SMTP TLS: %w", err)
	}
	if s.config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)); err != nil {
			return fmt.Errorf("SMTP authentication: %w", err)
		}
	}
	if err := client.Mail(s.config.From); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := "From: " + s.config.From + "\r\nTo: " + recipient + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body + "\r\n"
	if _, err := writer.Write([]byte(message)); err != nil {
		writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
