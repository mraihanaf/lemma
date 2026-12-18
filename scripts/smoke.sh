#!/usr/bin/env bash
# Drives a running API through the todo lifecycle and records every exchange as evidence.
# Usage: BASE_URL=http://localhost:8080 scripts/smoke.sh
set -euo pipefail

BASE_URL=${BASE_URL:-http://localhost:8080}
OUT=${EVIDENCE_DIR:-.evidence/$(date +%Y%m%d-%H%M%S)}
mkdir -p "$OUT"
n=0
fail=0

step() {
  local name=$1 want=$2 method=$3 path=$4 body=${5:-}
  n=$((n + 1))
  local file
  file=$(printf '%s/%02d-%s.txt' "$OUT" "$n" "$name")
  local args=(-sS -X "$method" -o "$file.body" -w '%{http_code}' -H 'Content-Type: application/json')
  [[ -n $body ]] && args+=(--data "$body")
  local code
  code=$(curl "${args[@]}" "$BASE_URL$path") || code=000
  {
    echo "> $method $path"
    [[ -n $body ]] && echo "> $body"
    echo "< $code"
    cat "$file.body"
    echo
  } >"$file"
  LAST=$(cat "$file.body")
  rm -f "$file.body"
  local verdict=PASS
  if [[ $code != "$want" ]]; then verdict=FAIL; fail=1; fi
  printf '%s %-14s %s %s -> %s (want %s)\n' "$verdict" "$name" "$method" "$path" "$code" "$want" | tee -a "$OUT/summary.txt"
}

if ! served=$(curl -sSf "$BASE_URL/openapi.yaml" 2>&1); then
  echo "FAIL no API at $BASE_URL ($served). Start it with make watch, or set BASE_URL." | tee -a "$OUT/summary.txt"
  exit 1
fi
if ! diff -q <(printf '%s\n' "$served") api/openapi.yaml >/dev/null; then
  echo "FAIL the server at $BASE_URL runs different code than this checkout (api/openapi.yaml differs)." | tee -a "$OUT/summary.txt"
  echo "     Stop the stale server and run make watch, point BASE_URL at the right one, or run make generate." | tee -a "$OUT/summary.txt"
  exit 1
fi

step healthz 204 GET /healthz
step health 200 GET /health
jq -e '.status == "ok" and (.checks | length > 0) and all(.checks[]; . == "ok")' <<<"$LAST" >/dev/null || { echo "FAIL health reports a dependency down" | tee -a "$OUT/summary.txt"; fail=1; }
step create-todo 201 POST /todo '{"title":"smoke test"}'
id=$(jq -r '.id // empty' <<<"$LAST")
[[ -n $id ]] || { echo "FAIL create-todo returned no id" | tee -a "$OUT/summary.txt"; exit 1; }
step create-blank 422 POST /todo '{"title":"   "}'
step create-invalid 422 POST /todo '{"title":""}'
step get-todo 200 GET "/todo/$id"
step complete-todo 200 PATCH "/todo/$id" '{"done":true}'
step get-completed 200 GET "/todo/$id"
jq -e '.done == true' <<<"$LAST" >/dev/null || { echo "FAIL get-completed served a stale todo" | tee -a "$OUT/summary.txt"; fail=1; }
step list-done 200 GET "/todo?status=done&limit=100"
jq -e --argjson id "$id" 'any(.items[]; .id == $id)' <<<"$LAST" >/dev/null || { echo "FAIL list-done is missing the completed todo" | tee -a "$OUT/summary.txt"; fail=1; }
step list-bad-filter 422 GET "/todo?status=later"
step delete-todo 204 DELETE "/todo/$id"
step get-deleted 404 GET "/todo/$id"

echo "evidence: $OUT"
exit $fail
