# RSSTracker

[![Release](https://img.shields.io/github/v/release/Motues/RSSTracker)](https://github.com/Motues/RSSTracker/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/motues/rsstracker)](https://hub.docker.com/r/motues/rsstracker)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fmotues%2Frsstracker-2496ED)](https://github.com/Motues/RSSTracker/pkgs/container/rsstracker)

**A personal, self-hosted RSS tracker in a single binary.** Organize subscriptions into folders, scan and triage articles with filters and search, and let RSSTracker keep the list tidy automatically. Everything lives in one SQLite file — no external database, cache, or Node.js runtime.

[简体中文](README.zh-CN.md) · **English**

## Why RSSTracker

- **Paste a site, get the feed.** Add a website URL and RSSTracker finds its real feed automatically, instead of making you hunt for the RSS link.
- **Folders and flexible management.** Group feeds into folders, drag to reorder or move them, search the sidebar, rename feeds without losing fetched titles, and run bulk mark-read / refresh / move / delete actions. OPML import and export preserve folders, with a preview that lets you pick entries before importing.
- **Triage without friction.** Filter by feed, folder, read state, starred, keyword, or time range. Star articles for later, mark read or unread, batch-select articles to mark read/unread or star/unstar with one-click undo, mark everything above an article as read, save any filter as a smart list, switch between card / compact / title views, group articles by feed, and use keyboard shortcuts (press `?` for the list).
- **Powerful search.** Full-text search over titles and summaries (SQLite FTS5) with search operators: `is:unread`, `is:read`, `is:starred`, `is:unstarred`, `feed:`, `folder:`, `after:`, `before:`, and quoted phrases.
- **Rules that keep the list clean.** Automatically mark read, star, hide (still stored but filtered out), or highlight new articles with a color label based on feed, keyword, and author conditions; rules can also be applied to existing articles.
- **Live refresh progress.** Trigger refreshes asynchronously and watch per-feed progress over SSE (with polling fallback), including new/ignored counts and skipped reasons; retry failed feeds from the task panel.
- **Per-feed control.** Pause auto-fetch, set a custom fetch interval and priority, override the retention days per feed (or keep it forever), and auto-pause a feed after repeated failures.
- **Feed health you can see.** A diagnostics panel shows last fetch time, duration, failure count, error details, HTTP status, redirect chain, and fetch history. Test the current URL, re-probe for a replacement link, and reset failure state in one click.
- **Forgiving feed parsing.** If a feed has common XML syntax problems — stray `&`, HTML entities, illegal control characters, unquoted attributes, or unclosed tags/CDATA — RSSTracker repairs what it can before giving up and reports unresolved errors in diagnostics.
- **Automatic cleanup that sticks.** Old articles are cleaned up on a schedule (default: read articles older than 30 days; unread and starred items are kept by default), honoring each feed's retention override. Cleaned-up entries are remembered, so they do not come back as unread on the next fetch.
- **Settings that apply immediately.** Retention period and scope, fetch concurrency, and fetch interval can be changed from the Settings dialog and survive restarts. Environment variables are just the defaults.
- **Account credentials and sessions you control.** The administrator username and password can be updated from the Settings dialog; the password is stored as a salted hash and takes precedence over environment defaults. Changing credentials or pressing "Sign out all devices" immediately invalidates old login tokens. Signing in with the factory defaults (`admin` / `password`) opens a reminder to change them.
- **Backup, restore, and automation.** Export and restore a complete JSON backup (the current database is snapshotted before a restore), and create scoped API tokens for scripts — read-only or allowed to trigger refreshes.
- **Private by default.** Articles open on the original website rather than inside the app, and external links never send a Referer.
- **Bilingual interface.** Switch between 简体中文 and English on the login page, in Settings, or from the header; interface copy and API feedback switch immediately, and the choice is remembered in the browser.
- **Comfortable on every screen.** Light, dark, and system themes plus selectable accent colors and list density; a mobile-friendly drawer sidebar; remembered view, filters, and scroll position; toast notifications instead of browser alerts, including undo actions.
- **Small and boring to deploy.** One Go binary, one SQLite database, multi-arch Docker images, and native archives for Linux and Windows.

## Quick start

### Docker Compose (recommended)

```bash
git clone https://github.com/Motues/RSSTracker.git
cd RSSTracker
# Edit RSS_USER, RSS_PASS, and JWT_SECRET in docker-compose.yml first
docker compose up -d
```

Open <http://localhost:14080> and sign in with the credentials you set.

The Compose deployment uses the `environment` section of `docker-compose.yml` directly — no extra `.env` file is needed. Fetch, cleanup, login rate limiting, SSRF, and logging settings are all listed there for you to adjust. `/data/rss.db` and `/app/dist` are fixed paths inside the container. The port is published on all interfaces by default; if you only access it locally or behind a reverse proxy, change `ports` to `127.0.0.1:14080:14080`. The database, automatic pre-restore snapshots, and optional log files persist in the `/data` volume of `rsstracker-data`. The container runs as a non-root user with a read-only root filesystem, and Docker log rotation is capped.

### Docker

```bash
docker run -d --name rsstracker \
  --restart unless-stopped \
  -p 14080:14080 \
  -v rsstracker-data:/data \
  -e RSS_USER=admin \
  -e RSS_PASS='change-me-please' \
  -e JWT_SECRET='change-me-too' \
  motues/rsstracker:latest
```

Images are published for `linux/amd64` and `linux/arm64`, to Docker Hub as `motues/rsstracker` and to GitHub Container Registry as `ghcr.io/motues/rsstracker`. Data is stored in the `/data` volume, and the process runs as uid/gid `10001`.

### Native binary (Linux and Windows)

Every tagged release attaches self-contained archives to [GitHub Releases](https://github.com/Motues/RSSTracker/releases). The frontend is included, so neither Node.js nor Docker is needed at runtime.

| Asset | Platform |
|---|---|
| `RSS-Tracker-linux-amd64.tar.gz` | Linux x86-64 |
| `RSS-Tracker-linux-arm64.tar.gz` | Linux ARM64 |
| `RSS-Tracker-windows-amd64.zip` | Windows x86-64 |
| `RSS-Tracker-windows-arm64.zip` | Windows ARM64 |

```bash
mkdir rsstracker && tar -xzf RSS-Tracker-linux-amd64.tar.gz -C rsstracker
cd rsstracker
RSS_USER=admin RSS_PASS='change-me-please' JWT_SECRET='change-me-too' ./rss-tracker
```

```powershell
Expand-Archive .\RSS-Tracker-windows-amd64.zip -DestinationPath rsstracker
cd rsstracker
$env:RSS_USER = "admin"
$env:RSS_PASS = "change-me-please"
$env:JWT_SECRET = "change-me-too"
.\rss-tracker.exe
```

Verify downloads against the `SHA256SUMS` asset (`sha256sum --check SHA256SUMS`).

### Build from source

Requirements: Go 1.26+, Node.js 18+, and pnpm.

```bash
cd frontend
pnpm install
pnpm build

cd ../backend
go build -o rss-tracker .
./rss-tracker
```

The frontend build output is written to `backend/dist`, which the backend serves automatically.

## Configuration

Set these as environment variables or in `backend/.env`:

| Variable | Description | Default |
|---|---|---|
| `RSS_USER` | Initial administrator username (changeable in Settings) | `admin` |
| `RSS_PASS` | Initial administrator password (changeable in Settings) | `password` |
| `JWT_SECRET` | Secret used to sign login tokens | `default-secret-key` |
| `DB_PATH` | SQLite database file | `./data/rss.db` |
| `STATIC_PATH` | Frontend static files directory | `./dist` |
| `FETCH_INTERVAL` | Scheduled fetch interval, e.g. `8h` or `30m` | `8h` |
| `FETCH_CONCURRENCY` | Number of feeds fetched in parallel (1–32) | `4` |
| `ARTICLE_RETENTION_DAYS` | Days to keep history; `0` disables automatic cleanup | `30` |
| `CLEANUP_INTERVAL_MINUTES` | Interval of the scheduled cleanup job (minutes) | `720` |
| `LISTEN_ADDR` / `PORT` | Listen address (`LISTEN_ADDR` takes precedence, e.g. `127.0.0.1:14080`; otherwise `PORT`) | `:14080` |
| `LOGIN_MAX_ATTEMPTS` / `LOGIN_LOCK_MINUTES` | Consecutive failed logins per IP before lockout (`0` disables), and lock duration | `5` / `15` |
| `ALLOW_PRIVATE_NETWORKS` | Allow fetching/probing private and loopback addresses; set `false` to reject private addresses and redirects to them (SSRF protection) | `true` |
| `LOG_FILE` | Optional log file path; when empty logs go to stdout only; when set, logs rotate by size | empty |
| `LOG_LEVEL` | `debug` / `info` / `warn` / `error` | `info` |
| `LOG_MAX_SIZE_MB` / `LOG_MAX_BACKUPS` / `LOG_MAX_AGE_DAYS` | Log rotation limits when `LOG_FILE` is set | `10` / `5` / `30` |

A full template is available in [`.env.example`](.env.example). Fetch interval, concurrency, and retention can also be changed in the Settings dialog. Values changed there are saved in the database and take precedence over the environment defaults. The administrator username and password can be changed there too: saved credentials are stored as a salted hash and override `RSS_USER` / `RSS_PASS` on the next sign-in.

Change the default credentials and `JWT_SECRET` before exposing an instance to the internet, and put it behind an HTTPS reverse proxy when needed. Starting with the default `JWT_SECRET` or default credentials logs a security warning. Health checks are available at `GET /api/health` (no auth) and are used by the Docker `HEALTHCHECK`.

`pub_date` is stored and compared in UTC; older databases are normalized on startup after a backup is written. Article links are restricted to `http`/`https` in both backend and frontend.

## Documentation

- [API reference](doc/api.md)
- [Design notes](doc/design.md)
- [Backend notes](doc/backend.md)

## Releases

Pushing a `v*` tag runs the release workflow, which builds the frontend once, packages the native archives, publishes multi-arch Docker images to Docker Hub and GHCR, and only then creates the GitHub Release with the archives and `SHA256SUMS`.

```bash
git tag v1.0.0
git push origin v1.0.0
```

Maintainers need repository secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` for Docker Hub; GHCR uses the built-in `GITHUB_TOKEN`. The workflow can also be started manually from the Actions tab.
