package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/mozrix/portfolio/internal/domain"
)

// CachedProjectService caches GitHub GraphQL results in memory with stale-data
// and embedded JSON fallback support.
type CachedProjectService struct {
	repo     domain.ProjectRepository
	username string
	ttl      time.Duration
	timeout  time.Duration
	logger   *slog.Logger

	refreshMu sync.Mutex

	mu         sync.RWMutex
	projects   []domain.Project
	fetchedAt  time.Time
	isFallback bool
}

// NewCachedProjectService constructs a thread-safe project service.
func NewCachedProjectService(
	repo domain.ProjectRepository,
	username string,
	ttl time.Duration,
	timeout time.Duration,
	logger *slog.Logger,
) *CachedProjectService {
	if ttl <= 0 {
		ttl = time.Hour
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &CachedProjectService{
		repo:     repo,
		username: username,
		ttl:      ttl,
		timeout:  timeout,
		logger:   logger,
	}
}

// GetProjects returns cached or freshly fetched projects filtered by tag.
func (s *CachedProjectService) GetProjects(ctx context.Context, tag string) (domain.ProjectResult, error) {
	normalizedTag := normalizeTag(tag)

	if result, ok := s.freshResult(normalizedTag); ok {
		return result, nil
	}

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	if result, ok := s.freshResult(normalizedTag); ok {
		return result, nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, s.timeout)
	projects, err := s.repo.FetchGitHubProjects(fetchCtx, s.username)
	cancel()

	if err == nil && len(projects) > 0 {
		s.mu.Lock()
		s.projects = projects
		s.fetchedAt = time.Now()
		s.isFallback = false
		s.mu.Unlock()

		return resultFrom(projects, normalizedTag, false, false), nil
	}

	if err != nil {
		s.logger.Warn("github project fetch failed; evaluating stale and fallback data",
			slog.String("username", s.username),
			slog.String("error", err.Error()),
		)
	} else {
		s.logger.Warn("github project fetch returned no projects; evaluating fallback data",
			slog.String("username", s.username),
		)
	}

	s.mu.RLock()
	stale := s.projects
	staleIsFallback := s.isFallback
	s.mu.RUnlock()

	if len(stale) > 0 {
		return resultFrom(stale, normalizedTag, true, staleIsFallback), nil
	}

	fallback, fallbackErr := s.repo.LoadFallbackProjects(ctx)
	if fallbackErr != nil {
		return domain.ProjectResult{ActiveTag: normalizedTag}, fmt.Errorf("load fallback projects: %w", fallbackErr)
	}

	retryWindow := s.ttl / 2
	if retryWindow > 5*time.Minute {
		retryWindow = 5 * time.Minute
	}
	s.mu.Lock()
	s.projects = fallback
	s.fetchedAt = time.Now().Add(-s.ttl + retryWindow)
	s.isFallback = true
	s.mu.Unlock()

	s.logger.Warn("serving embedded fallback projects",
		slog.Int("count", len(fallback)),
		slog.Duration("retry_after", retryWindow),
	)

	return resultFrom(fallback, normalizedTag, false, true), nil
}

func (s *CachedProjectService) freshResult(tag string) (domain.ProjectResult, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.projects) == 0 || time.Since(s.fetchedAt) >= s.ttl {
		return domain.ProjectResult{}, false
	}
	return resultFrom(s.projects, tag, true, s.isFallback), true
}

func resultFrom(projects []domain.Project, tag string, fromCache, isFallback bool) domain.ProjectResult {
	return domain.ProjectResult{
		Projects:   filterProjects(projects, tag),
		FromCache:  fromCache,
		IsFallback: isFallback,
		ActiveTag:  tag,
	}
}

func normalizeTag(tag string) string {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "go", "golang":
		return "Go"
	case "php", "laravel":
		return "PHP"
	case "kotlin", "android":
		return "Kotlin"
	case "python", "py":
		return "Python"
	case "web":
		return "Web"
	case "gis", "spatial", "webgis":
		return "GIS"
	default:
		return "All"
	}
}

func filterProjects(projects []domain.Project, tag string) []domain.Project {
	if tag == "" || strings.EqualFold(tag, "All") {
		out := make([]domain.Project, len(projects))
		copy(out, projects)
		return out
	}

	out := make([]domain.Project, 0, len(projects))
	for _, project := range projects {
		if matchesTag(project, tag) {
			out = append(out, project)
		}
	}
	return out
}

func matchesTag(project domain.Project, tag string) bool {
	target := strings.ToLower(tag)

	webKeywords := map[string]bool{
		"web": true, "webgis": true, "htmx": true, "html": true,
		"css": true, "javascript": true, "typescript": true,
		"laravel": true, "flask": true, "tailwind": true, "tailwindcss": true,
		"php": true, "blade": true, "templ": true,
	}
	gisKeywords := map[string]bool{
		"gis": true, "webgis": true, "spatial": true, "qgis": true,
		"postgis": true, "leaflet": true, "openstreetmap": true,
		"demnas": true, "chirps": true, "geospatial": true,
	}

	for _, language := range project.Languages {
		name := strings.ToLower(language.Name)
		if name == target {
			return true
		}
		if target == "web" && webKeywords[name] {
			return true
		}
	}

	for _, topic := range project.Topics {
		clean := strings.ToLower(topic)
		if clean == target || strings.Contains(clean, target) {
			return true
		}
		if target == "web" && webKeywords[clean] {
			return true
		}
		if target == "gis" && gisKeywords[clean] {
			return true
		}
	}

	haystack := strings.ToLower(project.Name + " " + project.Description)
	switch target {
	case "go":
		return strings.Contains(haystack, "golang")
	case "php":
		return strings.Contains(haystack, "php") || strings.Contains(haystack, "laravel") || strings.Contains(haystack, "blade")
	case "kotlin":
		return strings.Contains(haystack, "kotlin") || strings.Contains(haystack, "android")
	case "python":
		return strings.Contains(haystack, "python") || strings.Contains(haystack, "pyhanko")
	case "web":
		return strings.Contains(haystack, "web") || strings.Contains(haystack, "htmx") || strings.Contains(haystack, "laravel")
	case "gis":
		return strings.Contains(haystack, "gis") || strings.Contains(haystack, "spatial") ||
			strings.Contains(haystack, "qgis") || strings.Contains(haystack, "demnas")
	default:
		return strings.Contains(haystack, target)
	}
}
