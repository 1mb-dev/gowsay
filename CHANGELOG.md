# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [3.0.3] - 2026-12-02

### Changed
- The page takes its origin only from `GOWSAY_PUBLIC_URL`; without it the page omits its canonical link and share card tags instead of using the request Host, and `serve` logs a warning.
- The Docker image builds on `golang:1-alpine` and no longer carries CA certificates; the compose service runs read-only with every capability dropped and `no-new-privileges`.
- CI runs on `main` daily and on demand.

### Security
- `/api/moo` renders and the page's renders of query text are each capped at 32 at once per process: past that, `/api/moo` answers 503 with `Retry-After: 1` (readable cross-origin) and a shared link renders the page's default text.
- The page sends `Content-Security-Policy: frame-ancestors 'none'`, and JSON responses send `X-Content-Type-Options: nosniff`.

## [3.0.2] - 2026-12-02

### Added
- `docs/DEPLOYMENT.md` covers upgrading with a binary rollback; `scripts/verify-deploy.sh` checks the balloon budget and the header cap.

### Fixed
- Slack replies keep the balloon's right border when the message holds three backticks.
- The page keeps a shared link's leading newline in the text field.
- The page renders the truncated message after an edit past the 8 KiB cap.
- Pressing an open cow or mood list's trigger again closes the list.
- The page shows the server's reason for a rejected message, and copy or share failures, on screen instead of only to screen readers.
- Without `GOWSAY_PUBLIC_URL`, a request Host with a port outside 1-65535 no longer becomes the page's canonical origin.

### Security
- `/api/moo` and the page cap a rendered balloon at 8,192 lines and 262,144 cells; past either, `/api/moo` returns 400 naming the limit and a shared link renders "moo." instead.
- Request headers, the query included, are capped at 64 KiB; larger requests get 431.
- `/api/moo` no longer echoes an unknown cow or mood name; the errors read `unknown cow: GET /api/cows lists them` and `unknown mood: GET /api/moods lists them`.
- On `/api/moo`, the page and `/say`, message text drops control characters other than tab and newline.

## [3.0.1] - 2026-12-01

### Fixed
- `gowsay -v` and `/health` report the module version when installed with `go install`, instead of `devel`.

### Changed
- `/api/*` CORS no longer advertises the `Authorization` header.
- Documentation rewritten for the v3 build; the README and technical blog are shorter and measured against the released code.

## [3.0.0] - 2026-12-01

### Added
- `/health` reports `"say"` as `enabled` or `disabled`.
- A monochrome icon set, web manifest, theme-color metas and an Open Graph card, all embedded in the binary.
- `GOWSAY_PUBLIC_URL` sets the absolute origin used by the canonical link and Open Graph tags; without it the request's own host and scheme are used.

### Changed
- Module path is now `github.com/1mb-dev/gowsay/v3`; importers must update import paths.
- The Docker Compose file publishes the port on loopback (`127.0.0.1:9000`).
- The web page is server-rendered at `/`: one response carries the document, stylesheet and client, unknown paths return 404, and the first paint already has a cow.
- `api.ServeWeb` and `web.Files` are removed, breaking external importers.
- `/api/moo` normalises CRLF and lone CR to LF and invalid UTF-8 to U+FFFD; text over 8 KiB requires `columns` of at least 4.
- `/say` authenticates with Slack's signing secret (`SLACK_SIGNING_SECRET`) and verifies `X-Slack-Signature` over the raw body with a five-minute timestamp window. `ENV`, `GOWSAY_TOKEN`, and the literal `gowsay` token are removed.
- **Action required:** set `SLACK_SIGNING_SECRET` before upgrading; `/say` returns 401 without it.
- `/say` accepts `POST` only.
- `api.Health` and `api.GetBanner` take an additional argument, breaking external importers.
- Text wraps by display width; CJK and long tokens break across lines.
- `/say` joins the message into one text block instead of one balloon line per word. The CLI still treats each argument as its own line.
- Cow rendering substitutes placeholders directly.

