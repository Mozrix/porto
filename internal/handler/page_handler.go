package handler

import (
	"bytes"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mozrix/portfolio/internal/domain"
)

// ProjectFilter is a single filter tab rendered above the project grid.
type ProjectFilter struct {
	Value string
	Label string
}

var projectFilters = []ProjectFilter{
	{Value: "all", Label: "All"},
	{Value: "go", Label: "Go"},
	{Value: "php", Label: "PHP & Laravel"},
	{Value: "kotlin", Label: "Kotlin / Android"},
}

// PageData is the view model used by layout.html and index.html.
type PageData struct {
	Profile       domain.Profile
	Year          int
	Projects      []domain.Project
	Filters       []ProjectFilter
	ActiveFilter  string
	ProjectNotice string
}

// ProjectView is the view model used by the project cards partial.
type ProjectView struct {
	Projects      []domain.Project
	ActiveFilter  string
	ProjectNotice string
}

// PageHandler renders full pages and HTML fragments.
type PageHandler struct {
	templates *template.Template
	profile   domain.Profile
	projects  domain.ProjectService
	logger    *slog.Logger
}

// NewPageHandler builds a page renderer from parsed templates and profile data.
func NewPageHandler(
	templates *template.Template,
	profile domain.Profile,
	projects domain.ProjectService,
	logger *slog.Logger,
) *PageHandler {
	return &PageHandler{
		templates: templates,
		profile:   profile,
		projects:  projects,
		logger:    logger,
	}
}

// Index renders the full single-page portfolio.
func (h *PageHandler) Index(w http.ResponseWriter, r *http.Request) {
	h.RenderIndex(w, r, "all", http.StatusOK)
}

// RenderIndex renders the full page with an optional active project filter.
func (h *PageHandler) RenderIndex(w http.ResponseWriter, r *http.Request, filter string, status int) {
	if status == 0 {
		status = http.StatusOK
	}
	filter = normalizeProjectFilter(filter)

	result, err := h.projects.GetProjects(r.Context(), filter)
	if err != nil {
		h.logger.Error("load projects for page render",
			slog.String("filter", filter),
			slog.String("error", err.Error()),
		)
	}

	data := PageData{
		Profile:       h.profile,
		Year:          time.Now().Year(),
		Projects:      result.Projects,
		Filters:       projectFilters,
		ActiveFilter:  filter,
		ProjectNotice: projectNotice(result, err),
	}

	h.render(w, r, status, "layout", data)
}

// RenderPartial executes a named template with the supplied data.
func (h *PageHandler) RenderPartial(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	h.render(w, r, status, name, data)
}

func (h *PageHandler) render(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	if status == 0 {
		status = http.StatusOK
	}

	var buf bytes.Buffer
	if err := h.templates.ExecuteTemplate(&buf, name, data); err != nil {
		h.logger.Error("render template",
			slog.String("template", name),
			slog.String("path", r.URL.Path),
			slog.String("error", err.Error()),
		)
		http.Error(w, "The page could not be rendered.", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	if _, err := buf.WriteTo(w); err != nil {
		h.logger.Warn("write response body",
			slog.String("template", name),
			slog.String("error", err.Error()),
		)
	}
}

func normalizeProjectFilter(tag string) string {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "go", "golang":
		return "go"
	case "php", "laravel":
		return "php"
	case "kotlin", "android":
		return "kotlin"
	case "python", "py":
		return "python"
	case "web":
		return "web"
	case "gis", "spatial", "webgis":
		return "gis"
	default:
		return "all"
	}
}

func projectNotice(result domain.ProjectResult, err error) string {
	switch {
	case err != nil:
		return "Projects temporarily unavailable"
	case result.IsFallback:
		return "Offline fallback data"
	case result.FromCache:
		return "Cached GitHub data"
	default:
		return "Live from GitHub"
	}
}
