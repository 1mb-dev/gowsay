## gowsay

Implementation of cowsay in Go

**Single binary, multiple modes:**
- Command-line tool (like original cowsay)
- HTTP API server for Slack integration
- Web UI with embedded assets
- 49 different cows
- 8 moods (borg, dead, greedy, paranoid, stoned, tired, wired, young)

**Status:** gowsay 2.0 - CLI tool, Web UI, JSON API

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
- Modern, polished UI with dark mode
- Choose from 49 different cows
- Apply moods (borg, dead, greedy, etc.)
- Random button for surprise cows
- Copy output to clipboard
- Mobile responsive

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

Request bodies are limited to 64 KiB.

**Error Responses:**
```json
{"error": "text parameter is required"}
{"error": "cow 'invalid' not found"}
{"error": "mood 'invalid' not found"}
```

### Slack Command

Run the server and point a Slack slash command at `POST /say`:

```
/moo [think|surprise] [cow] [mood] message
```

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
- `ENV` - Set to `production` to enforce the token on `/say` (default: unset, no auth)
- `GOWSAY_TOKEN` - Token checked when `ENV=production` (default: `devel`)
- `GOWSAY_COLUMNS` - Text column width, 1-500 (default: `40`)

See [SECURITY.md](SECURITY.md) for the current auth limitations.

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

# Run container
docker run -p 9000:9000 gowsay

# Or use docker compose
docker compose up
```

Docker image details:
- Multi-stage build using Go 1.24
- Final image uses scratch base (~11MB including embedded web assets)
- Default command runs server mode
- Can override for CLI: `docker run gowsay --help`

### Slack Integration

Example request:
```bash
curl -X POST 'http://localhost:9000/say' \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode 'token=xxx' \
  --data-urlencode 'text=Hello World'
```

## Documentation

- [Architecture Overview](docs/ARCHITECTURE.md) - System design and package structure
- [Contributing Guide](CONTRIBUTING.md) - How to contribute
- [Technical Blog](docs/TECHNICAL_BLOG.md) - Deep dive into design decisions
- [Security Policy](SECURITY.md) - Reporting vulnerabilities

## License

MIT License - see [LICENSE](LICENSE) for details
