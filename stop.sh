#!/usr/bin/env bash
# FlightScan — stop API + Angular dev server
echo "Stopping FlightScan…"
tmux kill-session -t fs-api 2>/dev/null && echo "  Stopped API (fs-api)"     || echo "  API session not running"
tmux kill-session -t fs-web 2>/dev/null && echo "  Stopped web (fs-web)"     || echo "  Web session not running"

# Belt-and-suspenders
pkill -f "go run \." 2>/dev/null && echo "  Killed stray go run process" || true
pkill -f "ng serve"   2>/dev/null && echo "  Killed stray ng serve process" || true

echo "Done."
