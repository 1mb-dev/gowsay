# Architecture

## Overview

gowsay is a single Go binary with three interfaces (CLI, Web UI, API) sharing a common rendering engine.

```
┌─────────────┐
│   app.go    │  Entry point - routes to CLI or server
└──────┬──────┘
       │
   ┌───┴────┐
   │        │
   ▼        ▼
┌──────┐  ┌────────┐
│ CLI  │  │ Server │
└──┬───┘  └────┬───┘
   │           │
   │      ┌────┴─────┬─────────┐
   │      │          │         │
   │      ▼          ▼         ▼
   │   ┌────┐    ┌─────┐   ┌─────┐
   │   │API │    │Slack│   │Web  │
   │   │    │    │     │   │UI   │
   │   └─┬──┘    └──┬──┘   └──┬──┘
   │     │          │         │
   └─────┴──────────┴─────────┘
                │
                ▼
         ┌────────────┐
         │ cow/       │  Core rendering engine
         │ - render() │
         │ - cows     │
         │ - moods    │
         └────────────┘
```

## Package Responsibilities

### `app.go`
- Parses command-line flags
- Routes to CLI mode or server mode
- Version injection point

### `cow/`
Core rendering logic - no HTTP dependencies
- `render.go` - Main `Render()` function, balloon building, text wrapping
- `cows.go` - 49 cow templates as embedded strings
- `moods.go` - 8 facial expression configurations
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
- `assets.go` - the published asset set (icons, manifest, share card, robots, sitemap) and its content types
- `static/` - `page.css`, `page.js` and the published assets

## Request Flow

### CLI Mode
```
User input → flag parse → cow.Render() → stdout
```

### API Mode
```
HTTP request → handlers.APIMoo →
  validate params →
  cow.Render() →
  JSON response
```

### Web UI Mode
```
Browser → GET / (server-rendered page) →
  each edit → POST /api/moo →
  replace the art in place
```
The page response carries the document, the stylesheet and the client. Icons,
the manifest, the share card, `robots.txt` and `sitemap.xml` are separate
embedded responses on exact routes.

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

All config via environment variables:
- `PORT` - HTTP server port (default: 9000)
- `SLACK_SIGNING_SECRET` - Slack app signing secret; `/say` verifies `X-Slack-Signature` and returns 401 when unset
- `GOWSAY_COLUMNS` - Text wrapping width, 1-500 (default: 40)
- `GOWSAY_PUBLIC_URL` - Absolute http(s) origin for the canonical link, Open Graph tags, `robots.txt` and `sitemap.xml`; set it when a TLS-terminating proxy sits in front (default: the request's own host and the connection's scheme)

## Deployment

### Single Binary
- Statically linked Go binary (~9.5MB with embedded assets)
- No runtime dependencies
- Works on Linux, macOS, Windows

### Docker
- Multi-stage build (Go 1.24 → scratch)
- Final image ~9.5MB
- Default: runs server on port 9000
- Override: `docker run gowsay --help` for CLI mode

## Testing Strategy

- **Unit tests**: Core rendering logic in `cow/`
- **Handler tests**: HTTP endpoint behavior in `api/`
- **Integration tests**: Full server lifecycle
- **Edge cases**: Unicode, large inputs, concurrent requests
- Coverage: 87% API, 98% cow rendering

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
Add to `cow/cows.go` - update `cowNames` slice and `cows` map.

### New Endpoint
Add handler to `api/handlers.go`, register route in `app.go`.

### New Mood
Add to `cow/moods.go` - update `moods` map and `moodNames` slice.

## Performance

- Typical render: <1ms
- API response: <10ms (includes network)
- Memory: ~10MB resident
- Concurrency: Stateless handlers, safe for concurrent use
