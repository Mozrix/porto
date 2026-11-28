# Mozrix Portfolio

A production-oriented, single-binary personal developer portfolio for **Muhammad Noval Rafief (Mozrix)**. The application is built with the Go standard library, HTMX v2, Tailwind CSS, GitHub GraphQL API v4, and SMTP.

All HTML templates, JSON data, and the PDF resume are embedded into one executable with `embed.FS`.

## Stack

- Go 1.23+ with `net/http` method routing, `html/template`, `embed.FS`, and `log/slog`
- HTMX v2 for project filtering and contact submissions
- Tailwind CSS via the Play CDN
- GitHub GraphQL API v4 with a thread-safe in-memory cache
- Standard-library SMTP client with implicit TLS and STARTTLS
- No third-party Go dependencies

## Features

- Responsive single-page portfolio with About, Education, Experience, Project, Skills, and Send Mail sections
- Sticky navigation with a scroll-reactive `Unduh CV` floating pill
- GitHub project filter tabs: All, Go, Python, Web, GIS
- Exact GitHub language byte percentages and multi-segment language bars
- Memory cache with configurable TTL, stale-data fallback, and embedded fallback projects
- Embedded PDF CV download with structured download logging
- HTMX contact form with server-side validation, honeypot, CRLF rejection, and per-IP token-bucket rate limiting
- Graceful non-JavaScript fallbacks for forms, filters, and navigation
- Structured request logging, panic recovery, and security headers

## Project Structure

```text
porto/
├── cmd/web/main.go
├── internal/
│   ├── config/config.go
│   ├── domain/
│   │   ├── profile.go
│   │   ├── project.go
│   │   └── contact.go
│   ├── handler/
│   │   ├── page_handler.go
│   │   ├── project_handler.go
│   │   ├── cv_handler.go
│   │   └── contact_handler.go
│   ├── middleware/
│   │   ├── logging.go
│   │   └── ratelimit.go
│   ├── repository/
│   │   ├── embedded_profile.go
│   │   └── github_project.go
│   └── service/
│       ├── cached_project.go
│       └── smtp_mailer.go
├── web/
│   ├── embed.go
│   ├── assets/
│   │   └── cv.pdf
│   ├── data/
│   │   ├── profile.json
│   │   └── fallback_projects.json
│   └── templates/
│       ├── layout.html
│       ├── index.html
│       └── partials/
│           ├── project_list.html
│           └── contact_feedback.html
├── .env.example
├── .gitignore
├── Dockerfile
├── go.mod
└── README.md
```

`web/embed.go` is required by Go's `embed` package because embedded paths must live under the package directory.

## Quick Start

```bash
cp .env.example .env
go run ./cmd/web
```

PowerShell:

```powershell
Copy-Item .env.example .env
go run ./cmd/web
```

Open `http://localhost:8080`.

The application loads `.env` automatically without overriding variables already present in the process environment. A missing `.env` file is fine; defaults are used.

## Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `ENV` | `production` | Set to `development` for human-readable logs |
| `GITHUB_TOKEN` | empty | GitHub personal access token for GraphQL |
| `GITHUB_USERNAME` | `Mozrix` | GitHub login used for repository queries |
| `GITHUB_CACHE_TTL` | `1h` | In-memory project cache lifetime |
| `GITHUB_TIMEOUT` | `8s` | GitHub GraphQL request timeout |
| `SMTP_HOST` | empty | SMTP server hostname |
| `SMTP_PORT` | `587` | `587` uses STARTTLS, `465` uses implicit TLS |
| `SMTP_USER` | empty | SMTP username |
| `SMTP_PASS` | empty | SMTP password or app password |
| `CONTACT_SENDER_EMAIL` | `SMTP_USER` | Envelope/from sender |
| `CONTACT_RECEIVER_EMAIL` | `noval@mozrix.dev` | Contact form destination |

## GitHub Projects

Create a token at `https://github.com/settings/tokens`. For public repository data, a classic token or a fine-grained token with read-only public repository access is sufficient.

Set `GITHUB_TOKEN` and `GITHUB_USERNAME` in `.env`. The query requests public, non-fork repositories owned by the user.

Repositories tagged with the GitHub topic `portfolio` are preferred. When fewer than three repositories carry that topic, the latest public repositories are used instead. The response is limited to nine cards, and the `portfolio` topic itself is hidden from card tags.

Each repository card includes:

