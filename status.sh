#!/usr/bin/env bash
# FlightScan — show the running status of API and web dev server.
# Usage: bash status.sh

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[0;33m'
CYAN='\033[0;36m'
DIM='\033[2m'
RESET='\033[0m'

ok()   { echo -e "  ${GREEN}✓${RESET} $*"; }
fail() { echo -e "  ${RED}✗${RESET} $*"; }
info() { echo -e "  ${DIM}$*${RESET}"; }

echo ""
echo -e "${CYAN}FlightScan — service status${RESET}"
echo "──────────────────────────────────────"

# ── API ───────────────────────────────────────────────────────────────────────
echo -e "\n${CYAN}API${RESET}  http://localhost:5050"

if curl -sf http://localhost:5050/health >/dev/null 2>&1; then
  HEALTH=$(curl -s http://localhost:5050/health 2>/dev/null)
  STATUS=$(echo "$HEALTH" | grep 'status:' | awk '{print $NF}')
  DB=$(echo "$HEALTH"     | grep 'database:' | awk '{print $NF}')
  USERS=$(echo "$HEALTH"  | grep 'users:' | awk '{print $2}')
  SEARCHES=$(echo "$HEALTH" | grep 'searches:' | awk '{print $2}')
  PROVIDER=$(echo "$HEALTH" | grep 'provider:' | awk '{print $NF}' 2>/dev/null)

  if [ "$STATUS" = "ok" ]; then
    ok "Running  [status: $STATUS  db: $DB  users: $USERS  searches: $SEARCHES]"
  else
    fail "Degraded [status: $STATUS  db: $DB]"
  fi

  # Last batch scan from the admin status endpoint (if accessible)
  ADMIN=$(curl -s http://localhost:5050/api/admin/status 2>/dev/null)
  LAST_SWEEP=$(echo "$ADMIN" | python3 -c "
import sys, json
try:
  d = json.load(sys.stdin)
  ls = d.get('lastSweep')
  if ls:
    print(f\"last scan: {ls['ranAt'][:19].replace('T',' ')} UTC  ({ls['totalSearches']} routes, {ls['improved']} drops)\")
  else:
    print('last scan: never')
  print(f\"next scan: {d['nextSweepAt'][:19].replace('T',' ')} UTC  (daily at {d['dailyScanHour']:02d}:00)\")
  print(f\"provider:  {d['provider']}\")
except: pass
" 2>/dev/null)
  if [ -n "$LAST_SWEEP" ]; then
    while IFS= read -r line; do
      info "  $line"
    done <<< "$LAST_SWEEP"
  fi

  # Check which tmux session owns it
  API_PID=$(ss -tlnp 2>/dev/null | awk '/5050/{match($0,/pid=([0-9]+)/,a); if(a[1]) print a[1]; exit}')
  if [ -n "$API_PID" ]; then
    info "  PID $API_PID  |  log: $HOME/.local/share/flightscan/api.log"
  fi
else
  fail "Not running  (nothing on :5050)"
  if tmux has-session -t fs-api 2>/dev/null; then
    info "  tmux session fs-api exists but process may have crashed"
    info "  last log: $(tail -1 $HOME/.local/share/flightscan/api.log 2>/dev/null || echo 'no log')"
  fi
fi

# ── Web ───────────────────────────────────────────────────────────────────────
echo -e "\n${CYAN}Web${RESET}  http://localhost:6002"

HTTP_CODE=$(curl -so /dev/null -w "%{http_code}" http://localhost:6002 2>/dev/null)
if [ "$HTTP_CODE" = "200" ] || [ "$HTTP_CODE" = "304" ]; then
  ok "Running  [HTTP $HTTP_CODE]"
  WEB_PID=$(ss -tlnp 2>/dev/null | awk '/6002/{match($0,/pid=([0-9]+)/,a); if(a[1]) print a[1]; exit}')
  if [ -n "$WEB_PID" ]; then
    info "  PID $WEB_PID  |  log: $HOME/.local/share/flightscan/web.log"
  fi
else
  fail "Not running  (HTTP $HTTP_CODE on :6002)"
  if tmux has-session -t fs-web 2>/dev/null; then
    info "  tmux session fs-web exists but may still be compiling"
    info "  last log: $(tail -2 $HOME/.local/share/flightscan/web.log 2>/dev/null | head -1 || echo 'no log')"
  fi
fi

# ── tmux sessions ─────────────────────────────────────────────────────────────
echo -e "\n${CYAN}tmux sessions${RESET}"
if tmux ls 2>/dev/null | grep -E 'fs-api|fs-web'; then
  : # already printed
else
  info "  none"
fi

echo ""
echo -e "${DIM}  bash run.sh   — start both services"
echo -e "  bash stop.sh   — stop both services${RESET}"
echo ""
