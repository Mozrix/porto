package domain

import (
	"context"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// ContactMessage holds sanitized user-submitted contact form fields.
type ContactMessage struct {
	Name    string
	Email   string
	Subject string
	Message string
	Website string // Honeypot field; must remain empty for legitimate users.
}

// ValidationErrors maps field names to human-readable validation messages.
type ValidationErrors map[string]string

// IsSpam returns true if the hidden honeypot field was populated.
func (c ContactMessage) IsSpam() bool {
	return strings.TrimSpace(c.Website) != ""
}

// Normalize trims surrounding whitespace from user inputs.
func (c *ContactMessage) Normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Email = strings.TrimSpace(c.Email)
	c.Subject = strings.TrimSpace(c.Subject)
	c.Message = strings.TrimSpace(c.Message)
}

// Validate enforces field requirements, length limits, RFC 5322 email syntax,
// and CRLF header injection protection.
func (c ContactMessage) Validate() ValidationErrors {
	errs := make(ValidationErrors)

	if hasCRLF(c.Name) {
		errs["name"] = "Name must not contain newline characters."
	} else if c.Name == "" {
		errs["name"] = "Name is required."
	} else if utf8.RuneCountInString(c.Name) > 100 {
		errs["name"] = "Name must be 100 characters or fewer."
	}

	if hasCRLF(c.Email) {
		errs["email"] = "Email must not contain newline characters."
	} else if c.Email == "" {
		errs["email"] = "Email address is required."
	} else if utf8.RuneCountInString(c.Email) > 254 {
		errs["email"] = "Email address is too long."
	} else {
		parsed, err := mail.ParseAddress(c.Email)
		if err != nil || parsed == nil || parsed.Address == "" || !strings.EqualFold(parsed.Address, c.Email) {
			errs["email"] = "Please enter a valid email address."
		}
	}

	if hasCRLF(c.Subject) {
		errs["subject"] = "Subject must not contain newline characters."
	} else if c.Subject == "" {
		errs["subject"] = "Subject is required."
	} else if utf8.RuneCountInString(c.Subject) > 150 {
		errs["subject"] = "Subject must be 150 characters or fewer."
	}

	if c.Message == "" {
		errs["message"] = "Message is required."
	} else if utf8.RuneCountInString(c.Message) > 2000 {
		errs["message"] = "Message must be 2000 characters or fewer."
	}

	return errs
}

func hasCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}

// MailerService defines outbound email delivery for contact submissions.
type MailerService interface {
	SendContactEmail(ctx context.Context, msg ContactMessage) error
}
