# Medama Analytics - Deployment, Smoke, and Seed Notes

## Quick Start

```bash
./tester-env deploy    # Build image, start container, check admin login
./tester-env seed      # Populate with deterministic seed data
./tester-env verify    # Check seeded state
./tester-env reset     # Clean slate (stop + remove container + volume)
```

## CLI Commands

| Command  | Description |
|----------|-------------|
| `deploy` | Build image from editable source, start container, check admin login |
| `seed`   | Seed deterministic traffic (acme-store 6v/6pv + blog-staging empty) |
| `verify` | Assert landing 200, login 200, seeded sites + traffic |
| `reset`  | Stop container, remove container and data volume |
| `stop`   | Stop container (preserves data) |
| `logs`   | Tail container logs |
| `status` | Show container status |

Options:

- `--run-id <id>` isolates container and volume names for parallel runs (image name honors `IMAGE_TAG`, never bakes RUN_ID).
- `--port <port>` binds the app to a specific host port. Default: `18182`.

## Build

```bash
./tester-env deploy
```

- Upstream `Dockerfile` unmodified; builds editable source.
- Container: `tester-env-medama-analytics` on port `18182` (host) -> `8080` (container).
- Named volume `medama-analytics-data` mounted at `/app/data`; embedded DuckDB files `me_analytics.db` / `me_app.db`.
- Image: `tester-env-medama-analytics:dev` (manual) or content-addressed `IMAGE_TAG` under `scripts/rl-env`.

## Credentials

- Username: `admin`
- Password: `CHANGE_ME_ON_FIRST_LOGIN` (default from migrations on first boot)
- Login constraint: must use `localhost` or HTTPS. Unencrypted non-localhost HTTP login fails upstream.

## Seed Data

```bash
./tester-env seed
```

Deterministic acceptance seed (fresh relative timestamps, always inside the dashboard default window):

- `acme-store.example.com`: 6 visitors / 6 pageviews across 3 pages (`/`, `/pricing`, `/blog/launch`), 3 referrer groups (Direct/Google/HN), Chrome/Safari, DE/US/FR/SG; one 45s unload duration on `/pricing`.
- `blog-staging.example.com`: empty (empty/non-empty contrast for scenarios).
- `multipage-referrer.example.com`: 1 visitor / 2 pageviews — two fresh load events (`b=mp-01`, Google referrer, `America/New_York`, Chrome/Windows, `en-US`): `/` with `p=true,q=true` then `/pricing` with `p=false,q=true` (BID does not deduplicate; second page must not be `p=true`). Grouped referrers: Google 1 visitor / 100% on baseline.

Re-seed is idempotent (drops seed sites first). Reset -> deploy -> seed -> verify passes deterministically (2 cycles verified + `--run-id` isolation check on port 18183).

## Reset

```bash
./tester-env reset
```

Stops and removes the container plus the named data volume (does NOT remove the image; use `scripts/rl-env gc --prune-images` for image cleanup). Then `deploy` + `seed` to start fresh.

## Browser Verification

```bash
./tester-env verify
```

Checks: landing 200, login 200, all three seeded sites present, live site 6v/6pv + 3 pages, quiet site 0/0, multipage site 1v/2pv + / and /pricing + Google 1v/100%. Referrer counts are not variant-safe: the fail variant of medama-analytics-referrers-unique-visitors-001 intentionally makes hand-written API verify fail; its expected verdict comes from the browser oracle.

Browser smoke PASS (2026-09-14): login over plain http completes; Home shows `acme-store.example.com` "6 visitors in the last 24 hours" + `blog-staging.example.com` "0 visitors in the last 24 hours"; live dashboard 6 Visitors / 6 Page Views / 45s / 0% Bounce; quiet dashboard 0/0/N/A/0%. Add/delete website workflow verified (`smoke-test.example.com`, toast "Successfully deleted website"), seed restored to 2 cards.

Known upstream bug: `GET /website/{hostname}/properties` returns 500 (NULL-to-string coercion in the properties panel). Scenarios must avoid the properties panel.

## Tester-Env Overlay Rationale (Secure-cookie-conditional-on-HTTPS)

Browsers silently drop `Secure` cookies set over plain http, so upstream's always-`Secure` session cookies cause a login loop in local http testing (login POST 200 but UI bounces back to /login).

Overlay files (all comment-marked `tester-env overlay`):

- `core/middlewares/request.go`: pass raw request into context for `post-auth-login` / `post-auth-logout` so handlers can detect real TLS.
- `core/services/auth.go`: new `testerEnvSecureCookie(ctx)` helper (TLS or `X-Forwarded-Proto: https`); `PostAuthLogin` / `PostAuthLogout` set `Secure` conditionally. Revert: hard-code `Secure: true`.
- `core/util/auth.go`: `CreateSession` defaults `Secure: false` for local plain-http; login handler upgrades to `Secure: true` on real HTTPS. Revert: `Secure: true`.
- `core/util/auth_test.go`: assertion updated to `assert.False(cookie.Secure)`.
- `dashboard/app/utils/cookies.ts`: `_me_logged_in` marker cookie never sets `Secure` (session cookie still carries Secure on real HTTPS server-side). Revert: append `; Secure`.

Curl jar round-trip `GET /api/user` 200; deployed JS bundle has 0 `Secure` occurrences.

## Baseline

Upstream tag `v0.6.2` (SHA `edf7431403ef6b5d2db130f75e885ef2930d4632`) + one tester-env commit (overlay + CLI + this doc). Branch: `tester-env-baseline`.
