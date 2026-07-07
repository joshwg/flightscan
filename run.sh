#!/usr/bin/env bash
# FlightScan — start API (port 5050) + Angular dev server (port 6002)
# Both run in detached tmux sessions so they survive the calling shell.
#
# Usage:    bash run.sh
# Attach:   tmux attach -t fs-api      (Go API logs)
#           tmux attach -t fs-web      (Angular logs)
# Stop:     bash stop.sh
set -e

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$REPO_DIR/apps/api"
WEB_DIR="$REPO_DIR/apps/web"
LOG_DIR="$HOME/.local/share/flightscan"
DB_PATH="$LOG_DIR/flightscan.db"

# ─── Required: admin password ─────────────────────────────────────────────────
# Set FLIGHTSCAN_ADMIN_PWD in your shell or ~/.profile before running.
if [ -z "${FLIGHTSCAN_ADMIN_PWD:-}" ]; then
  echo "ERROR: FLIGHTSCAN_ADMIN_PWD is not set."
  echo "       export FLIGHTSCAN_ADMIN_PWD=yourpassword"
  exit 1
fi

# ─── Flight provider ──────────────────────────────────────────────────────────
# Default to mock if FLIGHT_PROVIDER is not set.
PROVIDER="${FLIGHT_PROVIDER:-mock}"

# Validate that required credentials are present before starting.
case "$PROVIDER" in
  mock) ;;
  duffel)
    if [ -z "${DUFFEL_API_KEY:-}" ]; then
      echo "ERROR: DUFFEL_API_KEY must be set when FLIGHT_PROVIDER=duffel"
      echo "       export DUFFEL_API_KEY=duffel_test_..."
      exit 1
    fi
    ;;
  rapidapi)
    if [ -z "${RAPIDAPI_KEY:-}" ]; then
      echo "ERROR: RAPIDAPI_KEY must be set when FLIGHT_PROVIDER=rapidapi"
      echo "       export RAPIDAPI_KEY=your_rapidapi_key"
      exit 1
    fi
    ;;
  *)
    echo "ERROR: Unknown FLIGHT_PROVIDER='$PROVIDER'  (valid: mock, duffel, rapidapi)"
    exit 1
    ;;
esac

mkdir -p "$LOG_DIR"

# ─── Kill any stale tmux sessions and lingering processes ────────────────────
tmux kill-session -t fs-api 2>/dev/null || true
tmux kill-session -t fs-web 2>/dev/null || true
sleep 1

PIDS=$(ss -tlnp 2>/dev/null | awk '/5050/{match($0,/pid=([0-9]+)/,a); if(a[1]) print a[1]}')
if [ -n "$PIDS" ]; then
  echo "  Killing stale processes on :5050: $PIDS"
  kill -9 $PIDS 2>/dev/null || true
  sleep 1
fi

# ─── API ──────────────────────────────────────────────────────────────────────
echo "Starting API on :5050  (provider: $PROVIDER) …"

# Build the env prefix for the API process, passing every provider credential
# explicitly so the tmux session has them regardless of its own environment.
API_ENV="DATABASE_PATH='$DB_PATH'"
API_ENV="$API_ENV FLIGHTSCAN_ADMIN_PWD='$FLIGHTSCAN_ADMIN_PWD'"
API_ENV="$API_ENV FLIGHT_PROVIDER='$PROVIDER'"

# Email via Resend (optional — omitted when key is not set)
if [ -n "${RESEND_API_KEY:-}" ]; then
  API_ENV="$API_ENV RESEND_API_KEY='${RESEND_API_KEY}'"
  API_ENV="$API_ENV RESEND_FROM_ADDRESS='${RESEND_FROM_ADDRESS:-onboarding@resend.dev}'"
fi

case "$PROVIDER" in
  duffel)
    API_ENV="$API_ENV DUFFEL_API_KEY='${DUFFEL_API_KEY}'"
    API_ENV="$API_ENV DUFFEL_BASE_URL='${DUFFEL_BASE_URL:-https://api.duffel.com}'"
    ;;
  rapidapi)
    API_ENV="$API_ENV RAPIDAPI_KEY='${RAPIDAPI_KEY}'"
    API_ENV="$API_ENV RAPIDAPI_HOST='${RAPIDAPI_HOST:-aerodatabox.p.rapidapi.com}'"
    API_ENV="$API_ENV RAPIDAPI_BASE_URL='${RAPIDAPI_BASE_URL:-https://aerodatabox.p.rapidapi.com}'"
    ;;
esac

tmux new-session -d -s fs-api -c "$API_DIR" \
  "eval \"$API_ENV\" go run . 2>&1 | tee '$LOG_DIR/api.log'"
echo "  tmux session: fs-api  |  log: $LOG_DIR/api.log"

# Wait for API (up to 30 s)
for i in $(seq 1 30); do
  if curl -sf http://localhost:5050/health >/dev/null 2>&1; then
    echo "  ✓ API ready"
    break
  fi
  if [ "$i" -eq 30 ]; then
    echo "  ✗ API did not start — last log:"
    tail -20 "$LOG_DIR/api.log"
    exit 1
  fi
  sleep 1
done

# Confirm the provider the API actually logged on startup.
LOGGED_PROVIDER=$(grep -m1 'flight provider:' "$LOG_DIR/api.log" 2>/dev/null | awk -F': ' '{print $NF}' || true)
if [ -n "$LOGGED_PROVIDER" ]; then
  echo "  provider: $LOGGED_PROVIDER"
fi

# ─── Angular dev server ────────────────────────────────────────────────────────
echo "Starting web dev server on :6002 …"
tmux new-session -d -s fs-web -c "$WEB_DIR" \
  "npm start -- --port 6002 2>&1 | tee '$LOG_DIR/web.log'"
echo "  tmux session: fs-web  |  log: $LOG_DIR/web.log"

for i in $(seq 1 24); do
  if curl -sf http://localhost:6002 >/dev/null 2>&1; then
    echo "  ✓ Web ready"
    break
  fi
  if [ "$i" -eq 24 ]; then
    echo "  ✗ Web did not start in 120 s — last log:"
    tail -30 "$LOG_DIR/web.log"
    exit 1
  fi
  echo "  [${i}] Compiling… ($(( i * 5 ))s)"
  sleep 5
done

# ─── Summary ──────────────────────────────────────────────────────────────────
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  FlightScan is running"
echo ""
echo "  Web      → http://localhost:6002"
echo "  API      → http://localhost:5050"
echo "  Provider → $PROVIDER"
echo ""
echo "  Attach to logs:"
echo "    tmux attach -t fs-api"
echo "    tmux attach -t fs-web"
echo ""
echo "  Run stop.sh to shut everything down"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
