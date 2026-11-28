package handler

import (
	"log/slog"
	"net/http"

	"github.com/mozrix/portfolio/internal/domain"
)

// ProjectHandler serves the HTMX project grid fragment.
type ProjectHandler struct {
	page     *PageHandler
	projects domain.ProjectService
	logger   *slog.Logger
}

// NewProjectHandler builds the project fragment handler.
func NewProjectHandler(page *PageHandler, projects domain.ProjectService, logger *slog.Logger) *ProjectHandler {
	return &ProjectHandler{
		page:     page,
		projects: projects,
		logger:   logger,
	}
}

// List returns project cards for HTMX requests and a full filtered page otherwise.
func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	filter := normalizeProjectFilter(r.URL.Query().Get("tag"))

	if r.Header.Get("HX-Request") != "true" {
		h.page.RenderIndex(w, r, filter, http.StatusOK)
		return
	}

	result, err := h.projects.GetProjects(r.Context(), filter)
	if err != nil {
		h.logger.Error("load projects for htmx response",
			slog.String("filter", filter),
			slog.String("error", err.Error()),
		)
	}

	h.page.RenderPartial(w, r, http.StatusOK, "project_cards", ProjectView{
		Projects:      result.Projects,
		ActiveFilter:  filter,
		ProjectNotice: projectNotice(result, err),
	})
}
