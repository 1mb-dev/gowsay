## gowsay

Implementation of cowsay in Go

**Single binary, multiple modes:**
- Command-line tool (like original cowsay)
- HTTP API server for Slack integration
- Web UI with embedded assets
- 49 different cows
- 8 moods (borg, dead, greedy, paranoid, stoned, tired, wired, young)

**Status:** gowsay 3.0 - CLI tool, Web UI, JSON API

**Hosted:** [gowsay.1mb.dev](https://gowsay.1mb.dev)

## Install

```bash
go install github.com/1mb-dev/gowsay/v2@latest
```

Or with Homebrew:

```bash
brew install 1mb-dev/tap/gowsay
```

## Usage

### CLI Tool

```bash
# Basic usage
gowsay "Hello World"

# Use a different cow
gowsay -c dragon "Fire!"

# Make the cow think instead of speak
gowsay -t "Hmm..."

# Random cow and mood
gowsay -r "Surprise!"

# Use mood
gowsay -c tux -m dead "System crashed"

# From pipe
echo "Hello from pipe" | gowsay

# Set wrap width (1-500, default 40)
gowsay -w 60 "Hello"

# List available cows and moods
gowsay -l

# Show version
gowsay -v

# Help
gowsay --help
```

### Web Interface

Start the server and open http://localhost:9000 in your browser:

```bash
./bin/gowsay serve
# or with custom port
PORT=8080 ./bin/gowsay serve
```

**Features:**
- Server-rendered: the first paint already carries a cow, and the page makes no render-blocking requests
- Choose from 49 cows and 8 moods
- Copy the ASCII, or share a link that reproduces it
- Follows the OS light or dark theme
- Laid out for one screen at desktop and phone widths
- A favicon, app icons, web manifest and share card ship in the binary

### HTTP API

**Endpoints:**

```bash
# Generate cowsay (query params)
curl 'http://localhost:9000/api/moo?text=Hello&cow=dragon&action=say'

# Generate cowsay (JSON)
curl -X POST http://localhost:9000/api/moo \
  -H 'Content-Type: application/json' \
  -d '{"text":"Hello","cow":"dragon","mood":"wired"}'

# List all cows
curl http://localhost:9000/api/cows

# List all moods
curl http://localhost:9000/api/moods

# Health check
curl http://localhost:9000/health
```

**API Parameters:**
- `text` - Message to display (required)
- `cow` - Cow name (default: "default", or "random")
- `mood` - Mood name (optional, or "random")
- `action` - "say" or "think" (default: "say")
- `columns` - Text width for wrapping (1-500, default: 40)

`/api/cows` returns `{"cows":[...]}` and `/api/moods` returns `{"moods":[...]}`. The `output` field is wrapped in Markdown code fences for Slack.

Request bodies are limited to 64 KiB. A text over 8 KiB requires `columns` of at least 4. `text` passed in the query string is limited to 8 KiB; send larger text in a POST body.

**Error Responses:**
```json
{"error": "text parameter is required"}
{"error": "columns must be at least 4 for text over 8192 bytes"}
{"error": "cow 'invalid' not found"}
{"error": "mood 'invalid' not found"}
```

### Slack Command

Run the server and point a Slack slash command at `POST /say`:

```
/moo [think|surprise] [cow] [mood] message
```

`/say` verifies Slack's request signature. Set `SLACK_SIGNING_SECRET` to the app's signing secret (Basic Information > App Credentials); without it `/say` returns 401 and the rest of the server runs normally.

### Cows
```
`apt`, `beavis.zen`, `bong`, `bud-frogs`, `bunny`, `calvin`, `cheese`, `cock`, `cower`,
`daemon`, `default`, `dragon`, `dragon-and-cow`, `duck`, `elephant`, `elephant-in-snake`,
`eyes`, `flaming-sheep`, `ghostbusters`, `gnu`, `hellokitty`, `kitty`,
`koala`, `kosh`, `luke-koala`, `mech-and-cow`, `meow`, `milk`, `moofasa`, `moose`,
`mutilated`, `pony`, `pony-smaller`, `ren`, `sheep`, `skeleton`, `snowman`,
`stegosaurus`, `stimpy`, `suse`, `three-eyes`, `turkey`, `turtle`,
`tux`, `unipony`, `unipony-smaller`, `vader`, `vader-koala`, `www`
```
### Moods
```
`borg`, `dead`, `greedy`, `paranoid`, `stoned`, `tired`, `wired`, `young`
```

## Configuration

Configuration via environment variables:

- `PORT` - Server port (default: `9000`)
- `SLACK_SIGNING_SECRET` - Slack app signing secret; `/say` rejects requests without a valid `X-Slack-Signature` (unset: `/say` returns 401)
- `GOWSAY_COLUMNS` - Text column width, 1-500 (default: `40`)
- `GOWSAY_PUBLIC_URL` - Absolute origin for the canonical link and Open Graph tags; set it when a proxy terminates TLS (default: the request's host and the connection's scheme)

See [SECURITY.md](SECURITY.md) for the auth scope.

## Development

### Build
```bash
make build
# or
go build -ldflags "-X 'main.version=`git log -1 --pretty=format:"%h"`'" -v
```

### Run CLI
```bash
./bin/gowsay "Hello World"
```

### Run Server
```bash
make run/server
# or
./bin/gowsay serve
# or with custom port
PORT=8080 ./bin/gowsay serve
```

### Test
```bash
make test
```

### Cross-compile

Linux:
```bash
GOOS=linux GOARCH=amd64 go build -o bin/gowsay-linux
```

Raspberry Pi:
```bash
GOOS=linux GOARCH=arm GOARM=5 go build -o bin/gowsay-pi
```

### Docker

Build and run with Docker:
```bash
# Build image
docker build -t gowsay .

# Run container (loopback only; put a proxy in front for public traffic)
export SLACK_SIGNING_SECRET=your-signing-secret
docker run -p 127.0.0.1:9000:9000 -e SLACK_SIGNING_SECRET gowsay

# Or use docker compose
docker compose up
```

Docker image details:
- Multi-stage build using Go 1.24
- Final image uses scratch base (~9.5MB including embedded web assets)
- Default command runs server mode
- Can override for CLI: `docker run gowsay --help`

### Slack Integration

Slack requests are authenticated by their signature; there is no token to send. To call the renderer from a script, use the JSON API:

```bash
curl -X POST 'http://localhost:9000/api/moo' \
  -H 'Content-Type: application/json' \
  -d '{"text":"Hello World"}'
```

## Documentation

- [Architecture Overview](docs/ARCHITECTURE.md) - System design and package structure
- [Contributing Guide](CONTRIBUTING.md) - How to contribute
- [Technical Blog](docs/TECHNICAL_BLOG.md) - Deep dive into design decisions
- [Security Policy](SECURITY.md) - Reporting vulnerabilities

## License

MIT License - see [LICENSE](LICENSE) for details
