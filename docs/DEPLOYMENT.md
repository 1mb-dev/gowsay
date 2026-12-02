# Deploying gowsay to a VPS

> A single binary behind a reverse proxy, on a Linux host. The commands are the ones used for the reference deployment at `gowsay.1mb.dev`.

## Additive on a shared host

The service adds, and edits nothing shared:

- a system user `gowsay` and `/opt/gowsay.1mb.dev`;
- `/etc/systemd/system/gowsay.service`;
- one vhost file in Caddy's `conf.d/` (the Caddyfile imports that directory);
- one application port, confined to loopback by the unit's `IPAddressAllow=localhost`. If the host rejects the `IPAddress*` directives and they are dropped, the firewall must block the port instead.

The only shared operation is `systemctl reload caddy`, which is atomic and keeps the old configuration on a validation error. `caddy validate` before every reload.

## 0. Recon (read-only)

```sh
ssh root@HOST 'ss -lntp; ufw status 2>/dev/null || nft list ruleset 2>/dev/null || iptables -S 2>/dev/null || true; systemctl list-units --type=service --state=running --no-legend; cat /etc/caddy/Caddyfile; ls /etc/caddy/conf.d; free -h; df -h /'
```

Confirm `:9000` is free and blocked from outside by the firewall's own tooling (`ufw status`, or the nft/iptables fallback), the Caddyfile imports `conf.d/*`, and the host has headroom for another ~20 MiB.

## 1. DNS

An A record for the hostname pointing at the host. Confirm it resolves before touching Caddy:

```sh
dig +short gowsay.1mb.dev
```

A failed ACME validation can lock issuance for the hostname for an hour, so do not reload the vhost on an unconfirmed name.

## 2. Build

```sh
make production/deploy VERSION=vX.Y.Z
```

The target runs the audit and a clean-tree check, then writes `bin/linux_amd64/gowsay` with `main.version` stamped. `/health` reports the version; `scripts/verify-deploy.sh` checks it. Record the deployed commit (`git rev-parse HEAD`); the tag lands on this SHA after the live checks pass, and `git rev-parse vX.Y.Z^{commit}` must equal the recorded value.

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

`GOWSAY_PUBLIC_URL` is required: the proxy terminates TLS, so the process sees plain HTTP and would otherwise advertise `http://`. `GOMEMLIMIT` keeps the Go heap below the unit's `MemoryMax` instead of letting it ride into the throttle band.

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
scripts/verify-deploy.sh gowsay.1mb.dev vX.Y.Z
```

It waits for the certificate and startup, then checks the TLS chain, the HTTP redirect and HSTS, `/health` (200, `say:enabled`, the stamped version), the page's canonical and balloon, every asset the page and manifest reference, `POST /api/moo`, the query cap (413 over 8 KiB), the balloon budget (400), the header cap (431), the unsigned `/say` 401, the 404, and, on the host, the unit's `MemoryMax`.

## 7. Drills (once, on the host)

Run the drills after the watch window, or accept a brief 502 for a real visitor: the restart and drain drills stop the service while a browser may be watching.

```sh
# restart: back in ~5 s
systemctl kill -s KILL gowsay && sleep 6 && systemctl is-active gowsay

# drain: ~8 s in flight (under the 15 s ReadTimeout). Terminal 1:
curl -s --limit-rate 2k -X POST -H 'Content-Type: application/json' \
  -d "{\"text\":\"$(head -c 16000 /dev/zero | tr '\0' a)\"}" \
  http://127.0.0.1:9000/api/moo -o /dev/null
# Terminal 2, while it uploads: the response still completes.
systemctl stop gowsay

# containment: the budget rejects the amplification shape, and the largest
# accepted render survives a burst. Probe each other service on the host
# before and after, with its own health URL.
curl -s -o /dev/null -w 'service: %{http_code}\n' https://SERVICE-HOST/health
systemctl show gowsay -p NRestarts --value
{ head -c 500 /dev/zero | tr '\0' x; head -c 2000 /dev/zero | tr '\0' '\n'; } > /tmp/amp.txt
curl -s -o /dev/null -w 'amp: %{http_code}\n' -F 'text=</tmp/amp.txt' -F columns=500 \
  http://127.0.0.1:9000/api/moo   # 400
{ head -c 28 /dev/zero | tr '\0' x; head -c 8191 /dev/zero | tr '\0' '\n'; } > /tmp/cap.txt
seq 32 | xargs -P32 -I{} curl -s -o /dev/null -w '%{http_code}\n' -F 'text=</tmp/cap.txt' -F columns=500 \
  http://127.0.0.1:9000/api/moo | sort | uniq -c   # 32 200
systemctl show gowsay -p NRestarts --value   # unchanged
curl -s -o /dev/null -w 'service: %{http_code}\n' https://SERVICE-HOST/health

# rollback (vhost half): move the site file aside, validate, reload, confirm
# the hostname refuses TLS, restore, reload. The service stays up.
```

## Upgrade

The unit and vhost change only when the release notes say so; otherwise an upgrade replaces the binary. Keep the running one for rollback; the `cmp` keeps it when a re-run installs the same build:

```sh
make production/deploy VERSION=vX.Y.Z
rsync -av bin/linux_amd64/gowsay root@HOST:/tmp/gowsay
ssh root@HOST 'cmp -s /tmp/gowsay /opt/gowsay.1mb.dev/gowsay || cp -p /opt/gowsay.1mb.dev/gowsay /opt/gowsay.1mb.dev/gowsay.prev'
ssh root@HOST 'install -o root -g root -m 0755 /tmp/gowsay /opt/gowsay.1mb.dev/gowsay && systemctl restart gowsay'
scripts/verify-deploy.sh gowsay.1mb.dev vX.Y.Z
```

Then watch as in "After the flip". If the verify or the watch fails, roll the binary back with `ssh root@HOST 'install -o root -g root -m 0755 /opt/gowsay.1mb.dev/gowsay.prev /opt/gowsay.1mb.dev/gowsay && systemctl restart gowsay'` and check it with that release's script: `git show vPREV:scripts/verify-deploy.sh > /tmp/verify-prev.sh && bash /tmp/verify-prev.sh gowsay.1mb.dev vPREV`.

## Rollback

```sh
systemctl disable --now gowsay
mv /etc/caddy/conf.d/gowsay.1mb.dev.caddy /root/gowsay.1mb.dev.caddy.off
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
```

The binary and the user can stay; nothing else references them.

## After the flip

- Watch 15 minutes. Roll back if `/health` fails (including a 5 s timeout), any 5xx appears, or a normal `/api/moo` render times out. `/health` is cheap and cannot see a hang, so the watch includes a real render.
- Point an uptime probe at `https://gowsay.1mb.dev/api/moo?text=probe` with a keyword check for `probe` (hostname, not the origin address), and test-fire its alert. The probe renders what a user renders.
- Read the logs: `journalctl -u gowsay -f`, `journalctl -u caddy --grep gowsay.1mb.dev -f`.

## Troubleshooting

**Unit fails to start.** `journalctl -u gowsay -n 50`. Common causes: a missing env file or key (the unit requires the file; `/health` reports `say:disabled` when the secret is empty), `:9000` taken, and the `IPAddress*` directives rejected by the kernel's cgroup/BPF setup; drop those two lines in that case and rely on the firewall.

**Certificate not issued.** Confirm DNS first; Caddy needs port 80 reachable. `journalctl -u caddy -f` shows the ACME flow. Do not reload the vhost repeatedly after a failure: validations are rate-limited per hostname.

**`/health` says `say:disabled`.** The signing secret is missing or the unit did not restart after it was written.
