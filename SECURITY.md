# Security Policy

## Reporting a Vulnerability

If you discover a security vulnerability in gowsay, please report it responsibly.

**How to report:**
1. Open a private security advisory on GitHub (preferred)
2. Go to the repository's Security tab → "Report a vulnerability"
3. Include: description, steps to reproduce, and potential impact

I'll respond and address issues as quickly as I can.

## Security Considerations

When deploying gowsay:

- Set `ENV=production` and `GOWSAY_TOKEN` before exposing the server
- Deploy behind HTTPS (reverse proxy recommended)
- Consider rate limiting at the edge (request bodies are capped at 64 KiB)
- Monitor logs for unusual patterns

## Known Limitations

- `/say` authentication is enforced only when `ENV=production`, and the literal token `gowsay` is accepted as a compatibility fallback even when `GOWSAY_TOKEN` is set.
- User text is interpolated into Markdown code fences in Slack responses. Treat the endpoint as trusted-input only.

## Dependencies

This project maintains minimal dependencies to reduce attack surface. Dependencies are monitored via:
- Dependabot (automated updates)
- `govulncheck` (vulnerability scanning in CI)
