package identity

import "context"

type EmailSender interface {
	SendPasswordReset(context.Context, string, string) error
	SendVerification(context.Context, string, string) error
}

// DisabledEmailSender preserves the privacy-safe endpoint behavior when SMTP is not configured.
type DisabledEmailSender struct{}

func (DisabledEmailSender) SendPasswordReset(context.Context, string, string) error { return nil }
func (DisabledEmailSender) SendVerification(context.Context, string, string) error  { return nil }
