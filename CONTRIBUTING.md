# Contributing to gowsay

## Getting Started

```bash
# Clone and build
git clone https://github.com/1mb-dev/gowsay.git
cd gowsay
make build

# Run tests
make test

# Run locally
./bin/gowsay "Hello World"
./bin/gowsay serve
```

## Making Changes

**Before submitting a PR:**
- Run `make audit`: tests, `go mod tidy -diff`, `go mod verify`, gofmt, vet, staticcheck and govulncheck.
- Add tests for new functionality.
- Update the README if a feature or behavior changes.

## Adding a New Cow

1. Edit `cow/cows.go`.
2. Add the cow name to the `cowNames` slice and the template to the `cows` map.
3. Use `{{.Thoughts}}`, `{{.Eyes}}` and `{{.Tongue}}` placeholders.
4. Test: `go run . -c yourcow "test message"`.

`cowNames` and `cows` move together; `TestListMatchesCows` fails on a mismatch.

## Code Style

Keep functions focused and testable, and comment exported functions.

## Pull Requests

- One feature or fix per PR.
- Clear commit messages.
- Reference issues if applicable.
