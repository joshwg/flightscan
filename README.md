# FlightScan

FlightScan is a small-scale flight price tracker built for a limited user base.

## Product shape

- Go API with SQLite storage on a Railway-attached volume
- Daily search worker built into the API process
- **Angular 18** web app (Angular Material UI) for admin and end-user management
- Expo Android app shell for mobile access
- SMS delivery through ClickSend
- Email delivery through a Resend.com account using an API key

## Monorepo layout

```
apps/
  api/      Go backend, scheduler, SQLite schema, notification seams
  web/      Angular 18 + Angular Material web interface
  mobile/   Expo React Native Android client
```

## Core constraints

- Small number of users
- Maximum 20 tracked searches per user
- Cabin classes: economy, plus, business, first
- Airline include/exclude lists up to 10 each
- One-way or round-trip
- Flex dates from exact date to ±3 days
- Round-trip return date must be after departure date

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Health check |
| GET | `/api/users` | List all users |
| POST | `/api/users` | Create user |
| GET | `/api/users/{id}` | Get user |
| PUT | `/api/users/{id}` | Update user |
| DELETE | `/api/users/{id}` | Delete user (cascades) |
| GET | `/api/users/{id}/searches` | List user's searches |
| POST | `/api/users/{id}/searches` | Create search |
| GET | `/api/searches/{id}` | Get search |
| PUT | `/api/searches/{id}` | Update search |
| DELETE | `/api/searches/{id}` | Delete search |
| POST | `/api/searches/{id}/run` | Manually trigger a price check |
| GET | `/api/searches/{id}/snapshots` | Price history |

## Backend state

The backend is fully scaffolded and validated. Search execution returns mock fare data until a real flights provider is wired in.

## Next integration points

- Replace mock search provider in `apps/api/internal/search/service.go`
- Wire ClickSend REST API in `apps/api/internal/notify/notify.go`
- Wire Gmail SMTP in `apps/api/internal/notify/notify.go`
- Add authentication before exposing to broader audiences

## Local run

**API** (default port 5050):

```bash
wsl -- bash -lc "cd /mnt/c/Users/josh/Docs/lab/flightscan/apps/api && go run ."
```

**Web** (Angular dev server on port 6002, proxies API calls to :5050):

```bash
wsl -- bash -lc "cd /mnt/c/Users/josh/Docs/lab/flightscan/apps/web && npm install && npm start -- --port 6002"
```

**Mobile:**

```bash
wsl -- bash -lc "cd /mnt/c/Users/josh/Docs/lab/flightscan/apps/mobile && npm install && npx expo start --android"
```

## Environment variables (API)

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_ADDRESS` | `:5050` | Listen address |
| `DATABASE_PATH` | `flightscan.db` | SQLite file path |
| `DAILY_SEARCH_HOUR` | `8` | Hour (UTC) to run daily sweeps |
| `EMAIL_FROM_ADDRESS` | `alerts@example.com` | Gmail sender address |
| `CLICKSEND_USERNAME` | — | ClickSend account username |
| `CLICKSEND_API_KEY` | — | ClickSend API key |
| `GMAIL_SMTP_USERNAME` | — | Gmail address |
| `GMAIL_SMTP_APP_PASSWORD` | — | Gmail app password |
