# Architecture

## Overview

gowsay is a single Go binary with four interfaces (CLI, HTTP API, Slack command, web page) sharing a common rendering engine. `app.go` routes to CLI or server mode; every interface calls `cow.Render`.

## Package Responsibilities

### `app.go`
- Parses command-line flags
- Routes to CLI mode or server mode
- Version injection point

### `cow/`
Core rendering logic - no HTTP dependencies
- `render.go` - Main `Render()` function, balloon building, text wrapping
- `cows.go` - cow templates as embedded strings
- `moods.go` - facial expression configurations
- `messages.go` - Random moo messages

### `api/`
HTTP server and handlers
- `init.go` - Module initialization, Slack handler
- `handlers.go` - REST API endpoints (moo, cows, moods, health)
- `page.go` - the web page handler and the asset handler
- `text.go` - text normalisation, the input cap and the column floor
- `middleware.go` - CORS handling
- `types.go` - Request/response structs
- `help.go` - Banner and usage text generation

### `web/`
The page, embedded at compile time and rendered on the server
- `page.go` - embeds the template and `static/*`, and renders the document
- `page.html` - the template; the stylesheet and client are injected into it, so the document makes no render-blocking requests
- `assets.go` - the published asset set (icons, manifest and share card) and its content types
- `static/` - `page.css`, `page.js` and the published assets

## Request Flow

### Web UI Mode
```
Browser → GET / (server-rendered page) →
  each edit → POST /api/moo →
  replace the art in place
```
The page response carries the document, the stylesheet and the client. Icons,
the manifest and the share card are separate embedded responses on exact
routes.

## Data Flow

### Rendering Pipeline
```
1. Text input (string or []string)
2. Select cow template (by name or random)
3. Apply mood (changes eyes/tongue)
4. Choose action (say vs think - changes bubble connectors)
5. Wrap text to column width
6. Build balloon (border + wrapped text)
7. Substitute placeholders in cow template
8. Return ASCII art string
```

### Template Variables
- `{{.Thoughts}}` - Speech/thought bubble connector (\ or o)
- `{{.Eyes}}` - Cow eyes (oo, xx, $$, etc.)
- `{{.Tongue}}` - Cow tongue (usually empty or "U ")

## Configuration

All configuration is environment variables; see [the README](../README.md#configuration).

## Deployment

A statically linked binary (~9.5-9.8 MB stripped) builds for Linux, macOS and Windows. Docker uses a `golang:1.24-alpine` build stage and a `scratch` final image. The runbook, host model, drills and rollback are in [DEPLOYMENT.md](DEPLOYMENT.md).

## Testing Strategy

- **Unit tests**: Core rendering logic in `cow/`
- **Handler tests**: HTTP endpoint behavior in `api/`
- **Integration tests**: `routes()` driven through `httptest.NewServer`; `runServer`'s listener lifecycle is not covered in-process
- **Edge cases**: Unicode, large inputs, concurrent requests

Coverage over the module, measured with `go test ./... -coverpkg=./... -coverprofile=cover.out && go tool cover -func=cover.out`: 90.3% total, 100% `cow/`.

## Design Decisions

### Why Embedded Assets?
Single binary deployment, no external files to manage.

### Why No Framework?
Stdlib sufficient for simple routing, reduces dependencies.

### Why Maps for Cows/Moods?
Fast lookup, easy to extend, no file I/O at runtime.

### Why Separate Packages?
- `cow/` is reusable, has no HTTP knowledge
- `api/` depends on `cow/`, not vice versa
- `app.go` orchestrates, doesn't contain logic

## Adding Features

### New Cow
See [CONTRIBUTING](../CONTRIBUTING.md#adding-a-new-cow).

### New Endpoint
Add handler to `api/handlers.go`, register route in `app.go`.

### New Mood
Add to `cow/moods.go` - update `moods` map and `moodNames` slice.

## Performance

- A typical render is a few microseconds (benchmarks in [TECHNICAL_BLOG.md](TECHNICAL_BLOG.md)).
- Renders are stateless. Per process, `/api/moo` runs at most 32 renders at once and answers 503 past that; the page renders at most 32 query texts at once and shows its default text past that. `/say` keeps a per-reason rejection limiter.
