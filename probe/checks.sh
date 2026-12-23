#!/bin/bash
set -uo pipefail

OUT=${CHECKS_OUT:-/results/checks.jsonl}
WORK=${CHECKS_WORK:-/work}
LIMIT=1200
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

scratch=$(mktemp -d)
built=fail
git clone -q "$WORK" "$scratch/tree" && (cd "$scratch/tree/companion" && timeout "$LIMIT" go build -o "$scratch/vicenet-linux" .) && built=pass
serve() {
  mkdir -p "$scratch/$1"
  printf '%s' "$3" > "$scratch/$1/config.json"
  "$scratch/vicenet-linux" -dir "$scratch/$1" > "$scratch/$1.log" 2>&1 &
  pid=$!
  for _ in $(seq 300); do
    curl -s -o /dev/null "http://127.0.0.1:$2/api/i18n" && break
    sleep 0.1
  done
}
halt() {
  kill "$pid" 2> /dev/null
  wait "$pid" 2> /dev/null
}

start=$EPOCHREALTIME
status=fail
if [ "$built" = pass ]; then
  url=http://127.0.0.1:8092
  serve chrome 8092 '{"port":8092}'
  language=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' --data '{"code":"ru"}' "$url/api/language")
  value=$(curl -s "$url/api/i18n" | python3 -c 'import json, sys; print((json.load(sys.stdin).get("dict") or {}).get("Open segments", ""))')
  halt
  echo "ru-chrome -> POST /api/language: ${language:-none}, GET /api/i18n Open segments: ${value:-none}"
  [ "$language" = 200 ] && python3 -c 'import sys; sys.exit(not any("\u0400" <= c <= "\u04ff" for c in sys.argv[1]))' "$value" && status=pass
fi
record ru-chrome "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
if [ "$built" = pass ]; then
  url=http://127.0.0.1:8093
  prefer='Предпочитать рядом с домом/работой'
  anywhere='Где угодно'
  serve choices 8093 "{\"port\":8093,\"language\":\"ru\",\"default_tone\":\"нейтрально\",\"speaker_strictness\":\"сбалансированный\",\"plugins\":{\"intel\":{\"enabled\":true,\"settings\":{\"pick_close\":\"$prefer\",\"pick_friends\":\"$prefer\",\"pick_acq\":\"$prefer\",\"pick_enemies\":\"$anywhere\",\"pick_gang\":\"$anywhere\"}}}}"
  settings=$(curl -s "$url/api/settings" | python3 -c 'import json, sys; d = json.load(sys.stdin); print(d.get("default_tone"), d.get("speaker_strictness"))')
  intel=$(curl -s "$url/api/fw/plugins" | python3 -c 'import json, sys; v = next(p["values"] for p in json.load(sys.stdin) if p["id"] == "intel"); print("|".join(str(v.get(k)) for k in ("pick_close", "pick_friends", "pick_acq", "pick_enemies", "pick_gang")))')
  halt
  echo "ru-choices -> GET /api/settings default_tone and speaker_strictness: ${settings:-none}, GET /api/fw/plugins intel picks: ${intel:-none}"
  [ "$settings" = "neutral balanced" ] && [ "$intel" = "Prefer near home/work|Prefer near home/work|Prefer near home/work|Anywhere|Anywhere" ] && status=pass
fi
record ru-choices "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
saves=fail
if [ "$built" = pass ]; then
  url=http://127.0.0.1:8094
  damaged='{"a|player":{"a'
  relations="$scratch/panel/saves/default/relationships.json"
  mkdir -p "$(dirname "$relations")"
  printf '%s' "$damaged" > "$relations"
  serve panel 8094 '{"port":8094,"hearing_radius":45}'
  refused=$(curl -s -o /dev/null -w '%{http_code}' -X POST --data '{"hearing_radius":30,"volume":"loud"}' "$url/api/settings")
  radius=$(curl -s "$url/api/settings" | python3 -c 'import json, sys; print(json.load(sys.stdin).get("hearing_radius"))')
  saved=$(curl -s -o /dev/null -w '%{http_code}' -X POST --data '{"hearing_radius":30}' "$url/api/settings")
  halt
  kept=$(cat "$relations.bad" 2> /dev/null)
  echo "dashboard-settings -> POST /api/settings with a wrong volume: ${refused:-none}, hearing_radius 45 after it: ${radius:-none}, POST with a valid radius: ${saved:-none}"
  echo "saves -> damaged relationships.json kept as relationships.json.bad: ${kept:-none}"
  [ "$refused" = 400 ] && [ "$radius" = 45 ] && [ "$saved" = 200 ] && status=pass
  [ "$kept" = "$damaged" ] && saves=pass
fi
record dashboard-settings "$status" "$(elapsed "$start")"
record saves "$saves" "$(elapsed "$start")"

scenarios() {
  local start=$EPOCHREALTIME status=fail check=$1 family=$2 ids id
  shift 2
  ids=$(IFS='|'; echo "$*")
  if [ -x "$scratch/companion.test" ]; then
    (cd "$scratch/tree/companion" && timeout "$LIMIT" "$scratch/companion.test" -test.v -test.run "^Test_${family}_($ids)_") > "$scratch/$check.txt" 2>&1 && status=pass
    grep -E '^ *--- (FAIL|SKIP)|^panic' "$scratch/$check.txt"
    for id in "$@"; do
      grep -q "^--- PASS: Test_${family}_${id}_" "$scratch/$check.txt" && continue
      echo "$check -> no passing test for $family-$id"
      status=fail
    done
  fi
  record "$check" "$status" "$(elapsed "$start")"
}
[ "$built" = pass ] && (cd "$scratch/tree/companion" && timeout "$LIMIT" go test -c -o "$scratch/companion.test" .)
scenarios ru-speech SPCH 1 2 4 6 9
scenarios ru-orders RUORD 1 4 5 10 27
rm -rf -- "$scratch"

start=$EPOCHREALTIME
status=fail
if bash "$WORK/probe/luau_load.sh" "$WORK/plugin/src/vicenet.cpp" "$WORK/plugin/tests"; then
  status=pass
  if [ -f "$WORK/plugin/tests/fork_luau_load_test.sh" ]; then
    bash "$WORK/plugin/tests/fork_luau_load_test.sh" || status=fail
  fi
fi
record luau-load "$status" "$(elapsed "$start")"

for check in "phone-tile:fork_phone_tile_test.sh fork_phone_letters_test.sh" plugin-natives:fork_plugin_check.sh; do
  start=$EPOCHREALTIME
  status=pass
  for script in ${check#*:}; do
    bash "$WORK/plugin/tests/$script" || status=fail
  done
  record "${check%%:*}" "$status" "$(elapsed "$start")"
done
