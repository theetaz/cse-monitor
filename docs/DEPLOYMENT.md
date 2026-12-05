# Deploying CSE Monitor on a server

This guide runs the full Docker Compose stack on a Linux server (tested on Ubuntu 24.04 with Docker Engine and the Compose plugin). It assumes a small VPS: the stack idles at about 400 MB of RAM and the database grows by roughly 0.2 to 0.6 GB a year (see `docs/STORAGE.md`).

## 1. Get the code and configure it

```bash
git clone https://github.com/theetaz/cse-monitor.git /opt/cse-monitor
cd /opt/cse-monitor
cp .env.example .env && chmod 600 .env
```

In `.env`, set at least:

| Setting | Why |
|---|---|
| `POSTGRES_PASSWORD` | Replace the development default, e.g. `openssl rand -hex 24`. |
| `BACKEND_PORT=127.0.0.1:8090`, `WEB_PORT=127.0.0.1:5180`, `POSTGRES_PORT=127.0.0.1:5432`, `REDIS_PORT=127.0.0.1:6379` | Ports published by Docker bypass host firewalls such as ufw. Bind every port to loopback and expose only the web port through a reverse proxy. Pick other host ports if these are taken. |
| `PUBLIC_BASE_URL`, `ALERT_LINK_BASE_URL` | The address users open, used in share links and alert messages. |
| `VAPID_*` | Web push keys (`go run ./cmd/vapid` in `backend/`). Web push needs HTTPS. |

Never commit `.env`.

## 2. Start the stack

```bash
docker compose --profile full up -d --build
docker compose ps
curl -s http://127.0.0.1:5180/api/v1/health    # use your WEB_PORT
```

The backend applies migrations on start. A new database starts empty: load history with the backfill commands in the README, or restore a dump (below).

## 3. Put it behind HTTPS

Expose only the web container (`WEB_PORT`). Two common options:

- **Private, on a Tailscale tailnet**: `tailscale serve --bg --https=10000 http://127.0.0.1:5180` publishes `https://<machine>.<tailnet>.ts.net:10000` to your tailnet only, with a valid certificate. Nothing is opened to the internet.
- **Public, with nginx**: a `server` block for your domain that proxies `/` to `http://127.0.0.1:5180`, plus a certificate from certbot. A public instance republishes CSE data: read the terms note in `docs/PHASE4_DATA_SOURCES.md` first.

## 4. Back up the database

`deploy/backup-db.sh` writes a compressed dump each night and keeps 14 daily and 8 weekly copies:

```bash
cat >/etc/cron.d/cse-monitor-backup <<'EOF'
SHELL=/bin/bash
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
45 1 * * * root BACKUP_DIR=/var/backups/cse-monitor /opt/cse-monitor/deploy/backup-db.sh >>/var/log/cse-monitor-backup.log 2>&1
EOF
```

`last-run.json` in the backup folder records the last run. Copy the folder off the server as part of your normal off-site backups. The harmless `circular foreign-key constraints` warning comes from TimescaleDB's own catalog.

## 5. Move an existing database to the server

TimescaleDB must be restored in restore mode, into the same extension version (the compose file pins `TIMESCALE_TAG`):

```bash
# on the old host
docker exec cse-monitor-postgres pg_dump -U cse -d cse_monitor -Fc > cse_monitor.dump

# on the server, with only postgres and redis running (docker compose up -d postgres redis)
docker exec -i cse-monitor-postgres psql -U cse -d cse_monitor -c 'select timescaledb_pre_restore()'
docker exec -i cse-monitor-postgres pg_restore -U cse -d cse_monitor --no-owner < cse_monitor.dump
docker exec -i cse-monitor-postgres psql -U cse -d cse_monitor -c 'select timescaledb_post_restore()'
docker compose --profile full up -d --build
```

Run only one instance against CSE at a time: two instances double the polling load on CSE.

## 6. Update

```bash
cd /opt/cse-monitor
git pull --ff-only
docker compose --profile full up -d --build
```

Migrations run on start and are idempotent. Take a backup first (`deploy/backup-db.sh`).
