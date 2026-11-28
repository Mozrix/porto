package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mozrix/portfolio/internal/domain"
)

const githubGraphQLEndpoint = "https://api.github.com/graphql"

const githubProjectsQuery = `
query($login: String!) {
  user(login: $login) {
    repositories(
      first: 24
      privacy: PUBLIC
      isFork: false
      ownerAffiliations: OWNER
      orderBy: { field: UPDATED_AT, direction: DESC }
    ) {
      nodes {
        name
        description
        url
        homepageUrl
        stargazerCount
        updatedAt
        isArchived
        repositoryTopics(first: 10) {
          nodes {
            topic {
              name
            }
          }
        }
        languages(first: 8, orderBy: { field: SIZE, direction: DESC }) {
          totalSize
          edges {
            size
            node {
              name
              color
            }
          }
        }
      }
    }
  }
}`

// ErrGitHubTokenMissing is returned when GITHUB_TOKEN is not configured.
var ErrGitHubTokenMissing = errors.New("GITHUB_TOKEN is not configured")

// GitHubProjectRepository retrieves projects from GitHub GraphQL API v4
// and provides embedded JSON fallback projects.
type GitHubProjectRepository struct {
	httpClient   *http.Client
	token        string
	fsys         fs.FS
	fallbackPath string
	timeout      time.Duration
}

// NewGitHubProjectRepository creates a GitHub + fallback project repository.
func NewGitHubProjectRepository(token string, timeout time.Duration, fsys fs.FS, fallbackPath string) *GitHubProjectRepository {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &GitHubProjectRepository{
		httpClient: &http.Client{
			Timeout: timeout,
		},
		token:        strings.TrimSpace(token),
		fsys:         fsys,
		fallbackPath: fallbackPath,
		timeout:      timeout,
	}
}

type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

