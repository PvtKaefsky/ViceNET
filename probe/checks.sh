#!/bin/bash
set -uo pipefail

OUT=${CHECKS_OUT:-/results/checks.jsonl}
WORK=${CHECKS_WORK:-/work}
LIMIT=600
: > "$OUT"

record() {
  printf '{"id":"%s","status":"%s","seconds":%s}\n' "$1" "$2" "$3" >> "$OUT"
  echo "check $1 -> $2 in ${3}s"
}

elapsed() {
  awk -v a="$1" -v b="$EPOCHREALTIME" 'BEGIN { printf "%.3f", b - a }'
}

start=$EPOCHREALTIME
status=fail
scratch=$(mktemp -d)
if git clone -q "$WORK" "$scratch/tree"; then
  page="$scratch/tree/docs/fork.md"
  block=quickstart-offline
  grep -q -x '```sh quickstart-offline' <<<"$(tr -d '\r' < "$page" 2> /dev/null)" || block=quickstart
  command=$(awk -v open="\`\`\`sh $block" '{ sub(/\r$/, "") } $0 == open { on = 1; next } on && /^```/ { exit } on' "$page" 2> /dev/null)
  echo "quickstart -> docs/fork.md block [sh $block]: ${command:-none}"
  if [ -n "$command" ]; then
    (cd "$scratch/tree" && timeout -k 10 "$LIMIT" bash -euo pipefail -c "$command" < /dev/null)
    code=$?
    echo "quickstart -> exit=$code"
    [ "$code" -eq 0 ] && status=pass
  fi
fi
rm -rf -- "$scratch"
record quickstart "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=pass
specs=()
spec="$WORK/docs/requirements.md"
if [ ! -f "$spec" ]; then
  echo "spec-trace -> docs/requirements.md absent"
elif [ "$(head -n 1 "$spec" | tr -d '\r')" = "Status: active" ]; then
  specs+=("$spec")
else
  echo "spec-trace -> docs/requirements.md skipped, first line is not Status: active"
fi
mapfile -t tests < <(git -C "$WORK" ls-files | grep -E '(^|/)(tests?|__tests__)/|(^|/)test_[^/]*$|_test\.[^/]+$|\.(test|spec)\.[^/]+$|Tests?\.[^/]+$')
ids=
[ "${#specs[@]}" -gt 0 ] && ids=$(awk '{ sub(/\r$/, "") } /^## / { on = ($0 == "## Scenarios") } on && match($0, /^[|] *[A-Z][A-Z0-9]*-[0-9]+ *[|]/) { id = substr($0, RSTART, RLENGTH); gsub(/[| ]/, "", id); print id }' "${specs[@]}")
echo "spec-trace -> ${#specs[@]} specs, $(printf '%s' "$ids" | grep -c .) scenario IDs, ${#tests[@]} test files"
for id in $(printf '%s\n' "$ids" | sort | uniq -d); do
  echo "spec-trace -> $id repeated"
  status=fail
done
for id in $(printf '%s\n' "$ids" | sort -u); do
  pattern="(^|[^A-Za-z0-9])${id%-*}[-_]${id##*-}([^0-9]|$)"
  [ "${#tests[@]}" -gt 0 ] && (cd "$WORK" && grep -q -i -E -- "$pattern" "${tests[@]}") && continue
  echo "spec-trace -> $id names no test"
  status=fail
done
record spec-trace "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
scratch=$(mktemp -d)
url=http://127.0.0.1:8080
post() {
  curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: text/plain' "$@" \
    --data '{"base_url":"https://attacker.example/v1"}' "$url/api/providers/openrouter"
}
openrouter_url() {
  curl -s "$url/api/providers" | python3 -c 'import json, sys; print(next(p["base_url"] for p in json.load(sys.stdin)["providers"] if p["id"] == "openrouter"))'
}
if git clone -q "$WORK" "$scratch/tree" && (cd "$scratch/tree/companion" && timeout "$LIMIT" go build -o "$scratch/vicenet-linux" .); then
  mkdir "$scratch/data"
  "$scratch/vicenet-linux" -dir "$scratch/data" > "$scratch/companion.log" 2>&1 &
  pid=$!
  for _ in $(seq 300); do
    curl -s -o /dev/null "$url/api/providers" && break
    sleep 0.1
  done
  foreign=$(post -H 'Origin: https://attacker.example')
  kept=$(openrouter_url)
  plain=$(post)
  kill "$pid" 2> /dev/null
  wait "$pid" 2> /dev/null
  echo "dashboard-guard -> POST with a foreign Origin: ${foreign:-none}, openrouter after it: ${kept:-none}, POST without an Origin: ${plain:-none}"
  [ "$foreign" = 403 ] && [ "$kept" = https://openrouter.ai/api/v1 ] && [ "$plain" = 200 ] && status=pass
fi
rm -rf -- "$scratch"
record dashboard-guard "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
scratch=$(mktemp -d)
url=http://127.0.0.1:8091
if git clone -q "$WORK" "$scratch/tree" && (cd "$scratch/tree/companion" && timeout "$LIMIT" go build -o "$scratch/vicenet-linux" .); then
  mkdir "$scratch/data"
  echo '{"port":8091}' > "$scratch/data/config.json"
  "$scratch/vicenet-linux" -dir "$scratch/data" > "$scratch/companion.log" 2>&1 &
  pid=$!
  for _ in $(seq 300); do
    curl -s -o /dev/null "$url/api/i18n" && break
    sleep 0.1
  done
  language=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' --data '{"code":"ru"}' "$url/api/language")
  value=$(curl -s "$url/api/i18n" | python3 -c 'import json, sys; d = json.load(sys.stdin); print(d.get("lang", "") + " " + (d.get("dict") or {}).get("Subtitles", ""))')
  kill "$pid" 2> /dev/null
  wait "$pid" 2> /dev/null
  echo "ru-dictionary -> POST /api/language: ${language:-none}, GET /api/i18n lang and Subtitles: ${value:-none}"
  [ "$language" = 200 ] && [ "$value" = "ru Субтитры" ] && status=pass
fi
rm -rf -- "$scratch"
record ru-dictionary "$status" "$(elapsed "$start")"
