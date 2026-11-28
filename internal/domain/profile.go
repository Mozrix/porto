package domain

import "context"

// Profile represents the portfolio owner's complete structured profile.
type Profile struct {
	FullName           string          `json:"full_name"`
	Brand              string          `json:"brand"`
	PrimaryRole        string          `json:"primary_role"`
	Location           string          `json:"location"`
	GitHubUsername     string          `json:"github_username"`
	GitHubURL          string          `json:"github_url"`
	Email              string          `json:"email"`
	AvailabilityStatus string          `json:"availability_status"`
	BioSummary         string          `json:"bio_summary"`
	SystemMetrics      []SystemMetric  `json:"system_metrics"`
	Education          []Education     `json:"education"`
	Experiences        []Experience    `json:"experiences"`
	SkillCategories    []SkillCategory `json:"skill_categories"`
}

// SystemMetric represents a concise key/value technical summary displayed in the hero card.
type SystemMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Education represents an academic credential and relevant coursework.
type Education struct {
	Degree      string   `json:"degree"`
	Institution string   `json:"institution"`
	Period      string   `json:"period"`
	Location    string   `json:"location"`
	Coursework  []string `json:"coursework"`
}

// Experience represents a featured engineering initiative or role.
type Experience struct {
	Role       string   `json:"role"`
	Title      string   `json:"title"`
	Period     string   `json:"period"`
	Stack      []string `json:"stack"`
	Summary    string   `json:"summary"`
	Highlights []string `json:"highlights"`
}

// SkillCategory groups related technical skills under a domain label.
type SkillCategory struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

// ProfileRepository defines read access for the owner's profile data.
type ProfileRepository interface {
	GetProfile(ctx context.Context) (Profile, error)
}
