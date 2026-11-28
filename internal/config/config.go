package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	Port                 string
	Env                  string
	GitHubToken          string
	GitHubUsername       string
	GitHubCacheTTL       time.Duration
	GitHubTimeout        time.Duration
	SMTPHost             string
	SMTPPort             int
	SMTPUser             string
	SMTPPass             string
	ContactReceiverEmail string
	ContactSenderEmail   string
}

// Load reads configuration from optional .env file and OS environment variables.
func Load() Config {
	loadDotEnv(".env")

	return Config{
		Port:                 getEnv("PORT", "8080"),
		Env:                  getEnv("ENV", "production"),
		GitHubToken:          strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		GitHubUsername:       getEnv("GITHUB_USERNAME", "Mozrix"),
		GitHubCacheTTL:       getDuration("GITHUB_CACHE_TTL", time.Hour),
		GitHubTimeout:        getDuration("GITHUB_TIMEOUT", 8*time.Second),
		SMTPHost:             strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:             getInt("SMTP_PORT", 587),
		SMTPUser:             strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPass:             os.Getenv("SMTP_PASS"),
		ContactReceiverEmail: getEnv("CONTACT_RECEIVER_EMAIL", "noval@mozrix.dev"),
		ContactSenderEmail:   getEnv("CONTACT_SENDER_EMAIL", strings.TrimSpace(os.Getenv("SMTP_USER"))),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

// loadDotEnv parses a simple KEY=VALUE .env file without overriding existing OS environment variables.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}
