package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/mozrix/portfolio/internal/domain"
	"github.com/mozrix/portfolio/internal/middleware"
	"github.com/mozrix/portfolio/internal/service"
)

type contactFeedback struct {
	Success bool
	Name    string
	Errors  []string
}

// ContactHandler validates and delivers contact form submissions.
type ContactHandler struct {
	mailer domain.MailerService
	page   *PageHandler
	logger *slog.Logger
}

// NewContactHandler builds the contact submission handler.
func NewContactHandler(mailer domain.MailerService, page *PageHandler, logger *slog.Logger) *ContactHandler {
	return &ContactHandler{
		mailer: mailer,
		page:   page,
		logger: logger,
	}
}

// Submit handles POST /contact for both HTMX and native form submissions.
func (h *ContactHandler) Submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)

	if err := r.ParseForm(); err != nil {
		h.respond(w, r, http.StatusBadRequest, contactFeedback{
			Errors: []string{"The form could not be read. Please try again."},
		})
		return
	}

	msg := domain.ContactMessage{
		Name:    r.PostFormValue("name"),
		Email:   r.PostFormValue("email"),
		Subject: r.PostFormValue("subject"),
		Message: r.PostFormValue("message"),
		Website: r.PostFormValue("website"),
	}
	msg.Normalize()

	if msg.IsSpam() {
		h.logger.Debug("contact honeypot triggered",
			slog.String("remote_ip", middleware.ExtractClientIP(r)),
		)
		h.respond(w, r, http.StatusOK, contactFeedback{Success: true})
		return
	}

	if validationErrors := msg.Validate(); len(validationErrors) > 0 {
		h.respond(w, r, http.StatusUnprocessableEntity, contactFeedback{
			Errors: orderedValidationErrors(validationErrors),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	if err := h.mailer.SendContactEmail(ctx, msg); err != nil {
		h.logger.Error("contact email delivery failed",
			slog.String("remote_ip", middleware.ExtractClientIP(r)),
			slog.String("error", err.Error()),
		)

		message := "The message could not be delivered right now. Please try again shortly or use the direct email card."
		if errors.Is(err, service.ErrSMTPNotConfigured) {
			message = "Contact delivery is not configured on this server yet. Please use the direct email card."
		}
		h.respond(w, r, http.StatusBadGateway, contactFeedback{
			Errors: []string{message},
		})
		return
	}

	h.respond(w, r, http.StatusOK, contactFeedback{
		Success: true,
		Name:    msg.Name,
	})
}

func (h *ContactHandler) respond(w http.ResponseWriter, r *http.Request, status int, feedback contactFeedback) {
	if r.Header.Get("HX-Request") == "true" {
		h.page.RenderPartial(w, r, status, "contact_feedback", feedback)
		return
	}
	h.page.RenderPartial(w, r, status, "contact_page", feedback)
}

func orderedValidationErrors(errors domain.ValidationErrors) []string {
	fields := []string{"name", "email", "subject", "message"}
	out := make([]string, 0, len(errors))
	for _, field := range fields {
		if message, ok := errors[field]; ok {
			out = append(out, message)
		}
	}
	return out
}