type graphQLResponse struct {
	Data struct {
		User *struct {
			Repositories struct {
				Nodes []graphQLRepoNode `json:"nodes"`
			} `json:"repositories"`
		} `json:"user"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type graphQLRepoNode struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	URL              string `json:"url"`
	HomepageURL      string `json:"homepageUrl"`
	StargazerCount   int    `json:"stargazerCount"`
	UpdatedAt        string `json:"updatedAt"`
	IsArchived       bool   `json:"isArchived"`
	RepositoryTopics struct {
		Nodes []struct {
			Topic struct {
				Name string `json:"name"`
			} `json:"topic"`
		} `json:"nodes"`
	} `json:"repositoryTopics"`
	Languages struct {
		TotalSize int64 `json:"totalSize"`
		Edges     []struct {
			Size int64 `json:"size"`
			Node struct {
				Name  string `json:"name"`
				Color string `json:"color"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"languages"`
}

// FetchGitHubProjects queries GitHub GraphQL and maps repos into portfolio projects.
func (r *GitHubProjectRepository) FetchGitHubProjects(ctx context.Context, username string) ([]domain.Project, error) {
	if r.token == "" {
		return nil, ErrGitHubTokenMissing
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("github username is empty")
	}

	payload, err := json.Marshal(graphQLRequest{
		Query:     githubProjectsQuery,
		Variables: map[string]any{"login": username},
	})
	if err != nil {
		return nil, fmt.Errorf("marshal github graphql request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, githubGraphQLEndpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create github request: %w", err)
	}
	req.Header.Set("Authorization", "bearer "+r.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mozrix-portfolio")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call github graphql: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("read github response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github graphql status %d: %s", resp.StatusCode, truncate(string(body), 280))
	}

	var parsed graphQLResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode github response: %w", err)
	}
	if len(parsed.Errors) > 0 {
		messages := make([]string, 0, len(parsed.Errors))
		for _, graphErr := range parsed.Errors {
			messages = append(messages, graphErr.Message)
		}
		return nil, fmt.Errorf("github graphql errors: %s", strings.Join(messages, "; "))
	}
	if parsed.Data.User == nil {
		return nil, fmt.Errorf("github user %q was not found", username)
	}

	nodes := parsed.Data.User.Repositories.Nodes
	all := make([]domain.Project, 0, len(nodes))
	featured := make([]domain.Project, 0, len(nodes))
	for _, node := range nodes {
		project, ok := mapGitHubNode(node)
		if !ok {
			continue
		}
		all = append(all, project)
		if hasTopic(node, "portfolio") {
			featured = append(featured, project)
		}
	}

	selected := all
	if len(featured) >= 3 {
		selected = featured
	}
	if len(selected) == 0 {
		return nil, errors.New("github returned no public repositories")
	}
	if len(selected) > 9 {
		selected = selected[:9]
	}
	return selected, nil
}

// LoadFallbackProjects reads the embedded fallback project JSON document.
func (r *GitHubProjectRepository) LoadFallbackProjects(ctx context.Context) ([]domain.Project, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	raw, err := fs.ReadFile(r.fsys, r.fallbackPath)
	if err != nil {
		return nil, fmt.Errorf("read fallback projects %q: %w", r.fallbackPath, err)
	}

	var projects []domain.Project
	if err := json.Unmarshal(raw, &projects); err != nil {
		return nil, fmt.Errorf("unmarshal fallback projects %q: %w", r.fallbackPath, err)
	}
	if len(projects) == 0 {
		return nil, fmt.Errorf("fallback projects %q is empty", r.fallbackPath)
	}

	for i := range projects {
		projects[i].Topics = sanitizeTopics(projects[i].Topics)
		projects[i].Languages = normalizeFallbackLanguages(projects[i].Languages)
	}
	return projects, nil
}

func mapGitHubNode(node graphQLRepoNode) (domain.Project, bool) {
	name := strings.TrimSpace(node.Name)
	url := strings.TrimSpace(node.URL)
	if name == "" || url == "" {
		return domain.Project{}, false
	}

	description := strings.TrimSpace(node.Description)
	project := domain.Project{
		Name:        name,
		Description: description,
		URL:         url,
		HomepageURL: strings.TrimSpace(node.HomepageURL),
		Topics:      make([]string, 0, len(node.RepositoryTopics.Nodes)),
		Languages:   mapGitHubLanguages(node),
		Stars:       node.StargazerCount,
		UpdatedAt:   node.UpdatedAt,
	}

	for _, topicNode := range node.RepositoryTopics.Nodes {
		topic := strings.ToLower(strings.TrimSpace(topicNode.Topic.Name))
		if topic == "" || topic == "portfolio" || containsString(project.Topics, topic) {
			continue
		}
		project.Topics = append(project.Topics, topic)
	}

	return project, true
}

func mapGitHubLanguages(node graphQLRepoNode) []domain.LanguageStat {
	edges := node.Languages.Edges
	total := node.Languages.TotalSize
	if total <= 0 {
		for _, edge := range edges {
			total += edge.Size
		}
	}
	if total <= 0 {
		return nil
	}

	languages := make([]domain.LanguageStat, 0, len(edges))
	for _, edge := range edges {
		if edge.Size <= 0 {
			continue
		}
		color := strings.TrimSpace(edge.Node.Color)
		if color == "" {
			color = "#94A3B8"
		}
		languages = append(languages, domain.LanguageStat{
			Name:       edge.Node.Name,
			Color:      color,
			Bytes:      edge.Size,
			Percentage: math.Round((float64(edge.Size)/float64(total))*1000) / 10,
		})
	}

	sort.SliceStable(languages, func(i, j int) bool {
		return languages[i].Bytes > languages[j].Bytes
	})
	if len(languages) > 5 {
		languages = languages[:5]
	}
	return languages
}

func normalizeFallbackLanguages(languages []domain.LanguageStat) []domain.LanguageStat {
	if len(languages) == 0 {
		return nil
	}

	var total int64
	for _, language := range languages {
		total += language.Bytes
	}

	normalized := make([]domain.LanguageStat, 0, len(languages))
	for _, language := range languages {
		if language.Name == "" {
			continue
		}
		if language.Color == "" {
			language.Color = "#94A3B8"
		}
		if language.Percentage <= 0 || language.Percentage > 100 {
			if total > 0 && language.Bytes > 0 {
				language.Percentage = math.Round((float64(language.Bytes)/float64(total))*1000) / 10
			} else {
				continue
			}
		}
		normalized = append(normalized, language)
	}

	sort.SliceStable(normalized, func(i, j int) bool {
		return normalized[i].Percentage > normalized[j].Percentage
	})
	if len(normalized) > 5 {
		normalized = normalized[:5]
	}
	return normalized
}

func sanitizeTopics(topics []string) []string {
	out := make([]string, 0, len(topics))
	for _, topic := range topics {
		clean := strings.ToLower(strings.TrimSpace(topic))
		if clean == "" || clean == "portfolio" || containsString(out, clean) {
			continue
		}
		out = append(out, clean)
	}
	return out
}

func hasTopic(node graphQLRepoNode, want string) bool {
	for _, topicNode := range node.RepositoryTopics.Nodes {
		if strings.EqualFold(strings.TrimSpace(topicNode.Topic.Name), want) {
			return true
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}