- Name, description, stars, topics, repository URL, and optional `homepageUrl` live demo
- Top five languages by byte size
- Percentage calculated as `math.Round((bytes / total) * 1000) / 10`
- A multi-segment bar using GitHub's native language colors

Caching and failure behavior:

1. Fresh cache is served for `GITHUB_CACHE_TTL`.
2. On an expired cache, a single refresh is attempted with an 8-second timeout.
3. If refresh fails, stale cached data is served.
4. If no cache exists, `web/data/fallback_projects.json` is served.
5. Fallback cache is retried after a short window instead of waiting the full TTL.

Without `GITHUB_TOKEN`, the site immediately uses fallback projects and logs a warning.

## Contact Delivery

The contact form validates required fields, length limits, RFC 5322 email syntax, CRLF header injection, and a hidden `website` honeypot. A honeypot hit receives a fake success response and does not send mail.

`POST /contact` is limited to three requests per ten minutes per client IP. Limited requests receive HTTP 429 with an HTML feedback fragment.

Configure SMTP in `.env`:

```dotenv
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=your-account@gmail.com
SMTP_PASS=your-app-password
CONTACT_SENDER_EMAIL=your-account@gmail.com
CONTACT_RECEIVER_EMAIL=you@example.com
```

Gmail requires an app password when two-factor authentication is enabled. Port 465 uses implicit TLS; other ports require the server to advertise STARTTLS. The server refuses to send credentials over a plaintext connection without STARTTLS.

If SMTP settings are incomplete, the form returns a clear error and asks the visitor to use the direct email card.

## Customize Content

- Profile content, email address, experience, coursework, and skills: `web/data/profile.json`
- Fallback repositories: `web/data/fallback_projects.json`
- Resume PDF: replace `web/assets/cv.pdf` with the real document
- Contact destination: `CONTACT_RECEIVER_EMAIL`
- Contact card email: the `email` field in `web/data/profile.json`

The included `cv.pdf` is a valid minimal placeholder so `embed.FS` compiles immediately. Replace it before deployment. The default profile email and contact destination are placeholders and should be updated.

## Endpoints

| Method | Path | Behavior |
| --- | --- | --- |
| `GET` | `/` | Full portfolio page |
| `GET` | `/projects?tag={filter}` | HTMX project-card fragment; full filtered page without HTMX |
| `GET` | `/cv/download` | Embedded PDF attachment |
| `POST` | `/contact` | HTMX or native contact submission |
| `GET` | `/healthz` | JSON health probe |

HTMX error responses (400, 422, 429, 500, 502, 503) are intentionally swapped into the feedback area through a `htmx:beforeSwap` handler. Filter links have real `href` values and work without JavaScript.

## Build

```bash
go vet ./...
go build -trimpath -o portfolio ./cmd/web
./portfolio
```

Windows:

```powershell
go vet ./...
go build -trimpath -o portfolio.exe ./cmd/web
.\portfolio.exe
```

## Docker

```bash
docker build -t mozrix-portfolio .
docker run --rm -p 8080:8080 --env-file .env mozrix-portfolio
```

The final image uses distroless `static-debian12:nonroot`. The runtime includes CA certificates for GitHub and SMTP TLS.

## Security Notes

- Honeypot submissions return a normal success fragment to avoid teaching bots.
- `\r` and `\n` are rejected in name, email, and subject fields.
- SMTP message headers use address encoding and quoted-printable subject encoding.
- Per-IP rate limiting trusts `X-Forwarded-For` and `X-Real-IP` for reverse-proxy deployments. Ensure the app is only reachable through a trusted proxy or Cloudflare so those headers cannot be spoofed.
- Security headers include CSP, frame denial, MIME sniffing protection, and a restrictive permissions policy.
- The Tailwind Play CDN requires inline scripts and `unsafe-eval` in the CSP. For a stricter production policy, compile Tailwind CSS with the CLI and serve the generated stylesheet locally.
- Exponential backoff or shared storage is recommended if the app is scaled to multiple replicas; the rate limiter and project cache are per-process.

## Verification Checklist

- `go vet ./...` passes
- `go build ./cmd/web` produces a single binary
- `GET /` renders all six sections
- `GET /projects?tag=go` returns cards only for HTMX requests
- `GET /cv/download` returns `application/pdf` and the required attachment filename
- Contact validation, honeypot, and HTTP 429 feedback fragments work without a live SMTP server
