#!/usr/bin/env bash
# FlightScan — start API (port 5050) + Angular dev server (port 4200)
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

# ─── Admin password ───────────────────────────────────────────────────────────
# Set FLIGHTSCAN_ADMIN_PWD in your shell environment or in a local .env file
# before running this script.  It is intentionally NOT hardcoded here so it
# never ends up in git.
#
# Quick start:
#   export FLIGHTSCAN_ADMIN_PWD=yourpassword
#   bash run.sh
#
# Or keep it in ~/.bashrc / ~/.profile so it is always available.

if [ -z "${FLIGHTSCAN_ADMIN_PWD:-}" ]; then
  echo "ERROR: FLIGHTSCAN_ADMIN_PWD is not set."
  echo "       Export it before running:"
  echo "         export FLIGHTSCAN_ADMIN_PWD=yourpassword"
  exit 1
fi

mkdir -p "$LOG_DIR"

# ─── Kill any stale tmux sessions and lingering processes ────────────────────
tmux kill-session -t fs-api 2>/dev/null || true
tmux kill-session -t fs-web 2>/dev/null || true
sleep 1

# Force-kill anything still holding the API port so the new process can bind
PIDS=$(ss -tlnp 2>/dev/null | awk '/5050/{match($0,/pid=([0-9]+)/,a); if(a[1]) print a[1]}')
if [ -n "$PIDS" ]; then
  echo "  Killing stale processes on :5050: $PIDS"
  kill -9 $PIDS 2>/dev/null || true
  sleep 1
fi

# ─── API ──────────────────────────────────────────────────────────────────────
echo "Starting API on :5050 …"
tmux new-session -d -s fs-api -c "$API_DIR" \
  "DATABASE_PATH='$DB_PATH' FLIGHTSCAN_ADMIN_PWD='$FLIGHTSCAN_ADMIN_PWD' go run . 2>&1 | tee '$LOG_DIR/api.log'"
echo "  tmux session: fs-api  |  log: $LOG_DIR/api.log"

# Wait for API to be ready (up to 30 s)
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

# ─── Angular dev server ────────────────────────────────────────────────────────
echo "Starting web dev server on :4200 …"
tmux new-session -d -s fs-web -c "$WEB_DIR" \
  "npm start -- --port 4200 2>&1 | tee '$LOG_DIR/web.log'"
echo "  tmux session: fs-web  |  log: $LOG_DIR/web.log"

# Wait for Angular to compile and be ready (up to 120 s)
for i in $(seq 1 24); do
  if curl -sf http://localhost:4200 >/dev/null 2>&1; then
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
echo "  Web   → http://localhost:4200"
echo "  API   → http://localhost:5050"
echo ""
echo "  Attach to logs:"
echo "    tmux attach -t fs-api"
echo "    tmux attach -t fs-web"
echo ""
echo "  Run stop.sh to shut everything down"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
