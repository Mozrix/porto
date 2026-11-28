package domain

import "context"

// LanguageStat holds a programming language's color, raw byte size, and rounded percentage.
type LanguageStat struct {
	Name       string  `json:"name"`
	Color      string  `json:"color"`
	Bytes      int64   `json:"bytes"`
	Percentage float64 `json:"percentage"`
}

// Project represents a GitHub repository rendered in the portfolio project grid.
type Project struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	URL         string         `json:"url"`
	HomepageURL string         `json:"homepage_url"`
	Topics      []string       `json:"topics"`
	Languages   []LanguageStat `json:"languages"`
	Stars       int            `json:"stars"`
	UpdatedAt   string         `json:"updated_at"`
}

// ProjectResult bundles projects with metadata indicating whether fallback data was used.
type ProjectResult struct {
	Projects   []Project
	FromCache  bool
	IsFallback bool
	ActiveTag  string
}

// ProjectRepository defines low-level retrieval of GitHub and fallback projects.
type ProjectRepository interface {
	FetchGitHubProjects(ctx context.Context, username string) ([]Project, error)
	LoadFallbackProjects(ctx context.Context) ([]Project, error)
}

// ProjectService defines cached, filterable retrieval of portfolio projects.
type ProjectService interface {
	GetProjects(ctx context.Context, tag string) (ProjectResult, error)
}
