# Deploying gowsay to a VPS

> Runbook for the reference deployment at `gowsay.1mb.dev`: a single binary on a Debian 13 droplet behind Caddy, alongside other services.

## Additive by construction

The service adds, and edits nothing shared:

- a system user `gowsay` and `/opt/gowsay.1mb.dev`;
- `/etc/systemd/system/gowsay.service`;
- `/etc/caddy/conf.d/gowsay.1mb.dev.caddy` (the Caddyfile already imports `conf.d/*`);
- port `9000`, confined to loopback by the unit's `IPAddressAllow=localhost`; the firewall stays 22/80/443. If the host rejects the `IPAddress*` directives and they are dropped, the firewall must block 9000 instead.

The only shared operation is `systemctl reload caddy`, which is atomic and keeps the old configuration on a validation error. `caddy validate` before every reload.

## 0. Recon (read-only)

```sh
ssh root@HOST 'ss -lntp; ufw status 2>/dev/null || true; systemctl list-units --type=service --state=running --no-legend; cat /etc/caddy/Caddyfile; ls /etc/caddy/conf.d; free -h; df -h /'
```

Confirm `:9000` is free and absent from the firewall rules, the Caddyfile imports `conf.d/*`, and the host has headroom for another ~20 MiB.

## 1. DNS

An A record for the hostname pointing at the droplet. Confirm it resolves before touching Caddy:

```sh
dig +short gowsay.1mb.dev
```

A failed ACME validation can lock issuance for the hostname for an hour, so do not reload the vhost on an unconfirmed name.

## 2. Build

```sh
make production/deploy VERSION=v3.0.0
```

The target runs the audit and a clean-tree check, then writes `bin/linux_amd64/gowsay` with `main.version` stamped. `/health` reports the version; `scripts/verify-deploy.sh` checks it. Record the deployed commit (`git rev-parse HEAD`); the tag lands on this SHA after the live checks pass, and `git rev-parse v3.0.0^{commit}` must equal the recorded value.

## 3. Install

```sh
rsync -av bin/linux_amd64/gowsay root@HOST:/tmp/gowsay
ssh root@HOST 'useradd --system --user-group --home-dir /opt/gowsay.1mb.dev --shell /usr/sbin/nologin gowsay || true'
ssh root@HOST 'install -d -o gowsay -g gowsay -m 0755 /opt/gowsay.1mb.dev'
ssh root@HOST 'install -o root -g root -m 0755 /tmp/gowsay /opt/gowsay.1mb.dev/gowsay'
```

The environment file (mode 600, owned `gowsay:gowsay`):

```sh
ssh root@HOST 'umask 077 && printf "PORT=9000\nGOWSAY_COLUMNS=40\nGOWSAY_PUBLIC_URL=https://gowsay.1mb.dev\nGOMEMLIMIT=96MiB\nSLACK_SIGNING_SECRET=\n" | install -o gowsay -g gowsay -m 600 /dev/stdin /opt/gowsay.1mb.dev/env'
```

`GOWSAY_PUBLIC_URL` is required: Caddy terminates TLS, so the process sees plain HTTP and would otherwise advertise `http://`. `GOMEMLIMIT` keeps the Go heap below the unit's `MemoryMax` instead of letting it ride into the throttle band.

The unit:

```sh
scp deploy/gowsay.service.example root@HOST:/etc/systemd/system/gowsay.service
ssh root@HOST 'systemctl daemon-reload && systemctl enable --now gowsay'
ssh root@HOST 'systemctl show gowsay.service -p MemoryMax --value'   # 134217728
```

## 4. Secret

Run this in an interactive shell on the host. The value never enters shell history and the mode is re-asserted after the write:

```sh
read -r -s -p 'SLACK_SIGNING_SECRET: ' S; echo
sed -i "s|^SLACK_SIGNING_SECRET=.*|SLACK_SIGNING_SECRET=${S}|" /opt/gowsay.1mb.dev/env
unset S
chown gowsay:gowsay /opt/gowsay.1mb.dev/env
chmod 600 /opt/gowsay.1mb.dev/env
stat -c '%a %U:%G' /opt/gowsay.1mb.dev/env   # 600 gowsay:gowsay
systemctl restart gowsay
```

## 5. Caddy

```sh
scp deploy/Caddyfile.example root@HOST:/etc/caddy/conf.d/gowsay.1mb.dev.caddy
ssh root@HOST 'caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy'
```

The first request issues the certificate; watch `journalctl -u caddy -f` while it happens.

## 6. Verify

```sh
scripts/verify-deploy.sh gowsay.1mb.dev v3.0.0
```

It waits for the certificate and startup, then checks the TLS chain, the HTTP redirect and HSTS, `/health` (200, `say:enabled`, the stamped version), the page's canonical and balloon, every asset the page and manifest reference, `POST /api/moo`, the query cap (413 over 8 KiB), the unsigned `/say` 401, the 404, and, on the host, the unit's `MemoryMax`.

## 7. Drills (once, on the host)

```sh
# restart: back in ~5 s
systemctl kill -s KILL gowsay && sleep 6 && systemctl is-active gowsay

# drain: ~8 s in flight (under the 15 s ReadTimeout). Terminal 1:
curl -s --limit-rate 2k -X POST -H 'Content-Type: application/json' \
  -d "{\"text\":\"$(head -c 16000 /dev/zero | tr '\0' a)\"}" \
  http://127.0.0.1:9000/api/moo -o /dev/null
# Terminal 2, while it uploads: the response still completes.
systemctl stop gowsay

# containment: 16 parallel 60 KiB renders at columns=4; gowsay survives the
# burst and both sibling probes stay 200.
seq 16 | xargs -P16 -I{} curl -s -o /dev/null -X POST \
  -H 'Content-Type: application/json' \
  -d "{\"text\":\"$(head -c 60000 /dev/zero | tr '\0' a)\",\"columns\":4}" \
  http://127.0.0.1:9000/api/moo

# rollback (vhost half): move the site file aside, validate, reload, confirm
# the hostname refuses TLS, restore, reload. The service stays up.
```

## Rollback

```sh
systemctl disable --now gowsay
mv /etc/caddy/conf.d/gowsay.1mb.dev.caddy /root/gowsay.1mb.dev.caddy.off
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
```

The binary and the user can stay; nothing else references them.

## After the flip

- Watch 15 minutes. Roll back if `/health` fails (including a 5 s timeout), any 5xx appears, or a normal `/api/moo` render times out. `/health` is cheap and cannot see a hang, so the watch includes a real render.
- Point an uptime probe at `https://gowsay.1mb.dev/api/moo?text=probe` with a keyword check for `probe` (hostname, not the origin address), and test-fire its alert. `/health` is cheap and cannot see a hang; the probe renders what a user renders.
- Read the logs: `journalctl -u gowsay -f`, `journalctl -u caddy --grep gowsay.1mb.dev -f`.

## Troubleshooting

**Unit fails to start.** `journalctl -u gowsay -n 50`. Common causes: a missing env file or key (the unit requires the file; `/health` reports `say:disabled` when the secret is empty), `:9000` taken, and the `IPAddress*` directives rejected by the kernel's cgroup/BPF setup; drop those two lines in that case and rely on the firewall.

**Certificate not issued.** Confirm DNS first; Caddy needs port 80 reachable. `journalctl -u caddy -f` shows the ACME flow. Do not reload the vhost repeatedly after a failure: validations are rate-limited per hostname.

**`/health` says `say:disabled`.** The signing secret is missing or the unit did not restart after it was written.
