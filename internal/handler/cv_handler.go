package handler

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/mozrix/portfolio/internal/middleware"
)

// CVHandler serves the embedded PDF resume with download headers.
type CVHandler struct {
	content []byte
	logger  *slog.Logger
}

// NewCVHandler reads the embedded CV once and returns a serving handler.
func NewCVHandler(fsys fs.FS, path string, logger *slog.Logger) (*CVHandler, error) {
	content, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("read embedded cv %q: %w", path, err)
	}
	if len(content) == 0 {
		return nil, fmt.Errorf("embedded cv %q is empty", path)
	}
	return &CVHandler{
		content: content,
		logger:  logger,
	}, nil
}

// Download writes the PDF attachment and records the download event.
func (h *CVHandler) Download(w http.ResponseWriter, r *http.Request) {
	headers := w.Header()
	headers.Set("Content-Type", "application/pdf")
	headers.Set("Content-Disposition", `attachment; filename="CV_Muhammad_Noval_Rafief.pdf"`)
	headers.Set("Cache-Control", "no-cache, must-revalidate")
	headers.Set("Content-Length", strconv.Itoa(len(h.content)))

	h.logger.Info("cv download",
		slog.String("remote_ip", middleware.ExtractClientIP(r)),
		slog.String("user_agent", r.UserAgent()),
		slog.Int("bytes", len(h.content)),
	)

	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(h.content); err != nil {
		h.logger.Warn("write cv response",
			slog.String("error", err.Error()),
		)
	}
}
