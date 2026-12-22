#!/usr/bin/env bash
# One-time migration: copy arisan_groups / arisan_participants / arisan_draws from
# my-notes.db into arisan.db. Safe to re-run; the destination keeps the
# user_id values (my-notes users.id) unchanged.
#
# Usage: ./migrate-from-my-notes.sh [MY_NOTES_DB] [ARISAN_DB]
set -euo pipefail

SRC="${1:-../my-notes/backend/data/my-notes.db}"
DST="${2:-data/arisan.db}"

if [ ! -f "$SRC" ]; then
  echo "source database not found: $SRC" >&2
  exit 1
fi
if ! command -v sqlite3 >/dev/null; then
  echo "sqlite3 CLI is required" >&2
  exit 1
fi
mkdir -p "$(dirname "$DST")"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# 1. Fresh destination: let the service schema (via the Go Migrate) be created
#    by running the binary? No — keep this script standalone: create the final
#    schema here.
cat > "$TMP/schema.sql" <<'SQL'
CREATE TABLE IF NOT EXISTS arisan_groups (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    amount INTEGER NOT NULL DEFAULT 0,
    cadence TEXT NOT NULL DEFAULT 'weekly',
    next_draw_at TEXT NOT NULL,
    cycle INTEGER NOT NULL DEFAULT 1,
    race_duration_seconds INTEGER NOT NULL DEFAULT 30,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS arisan_participants (
    id TEXT PRIMARY KEY,
    group_id TEXT NOT NULL,
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    won_at TEXT
);
CREATE TABLE IF NOT EXISTS arisan_draws (
    id TEXT PRIMARY KEY,
    group_id TEXT NOT NULL,
    participant_id TEXT NOT NULL,
    participant_name TEXT NOT NULL,
    drawn_at TEXT NOT NULL,
    cycle INTEGER NOT NULL,
    prev_next_draw_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_arisan_groups_user ON arisan_groups (user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_arisan_participants_group ON arisan_participants (group_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_arisan_participants_group_name ON arisan_participants (group_id, lower(name));
CREATE INDEX IF NOT EXISTS idx_arisan_draws_group ON arisan_draws (group_id, drawn_at DESC);
SQL
sqlite3 "$DST" < "$TMP/schema.sql"

# 2. Copy rows with explicit columns (source has no NOT NULLs to trip over and
#    the destination schema is ours). Use .mode insert with a custom wrapper:
#    we read rows as JSON and insert them, avoiding SQLite dump's own
#    BEGIN/COMMIT and its CREATE TABLE statements.
sqlite3 "$SRC" -json \
  "SELECT id, user_id, name, amount, cadence, next_draw_at, cycle, race_duration_seconds, created_at, updated_at FROM arisan_groups" \
  > "$TMP/groups.json"
sqlite3 "$SRC" -json \
  "SELECT id, group_id, name, created_at, won_at FROM arisan_participants" \
  > "$TMP/participants.json"
sqlite3 "$SRC" -json \
  "SELECT id, group_id, participant_id, participant_name, drawn_at, cycle, prev_next_draw_at FROM arisan_draws" \
  > "$TMP/draws.json"

python3 - "$TMP" "$DST" <<'PY'
import json, sqlite3, sys
tmp, dst = sys.argv[1], sys.argv[2]
con = sqlite3.connect(dst)
con.execute("PRAGMA foreign_keys=ON")

def load(name):
    with open(f"{tmp}/{name}.json") as f:
        raw = f.read().strip()
    return json.loads(raw) if raw else []

with con:
    for g in load("groups"):
        con.execute(
            """INSERT OR REPLACE INTO arisan_groups
               (id, user_id, name, amount, cadence, next_draw_at, cycle, race_duration_seconds, created_at, updated_at)
               VALUES (?,?,?,?,?,?,?,?,?,?)""",
            (g["id"], g["user_id"], g["name"], g["amount"], g["cadence"], g["next_draw_at"],
             g["cycle"], g["race_duration_seconds"], g["created_at"], g["updated_at"]),
        )
    for p in load("participants"):
        con.execute(
            "INSERT OR REPLACE INTO arisan_participants (id, group_id, name, created_at, won_at) VALUES (?,?,?,?,?)",
            (p["id"], p["group_id"], p["name"], p["created_at"], p.get("won_at")),
        )
    for d in load("draws"):
        con.execute(
            """INSERT OR REPLACE INTO arisan_draws
               (id, group_id, participant_id, participant_name, drawn_at, cycle, prev_next_draw_at)
               VALUES (?,?,?,?,?,?,?)""",
            (d["id"], d["group_id"], d["participant_id"], d["participant_name"], d["drawn_at"],
             d["cycle"], d.get("prev_next_draw_at")),
        )
con.close()
PY

echo "migrated from $SRC -> $DST"
sqlite3 "$DST" "SELECT 'groups', COUNT(*) FROM arisan_groups UNION ALL SELECT 'participants', COUNT(*) FROM arisan_participants UNION ALL SELECT 'draws', COUNT(*) FROM arisan_draws; SELECT id, name, user_id FROM arisan_groups;"
