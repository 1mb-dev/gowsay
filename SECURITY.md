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

- Set `SLACK_SIGNING_SECRET` before exposing the server. `/say` verifies Slack's `X-Slack-Signature` over the raw body and rejects timestamps more than five minutes off.
- Deploy behind HTTPS (reverse proxy recommended) and keep the proxy as the only reachable client; the compose file binds to loopback.
- Consider rate limiting at the edge (request bodies are capped at 64 KiB).
- Watch logs for rejected `/say` requests; each line carries a reason (`no-secret`, `bad-signature`, `expired-timestamp`).

## Auth Scope

- `/say` is the only authenticated endpoint. The web UI, `/api/moo`, `/api/cows`, `/api/moods`, and `/health` are public by design.
- Without `SLACK_SIGNING_SECRET`, `/say` returns 401 and `/health` reports `"say":"disabled"`.

## Known Limitations

- Slack responses strip backtick runs from user text and entity-encode `&`, `<`, `>` so a message cannot close the code fence. Live Slack rendering is verified during deployment.

## Dependencies

This project maintains minimal dependencies to reduce attack surface. Dependencies are monitored via:
- Dependabot (automated updates)
- `govulncheck` (vulnerability scanning in CI)
