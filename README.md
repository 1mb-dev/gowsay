# gowsay

An ASCII cow says what you type. One binary: a CLI, an HTTP API, a Slack `/moo` slash command, and a web page. 49 cows, 8 moods.

Hosted: [gowsay.1mb.dev](https://gowsay.1mb.dev)

## Install

Go 1.24 or later.

```bash
go install github.com/1mb-dev/gowsay/v3@latest
```

Homebrew:

```bash
brew install 1mb-dev/tap/gowsay
```

Docker, from a clone:

```bash
git clone https://github.com/1mb-dev/gowsay.git && cd gowsay
docker build -t gowsay .
docker run -p 127.0.0.1:9000:9000 -e SLACK_SIGNING_SECRET gowsay
```

The image is a scratch base with no shell, running as UID 65532.

## Usage

### CLI

```bash
gowsay "Hello World"          # say
gowsay -c dragon "Fire!"      # another cow
gowsay -m dead "crashed"      # a mood
gowsay -t "Hmm..."            # think instead of say
gowsay -r "Surprise!"         # random cow and mood
echo "Hello" | gowsay         # from a pipe
gowsay -w 60 "wide"           # wrap width, 1-500 (default 40)
gowsay -l                     # list cows and moods
gowsay -v                     # version
```

### Server and web page

```bash
gowsay serve                  # http://localhost:9000
PORT=8080 gowsay serve        # another port
```

The page is rendered on the server, so the first paint already carries a cow and the page makes no render-blocking requests. It follows the OS light or dark theme; at desktop size it fits one screen, and on a phone it anchors to the top so the keyboard does not cover the cow. Copy the ASCII, or share a link that reproduces it.

### HTTP API

```bash
curl 'http://localhost:9000/api/moo?text=Hello&cow=dragon&action=say'
curl -X POST http://localhost:9000/api/moo \
  -H 'Content-Type: application/json' \
  -d '{"text":"Hello","cow":"dragon","mood":"wired"}'
curl http://localhost:9000/api/cows
curl http://localhost:9000/api/moods
curl http://localhost:9000/health
```

Parameters: `text` (required), `cow` (default `default`, or `random`), `mood` (optional, or `random`), `action` (`say` or `think`), `columns` (1-500, default 40). `text` keeps tab and newline, CR and CRLF become newline, and other control characters are dropped.

`/api/cows` returns `{"cows":[...]}` and `/api/moods` returns `{"moods":[...]}`. The `output` field is wrapped in Markdown code fences for Slack.

Request bodies and headers (the query included) are capped at 64 KiB. Query-string `text` is capped at 8 KiB; larger text goes in a POST body. A text over 8 KiB needs `columns` of at least 4. A rendered balloon holds at most 8,192 lines and 262,144 cells (lines times the widest line plus 4); past either limit the request is a 400 that names it. When too many renders are in flight, `/api/moo` answers 503 with `Retry-After: 1`.

```json
{"error": "text parameter is required"}
{"error": "columns must be at least 4 for text over 8192 bytes"}
{"error": "text has 8193 lines; the limit is 8192: shorten the text"}
{"error": "unknown cow: GET /api/cows lists them"}
{"error": "unknown mood: GET /api/moods lists them"}
{"error": "busy, retry shortly"}
```

### Slack Command

1. Create a Slack app and add a slash command `/moo` with its Request URL set to `https://<your-host>/say`.
2. Install the app to a workspace.
3. Set `SLACK_SIGNING_SECRET` to the app's signing secret (Basic Information > App Credentials).

```
/moo [think|surprise] [cow] [mood] message
```

`/say` verifies `X-Slack-Signature` over the raw body and returns 401 without the secret.

## Configuration

- `PORT`: server port (default `9000`)
- `SLACK_SIGNING_SECRET`: Slack signing secret; see [SECURITY.md](SECURITY.md)
- `GOWSAY_COLUMNS`: wrap width, 1-500 (default `40`)
- `GOWSAY_PUBLIC_URL`: absolute origin for the canonical link and Open Graph tags; set it when a proxy terminates TLS (default: the request's host and connection scheme)

## Development

```bash
make build    # ./bin/gowsay with the git SHA as version
make test     # race-enabled tests
make audit    # tests, tidy, gofmt, vet, staticcheck, govulncheck
make setup    # git hooks
```

## Documentation

- [Contributing](CONTRIBUTING.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Deployment](docs/DEPLOYMENT.md)
- [Design language](docs/design-language.md)
- [Technical blog](docs/TECHNICAL_BLOG.md)
- [Security policy](SECURITY.md)

## License

MIT. See [LICENSE](LICENSE).