### Fixed
- `GET /api/moo` rejects `text` in the query over 8 KiB with 413; larger text must be sent in a POST body.
- The CLI reads stdin lines up to 1 MiB instead of failing at 64 KiB.
- `/say` and `/api/moo` reject malformed form data with 400.
- Slack responses strip backtick runs from user text and entity-encode `&`, `<`, `>`, so a message cannot close the code fence.
- `<` in cow art renders literally instead of `&lt;`.
- `Render(nil)` draws a full balloon around the fallback message instead of a one-character border.

## [2.0.3] - 2026-11-30

### Added
- 64 KiB request body limit on `/api/moo` and `/say`, and a 1-500 column clamp on the API and CLI.

### Changed
- `/say` no longer sends CORS headers.

### Fixed
- `-r` and the random API could pick `sodomized-sheep`, which is listed but has no definition, about 1 time in 49. The list, the README and the defined cows now match.
- `/api/moo` accepts `application/json` with parameters such as `charset=utf-8`.
- `/say` no longer logs user text.
- Docker image builds on Go 1.24 and runs as an unprivileged user.

### Removed
- Commented-out definitions for `head-in`, `kiss`, and `sodomized-sheep`.

## [2.0.2] - 2026-02-15

### Changed
- Module path is now `github.com/1mb-dev/gowsay/v2`; importers must update import paths.

## [2.0.1] - 2026-02-15

### Changed
- Repository moved to the 1mb-dev organization.
- Minimum Go version raised to 1.24.
- Dependencies and CI actions updated.

## [2.0.0] - 2025-11-08

Version 2.0 represents a complete refactoring focused on simplicity, maintainability, and modern Go practices.

### Added
- CLI tool with full command-line interface support
  - Pipe support for stdin input
  - Multiple flags: `-c` (cow), `-m` (mood), `-t` (think), `-l` (list), `-r` (random), `-w` (columns)
  - Version flag `-v`
- Modern web UI with polished design
  - Dark mode toggle
  - Dropdown selectors for cows and moods
  - Copy to clipboard functionality
  - Mobile responsive design
- JSON API endpoints
  - `POST /api/moo` - Main rendering endpoint (JSON and query params)
  - `GET /api/cows` - List all available cows
  - `GET /api/moods` - List all available moods
  - `GET /health` - Health check endpoint
- CORS middleware for cross-origin requests
- Comprehensive test suite (89.7% API coverage, 97.6% core rendering)
- Single binary deployment with embedded web assets
- 8 moods: borg, dead, greedy, paranoid, stoned, tired, wired, young
- 51 different cow variations
- GitHub Actions CI/CD pipeline with automated testing
- Dependabot for automated dependency updates

### Changed
- **Breaking**: Removed legacy Tokopedia dependencies (grace, logging, gcfg)
- **Breaking**: Switched to stdlib `net/http` for server
- **Breaking**: Configuration now via environment variables only
- Migrated to `log/slog` for structured logging
- Extracted core rendering logic to dedicated `cow/` package
- Refactored HTTP handlers to `api/` package
- Modernized codebase to Go 1.24+ standards
- Improved code readability and organization
- Optimized text wrapping and balloon building algorithms

### Fixed
- Random cow selection bug (removed non-existent 'kiss' cow from registry)
- CI lint errors and test failures
- Dependabot configuration validation
- Documentation accuracy (cow count, changelog dates)
- Code cleanup to remove AI-assisted bloat and unnecessary abstractions

### Removed
- Dependency on `gopkg.in/tokopedia/grace.v1`
- Dependency on `gopkg.in/tokopedia/logging.v1`
- Dependency on `gopkg.in/gcfg.v1`
- Config file support (replaced with environment variables)

### Fixed
- Improved Unicode character width calculation
- Better word wrapping for multi-line messages
- Various test improvements and bug fixes

### Dependencies
- `github.com/mattn/go-runewidth` v0.0.19 - Unicode width calculation
- `github.com/mitchellh/go-wordwrap` v1.0.1 - Text word wrapping

## [1.0.0] - Initial Release

### Added
- Basic HTTP server for Slack `/moo` command integration
- 41 cow templates
- 7 mood variations
- Text rendering with word wrap
- Token authentication
- Graceful shutdown support
