#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────────────────────
# seed-reference-data.sh
#
# Loads airlines and airports from the seeddata CSVs into the FlightScan
# SQLite database. Safe to re-run — existing rows are replaced.
#
# Usage:
#   bash scripts/seed-reference-data.sh
#   DATABASE_PATH=/custom/path.db bash scripts/seed-reference-data.sh
# ──────────────────────────────────────────────────────────────────────────────
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SEED_DIR="$REPO_DIR/seeddata"
DB_PATH="${DATABASE_PATH:-$HOME/.local/share/flightscan/flightscan.db}"

if [ ! -f "$DB_PATH" ]; then
  echo "ERROR: Database not found at $DB_PATH"
  echo "       Start the API at least once so migrations run, then re-run this script."
  exit 1
fi

if ! command -v python3 &>/dev/null; then
  echo "ERROR: python3 is required"
  exit 1
fi

echo "Database : $DB_PATH"
echo "Seed dir : $SEED_DIR"
echo ""

python3 - "$DB_PATH" "$SEED_DIR" << 'PYEOF'
import csv, sqlite3, sys, pathlib

db_path  = sys.argv[1]
seed_dir = pathlib.Path(sys.argv[2])

con = sqlite3.connect(db_path)
cur = con.cursor()

# ── Airlines ──────────────────────────────────────────────────────────────────
airlines_csv = seed_dir / "airlines.csv"
if not airlines_csv.exists():
    print(f"ERROR: {airlines_csv} not found"); sys.exit(1)

with open(airlines_csv, encoding="utf-8") as f:
    rows = list(csv.DictReader(f))

cur.execute("DELETE FROM ref_airlines")
cur.executemany(
    "INSERT INTO ref_airlines (iata, icao, name, country) VALUES (?,?,?,?)",
    [(r["iata"].strip(), r.get("icao","").strip(), r["name"].strip(), r["country"].strip())
     for r in rows]
)
print(f"Airlines : {len(rows):>4} rows loaded  (ref_airlines)")

# ── Airports ──────────────────────────────────────────────────────────────────
airports_csv = seed_dir / "airports.csv"
if not airports_csv.exists():
    print(f"ERROR: {airports_csv} not found"); sys.exit(1)

with open(airports_csv, encoding="utf-8") as f:
    rows = list(csv.DictReader(f))

cur.execute("DELETE FROM ref_airports")
cur.executemany(
    "INSERT INTO ref_airports (iata, icao, name, city, country, timezone) VALUES (?,?,?,?,?,?)",
    [(r["iata"].strip(), r.get("icao","").strip(), r["name"].strip(),
      r["city"].strip(), r["country"].strip(), r["timezone"].strip())
     for r in rows]
)
print(f"Airports : {len(rows):>4} rows loaded  (ref_airports)")

con.commit()
con.close()
print("")
print("Done — reference data is up to date.")
PYEOF
