#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STACK="${STACK:-postgres}"
BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
AUTH_TOKEN="${AUTH_TOKEN:-}"
TMP_DIR="$(mktemp -d)"
INSTALL_DIR="$TMP_DIR/install"
CLI_BIN="$TMP_DIR/skillhub-cli"
SELF_DIR="$TMP_DIR/self-upgrade"
REGISTRY_CONFIG="$TMP_DIR/registries.json"
export INSTALL_DIR

cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

mkdir -p "$INSTALL_DIR" "$SELF_DIR"

build_cli() {
  (cd "$ROOT_DIR" && go build -o "$CLI_BIN" ./cmd/skillhub-cli)
}

wait_for_health() {
  local url="$1"
  for _ in $(seq 1 90); do
    if curl -fsS "$url/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  echo "health check timeout: $url" >&2
  return 1
}

make_skill_zip() {
  local version="$1"
  local body="$2"
  local out="$3"
  local skill_dir="$TMP_DIR/skill-$version"
  mkdir -p "$skill_dir"
  cat >"$skill_dir/SKILL.md" <<EOF
---
name: prompt-wizard
label: 提示词向导
description: Generate prompts and use it when users need prompt drafting help.
---

# Prompt Wizard

## Instructions
$body
EOF
  (cd "$skill_dir" && zip -qr "$out" .)
}

upload_skill() {
  local version="$1"
  local zip_path="$2"
  if [[ -n "$AUTH_TOKEN" ]]; then
    curl -fsS -X POST -H "Authorization: Bearer $AUTH_TOKEN" "$BASE_URL/api/v1/skills/upload" \
      -F "version=$version" \
      -F "mode=generic" \
      -F "tags[]=prompt" \
      -F "tags[]=ai" \
      -F "file=@$zip_path;type=application/zip" >/dev/null
    return 0
  fi
  curl -fsS -X POST "$BASE_URL/api/v1/skills/upload" \
    -F "version=$version" \
    -F "mode=generic" \
    -F "tags[]=prompt" \
    -F "tags[]=ai" \
    -F "file=@$zip_path;type=application/zip" >/dev/null
}

assert_json_field() {
  local url="$1"
  local expr="$2"
  local expected="$3"
  local actual
  if [[ -n "$AUTH_TOKEN" ]]; then
    actual="$(curl -fsS -H "Authorization: Bearer $AUTH_TOKEN" "$url" | jq -r "$expr")"
  else
    actual="$(curl -fsS "$url" | jq -r "$expr")"
  fi
  if [[ "$actual" != "$expected" ]]; then
    echo "assertion failed for $url $expr: expected=$expected actual=$actual" >&2
    return 1
  fi
}

assert_homepage() {
  local headers body
  headers="$(mktemp)"
  body="$(mktemp)"
  curl -fsS -D "$headers" "$BASE_URL/" -o "$body" >/dev/null
  grep -qi '^content-type: text/html' "$headers"
  grep -q "skillhub" "$body"
  rm -f "$headers" "$body"
}

run_cli_flow() {
  "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" registry add e2e --api-base-url "$BASE_URL" --default >/dev/null
  if [[ -n "$AUTH_TOKEN" ]]; then
    printf '%s\n' "$AUTH_TOKEN" | "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" registry login e2e --token-stdin >/dev/null
  fi

  "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" --registry e2e search prompt --tag prompt | tee "$TMP_DIR/search.txt"
  grep -q "prompt-wizard" "$TMP_DIR/search.txt"
  grep -Eq "ai,prompt|prompt,ai" "$TMP_DIR/search.txt"

  "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" --registry e2e --install-dir "$INSTALL_DIR" install prompt-wizard
  [[ -f "$INSTALL_DIR/prompt-wizard/SKILL.md" ]]
  [[ -f "$INSTALL_DIR/skillhub.lock.json" ]]

  "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" --registry e2e --install-dir "$INSTALL_DIR" list --tag prompt | tee "$TMP_DIR/list.txt"
  grep -q "提示词向导" "$TMP_DIR/list.txt"
}

run_upgrade_flow() {
  local zip_v2="$TMP_DIR/prompt-wizard-v2.zip"
  make_skill_zip "1.1.0" "Updated instructions for v2." "$zip_v2"
  upload_skill "1.1.0" "$zip_v2"

  "$CLI_BIN" --registry-config "$REGISTRY_CONFIG" --registry e2e --install-dir "$INSTALL_DIR" upgrade prompt-wizard | tee "$TMP_DIR/upgrade.txt"
  grep -q "1.1.0" "$TMP_DIR/upgrade.txt"
  grep -q '"version": "1.1.0"' "$INSTALL_DIR/skillhub.lock.json"
}

run_self_upgrade_flow() {
  cp "$CLI_BIN" "$SELF_DIR/skillhub-cli"
  cat >"$SELF_DIR/version.json" <<EOF
{"version":"9.9.9","binary_url":"http://127.0.0.1:18080/skillhub-cli"}
EOF
  (
    cd "$SELF_DIR"
    python3 -m http.server 18080 >/dev/null 2>&1 &
    server_pid=$!
    trap "kill $server_pid" EXIT
    sleep 1
    "$SELF_DIR/skillhub-cli" self-upgrade --self-manifest-url http://127.0.0.1:18080/version.json
    kill $server_pid
  )
}

main() {
  command -v jq >/dev/null
  command -v zip >/dev/null
  build_cli
  wait_for_health "$BASE_URL"
  assert_homepage

  local zip_v1="$TMP_DIR/prompt-wizard-v1.zip"
  make_skill_zip "1.0.0" "Initial instructions for v1." "$zip_v1"
  upload_skill "1.0.0" "$zip_v1"

  assert_json_field "$BASE_URL/healthz" ".db.status" "up"
  assert_json_field "$BASE_URL/healthz" ".redis.status" "up"
  assert_json_field "$BASE_URL/healthz" ".storage.status" "up"
  assert_json_field "$BASE_URL/api/v1/skills?query=prompt" ".total" "1"
  assert_json_field "$BASE_URL/api/v1/skills?tag=prompt" ".total" "1"
  assert_json_field "$BASE_URL/api/v1/skills?tag=prompt&tag=ai" ".total" "1"
  assert_json_field "$BASE_URL/api/v1/skills/prompt-wizard" ".label" "提示词向导"

  run_cli_flow
  run_upgrade_flow
  run_self_upgrade_flow
}

main "$@"
