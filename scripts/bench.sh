#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DB_CONTAINER="${DB_CONTAINER:-}"
SEED_COUNT="${SEED_COUNT:-5000}"
CONCURRENCY="${CONCURRENCY:-100}"
REQUESTS="${REQUESTS:-10000}"
HEY_BIN="${HEY_BIN:-$HOME/go/bin/hey}"
TMP_DIR="$(mktemp -d)"

cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

ensure_hey() {
  if [[ ! -x "$HEY_BIN" ]]; then
    GOBIN="$(dirname "$HEY_BIN")" go install github.com/rakyll/hey@latest
  fi
}

seed_postgres() {
  if [[ -z "$DB_CONTAINER" ]]; then
    return 0
  fi
  python3 <<'PY' >"$TMP_DIR/seed.sql"
count = int(__import__("os").environ["SEED_COUNT"])
base = __import__("os").environ["BASE_URL"]
print("BEGIN;")
print("INSERT INTO tags (name, created_at, updated_at) VALUES ('bench', NOW(), NOW()), ('generated', NOW(), NOW()) ON CONFLICT (name) DO NOTHING;")
for i in range(count):
    slug = f"bench-skill-{i:05d}"
    label = f"基准技能{i:05d}"
    desc = "Generated benchmark skill for search and list performance."
    package = f"{base}/api/v1/skills/{slug}/archive"
    manifest = f"{base}/api/v1/skills/{slug}/manifest"
    print(
        "INSERT INTO skills "
        "(name,label,slug,description,version,package_url,checksum_sha256,update_manifest_url,homepage_url,mode,created_at,updated_at) "
        f"VALUES ('{slug}','{label}','{slug}','{desc}','1.0.0','{package}','','{manifest}','','generic',NOW(),NOW()) "
        "ON CONFLICT (slug) DO NOTHING;"
    )
    print(
        "INSERT INTO skill_tags (skill_id, tag_id) "
        f"SELECT s.id, t.id FROM skills s CROSS JOIN tags t WHERE s.slug = '{slug}' AND t.name IN ('bench', 'generated') "
        "ON CONFLICT (skill_id, tag_id) DO NOTHING;"
    )
print("COMMIT;")
PY
  docker exec -i "$DB_CONTAINER" psql -q -v ON_ERROR_STOP=1 -U postgres -d skillhub <"$TMP_DIR/seed.sql"
}

warm_cache() {
  curl -fsS "$BASE_URL/api/v1/skills?query=bench&limit=20" >/dev/null
  curl -fsS "$BASE_URL/api/v1/skills?tag=bench&limit=20" >/dev/null
  curl -fsS "$BASE_URL/api/v1/skills/prompt-wizard" >/dev/null
}

bench_read() {
  "$HEY_BIN" -n "$REQUESTS" -c "$CONCURRENCY" "$BASE_URL/api/v1/skills?query=bench&limit=20" | tee "$TMP_DIR/list.txt"
  "$HEY_BIN" -n "$REQUESTS" -c "$CONCURRENCY" "$BASE_URL/api/v1/skills?tag=bench&limit=20" | tee "$TMP_DIR/tag-list.txt"
  "$HEY_BIN" -n "$REQUESTS" -c "$CONCURRENCY" "$BASE_URL/api/v1/skills/prompt-wizard" | tee "$TMP_DIR/detail.txt"
  "$HEY_BIN" -n "$REQUESTS" -c "$CONCURRENCY" "$BASE_URL/healthz" | tee "$TMP_DIR/healthz.txt"
}

bench_write() {
  cat >"$TMP_DIR/update.json" <<EOF
{"name":"prompt-wizard","label":"提示词向导","slug":"prompt-wizard","description":"Generate prompts and use it when users need prompt drafting help.","version":"1.1.0","package_url":"$BASE_URL/api/v1/skills/prompt-wizard/archive","update_manifest_url":"$BASE_URL/api/v1/skills/prompt-wizard/manifest","mode":"generic","tags":["bench","write"]}
EOF
  "$HEY_BIN" -n 2000 -c 20 -m PUT -T application/json -D "$TMP_DIR/update.json" "$BASE_URL/api/v1/skills/prompt-wizard" | tee "$TMP_DIR/write.txt"
}

main() {
  ensure_hey
  if [[ -n "$DB_CONTAINER" ]]; then
    seed_postgres
  fi
  warm_cache
  bench_read
  bench_write
}

main "$@"
