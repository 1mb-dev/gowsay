# gowsay: One Binary, Four Interfaces

## Introduction

Cowsay has been a Unix staple since 1999: a program that makes an ASCII cow say things. The original Perl implementation works, but a terminal is not the only place a cow is wanted. gowsay is a Go reimplementation that serves the same cow through a CLI, an HTTP API, a Slack slash command, and a web page, all from one statically linked binary.

## Problem Space

The original cowsay carries a Perl script and separate cow files, which makes deployment a coordination problem. It has no HTTP interface, so an alerting system cannot ask it for a message. It is terminal-only, so a status page cannot show a cow. gowsay keeps the original's simplicity and adds the interfaces without adding a framework, an abstraction layer, or a configuration language.

## Architecture

One binary decides its mode from the first argument. `serve` starts the HTTP server; anything else is CLI mode.

```mermaid
graph TB
    A[app.go] -->|CLI| B[cow.Render]
    A -->|serve| C[HTTP mux]
    C --> D[/say — Slack]
    C --> E[/api/moo, /api/cows, /api/moods]
    C --> F[/ — server-rendered page]
    C --> G[icons, manifest, share card]
    B --> H[cows + moods + messages]
    D --> B
    E --> B
    F --> B
```

```
gowsay/
├── app.go           # entry point, flags, server wiring, routes
├── cow/             # rendering; no HTTP or CLI dependencies
│   ├── render.go    # Render, balloon, wrapping
│   ├── cows.go      # 49 cow templates
│   ├── moods.go     # 8 moods
│   └── messages.go  # random messages
├── api/             # HTTP handlers, Slack, CORS
├── web/
│   ├── page.go      # renders page.html with the stylesheet and client
│   ├── assets.go    # the published asset set and its content types
│   ├── page.html
│   └── static/
└── deploy/          # systemd unit and Caddy examples
```

The `cow/` package has no knowledge of HTTP or flags. Every interface calls the same `Render`.

## Entry Point

```go
func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		runServer()
		return
	}
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
```

Version resolution precedes this switch; it is omitted here.

The first argument selects the mode, which avoids a subcommand library while keeping `gowsay "hi"` and `gowsay serve` unsurprising. `runCLI` takes its streams as arguments, so tests drive it without touching the process.

## Rendering

The heart is one function in `cow/render.go`:

```go
func Render(text []string, cowName, mood, action string, columns int) string {
	columns = ClampColumns(columns)
	inputs := wrapText(text, columns)
	if len(inputs) == 0 {
		inputs = wrapText([]string{RandomMessage()}, columns)
	}
	width := maxWidth(inputs)
	msgs := padLines(inputs, width)

	face := newFace(cowName, mood)
	balloon := buildBalloon(face, action, msgs, width)
	cow := renderCow(face)

	return fmt.Sprintf("%s%s", balloon, cow)
}
```

The function is deterministic for non-empty input: the same input produces the same output, and empty input picks a random message. Table-driven tests cover wrapping, clamping and the balloon.

## Templates

Cows are string templates with three placeholders:

```go
cows["default"] = `        {{.Thoughts}}   ^__^
         {{.Thoughts}}  ({{.Eyes}})\_______
            (__)\       )\/\
             {{.Tongue}} ||----w |
                ||     ||
`

func renderCow(f *Face) string {
	return strings.NewReplacer(
		"{{.Eyes}}", f.Eyes,
		"{{.Tongue}}", f.Tongue,
		"{{.Thoughts}}", f.Thoughts,
	).Replace(cows[f.cowfile])
}
```

The cow is a plain string, so no template is parsed per render, and `strings.NewReplacer` makes one non-rescanning pass: a mood value containing `{{.Eyes}}` is emitted literally instead of substituted again.

## HTTP API

`/api/moo` accepts JSON on POST and query parameters otherwise. The handler caps the body before decoding and parses the media type, so `application/json; charset=utf-8` is accepted:

```go
r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
if mediaType == "application/json" && r.Method == "POST" {
	// decode JSON
} else {
	// form and query parameters
}
```

`text` in the query string is capped at 8 KiB; larger text goes in a POST body. A body over 64 KiB, or a query value over 8 KiB, returns 413. Text over 8 KiB needs `columns` of at least 4, because the balloon has to wrap somewhere. `columns` is clamped to 1-500. The `output` field is fenced for Slack.

`/say` is the Slack endpoint. It verifies `X-Slack-Signature` over the raw body with `SLACK_SIGNING_SECRET` and returns 401 when the secret is unset or the signature does not match. There is no token fallback.

`/health` reports the version and whether `/say` is enabled.

## The Page

The web page is one server-rendered response. `web/page.html` supplies the skeleton, and `web/static/page.css` and `web/static/page.js` are inlined into it, so the document has no render-blocking sub-resources and the first paint already carries the cow. Icons, the web manifest and the share card are separate embedded responses served from exact routes.

```go
//go:embed page.html static/*
var content embed.FS
```

The `go:embed` set ships the page and its assets inside the binary.

## Design Decisions

**Stdlib over frameworks.** The router is `net/http`'s mux. The cost is hand-written routing and middleware. It breaks down when the surface grows to authentication, content negotiation and versioned APIs; a framework earns its place there.

**One binary over separate services.** The CLI, API, Slack command and page share `cow.Render` and ship together. The cost is a larger binary and a deploy that restarts all four surfaces. It breaks down if the API and page need independent scaling or release cadence.

**Environment variables over a config file.** `PORT`, `SLACK_SIGNING_SECRET`, `GOWSAY_COLUMNS` and `GOWSAY_PUBLIC_URL` are the whole configuration. The cost is no comments and no hierarchy, which is fine at four keys. It breaks down when configuration needs structure or several sources.

**Embedded assets over files.** The binary is self-contained, so `scp` is a complete deployment. The cost is a rebuild for every page change. It breaks down when assets outgrow a few tens of kilobytes or need cache-busted delivery from a CDN.

## Testing

The renderer is tested directly; the HTTP surface is driven through `routes()` with `httptest.NewServer`, so handlers, middleware and limits run as they do in production. `runServer`'s listener lifecycle is the one part not covered in-process. Coverage over the whole module, measured with `go test ./... -coverpkg=./... -coverprofile=cover.out && go tool cover -func=cover.out`:

```
cow: 100.0%  total: 90.3%
```

The full gate is `make audit`: tidy, gofmt, vet, staticcheck, govulncheck and tests with the race detector.

## Deploying

Docker builds a static Linux binary in `golang:1.24-alpine` and copies it to a `scratch` image that runs as UID 65532. The image has no shell. For a systemd host, `deploy/gowsay.service.example` pins `MemoryMax=128M` and requires the environment file; that file carries `GOWSAY_PUBLIC_URL`, so the page's canonical link is the public origin behind TLS. The step-by-step runbook, drills and rollback are in [DEPLOYMENT.md](DEPLOYMENT.md).

## Performance

Benchmarks on an Intel i5-8257U (macOS), 2026-12-01:

```
BenchmarkCLIRender-8            283576      3590 ns/op    2793 B/op    51 allocs/op
BenchmarkCLIRenderLongText-8      9652    134616 ns/op   66248 B/op   715 allocs/op
```

A typical render is a few microseconds; long text is dominated by wrapping and string building. Neither is a problem below a few hundred kilobytes.

## Source

[github.com/1mb-dev/gowsay](https://github.com/1mb-dev/gowsay) · MIT
