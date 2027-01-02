#!/bin/bash
set -uo pipefail

OUT=${CHECKS_OUT:-/results/checks.jsonl}
WORK=${CHECKS_WORK:-/work}
LIMIT=1800
QUICKSTART_LIMIT=3000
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
    (cd "$scratch/tree" && timeout -k 10 "$QUICKSTART_LIMIT" bash -euo pipefail -c "$command" < /dev/null)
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
  kept=$(cat "$relations".damaged-* 2> /dev/null)
  echo "dashboard-settings -> POST /api/settings with a wrong volume: ${refused:-none}, hearing_radius 45 after it: ${radius:-none}, POST with a valid radius: ${saved:-none}"
  echo "saves -> damaged relationships.json kept as relationships.json.damaged-*: ${kept:-none}"
  [ "$refused" = 400 ] && [ "$radius" = 45 ] && [ "$saved" = 200 ] && status=pass
  [ "$kept" = "$damaged" ] && saves=pass
fi
record dashboard-settings "$status" "$(elapsed "$start")"
record saves "$saves" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
if [ "$built" = pass ]; then
  serve offers 8095 '{"port":8095,"language":"ru","tts_engine":"off","game_master":false}'
  timeout -k 10 120 python3 - http://127.0.0.1:8095 << 'PY' && status=pass
import json, socket, sys, time, urllib.error, urllib.request

CROSS, DOWN = 0xC3, 0xCC
PED, PLAYER, NOBODY = "1" * 32, "f" * 32, "0" * 32
ANSWERS = ["Принять", "Отклонить", "Отклонить (молча)"]
STEP = "Что сделать: Добраться до места: the pier"
game = socket.create_connection(("127.0.0.1", 18095), timeout=10)
game.settimeout(0.05)
unread, page = b"", []


def api(path, body=None):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(sys.argv[1] + path, data, {"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=10) as answer:
            return json.load(answer)
    except urllib.error.HTTPError as error:
        sys.exit(f"job-offer -> {path} answers {error.code}: {error.read().decode(errors='replace').strip()}")


def send(**message):
    game.sendall(json.dumps(message).encode() + b"\n")


def press(button):
    send(t="key", vk=button, down=True)
    send(t="key", vk=button, down=False)


def snapshot():
    send(t="snap", ms=int(time.time() * 1000), weather={}, cam={"y": -3, "z": 1},
         player={"id": PLAYER, "hp": 200, "maxhp": 200, "male": True, "aim": NOBODY},
         clock={"h": 21, "m": 5, "dow": 6, "day": 4, "mon": 6, "yr": 2026},
         peds=[{"id": PED, "x": 2, "y": 2, "male": True, "human": True, "hp": 200}])


def wait(what, ready):
    global unread, page
    end = time.monotonic() + 15
    while time.monotonic() < end:
        snapshot()
        try:
            unread += game.recv(65536)
        except socket.timeout:
            pass
        *lines, unread = unread.split(b"\n")
        for line in lines:
            name, _, view = line.decode().partition("\t")
            if name == "APPPHONE":
                page = [item.split("\x1f") for item in view.split("\x1d")]
        if ready():
            return
    sys.exit(f"job-offer -> no {what}, last phone page: {page}")


def rows():
    return [(item[0], item[1]) for item in page if item[0] in ("s", "S")]


def picked(answer):
    return lambda: rows() == [("S" if a == answer else "s", a) for a in ANSWERS]


def offer(title):
    quest = api("/api/v1/quests", {
        "title": title, "giverId": giver, "offer": True, "message": "Нужна помощь на пирсе.",
        "locations": {"pier": {"x": 300, "y": 300, "label": "the pier"}},
        "objectives": [{"type": "GoToLocation", "params": {"locationKey": "pier"}}]})
    return quest["id"]


def state(quest):
    job = api("/api/v1/quests/" + quest)
    return job["status"], job["decisionMode"]


send(t="hello", v="1.1.0", pid=1, game=1021, hook=302)
send(t="app_bridge", kit=True, phone=True, hud=True, aud=False, pad=True)
wait("person near the player", lambda: any(n["id"] == PED for n in api("/api/npcs")["nearby"]))
giver = api("/api/fw/persistent/persist", {"id": PED})["vn_id"]
api("/api/v1/relationships", {"a": PED, "b": "player", "contact": True})

refused = offer("Первое дело")
send(t="app_ev", e="phone_open")
wait("contact on the phone", lambda: any(item[0] == "C" for item in page))
press(CROSS)
wait("Russian answers with the first one picked", picked(ANSWERS[0]))
if not any(item[0] == "q" and STEP in item[1] for item in page):
    sys.exit(f"job-offer -> no Russian job card with {STEP!r}: {page}")
press(DOWN)
wait("second answer picked after Down", picked(ANSWERS[1]))
press(CROSS)
wait("job declined after Cross", lambda: state(refused) == ("declined", "explicit"))

wait("phone page without the answers after the decline", lambda: not rows())
accepted = offer("Второе дело")
wait("answers to the second offer", picked(ANSWERS[0]))
press(CROSS)
wait("job in progress after Cross", lambda: state(accepted)[0] == "in_progress")
print(f"job-offer -> Down and Cross: {state(refused)[0]}, Cross: {state(accepted)[0]}")
PY
  halt
fi
record job-offer "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
if [ "$built" = pass ]; then
  serve maker 8096 '{"port":8096,"language":"ru"}'
  timeout -k 10 60 python3 - http://127.0.0.1:8096 << 'PY' && status=pass
import json, sys, urllib.error, urllib.request


def fetch(path, body=None):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(sys.argv[1] + path, data, {"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=30) as answer:
            return answer.read().decode()
    except urllib.error.HTTPError as error:
        sys.exit(f"mission-maker -> {path} answers {error.code}")


texts = ["Mission maker", "Write this mission"]
page = fetch("/")
absent = [text for text in texts if text not in page]
if absent:
    sys.exit(f"mission-maker -> not on the dashboard page: {absent}")
lists = json.loads(fetch("/api/v1/quests/blocks"))
parts, templates = lists["blocks"], lists["templates"]
if not parts or not templates:
    sys.exit(f"mission-maker -> {len(parts)} parts, {len(templates)} templates")
texts += [part["label"] for part in parts] + [template[key] for template in templates for key in ("name", "seed")]
russian = json.loads(fetch("/api/i18n/translate", {"strings": texts}))["dict"]
english = [text for text in texts if not any("\u0400" <= c <= "\u04ff" for c in russian.get(text, ""))]
if english:
    sys.exit(f"mission-maker -> no Russian for {english}")
print(f"mission-maker -> {russian[texts[0]]}: {len(parts)} parts and {len(templates)} templates in Russian")
PY
  halt
fi
record mission-maker "$status" "$(elapsed "$start")"

start=$EPOCHREALTIME
status=fail
if [ "$built" = pass ]; then
  serve texts 8097 '{"port":8097,"language":"ru"}'
  timeout -k 10 60 python3 - http://127.0.0.1:8097 << 'PY' && status=pass
import json, sys, urllib.request

texts = [
    "Game dialogue recognition", "Hybrid (native + speech-to-text where the game has no words)",
    "Scripted dialogue in context", "Show native NPC lines as subtitles", "Give new bios a workplace automatically",
    "Timeout / Context Deadline", "Parameters (JSON)",
    "Models (rotation) · temperature", "Test this role", "With / from", "Stages / why", "When / deadline",
    "Nothing under way.", "No offers.", "Relationship to you", "Home address", "not given to you",
    "no workplace on record", "their usual day", "you gave them this workplace", "Log files on your PC",
    "Show in folder", "session log: everything, readable", "TV / radio", "someone (not placed)", "EMOTE SEARCH",
]
body = json.dumps({"strings": texts}).encode()
request = urllib.request.Request(sys.argv[1] + "/api/i18n/translate", body, {"Content-Type": "application/json"})
with urllib.request.urlopen(request, timeout=30) as answer:
    russian = json.load(answer)["dict"]
english = [text for text in texts if not any("\u0400" <= c <= "\u04ff" for c in russian.get(text, ""))]
if english:
    sys.exit(f"dashboard-texts -> no Russian for {english}")
print(f"dashboard-texts -> {len(texts)} texts of 2.5.10 to 2.5.15 in Russian")
PY
  halt
fi
record dashboard-texts "$status" "$(elapsed "$start")"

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
scenarios quest-words RUORD 36 37 38 39 40 41 42 43
scenarios off-road WAIT 10 11 12 13
scenarios check-words RUORD {45..60}
scenarios reply-pieces TALK {37..42}
scenarios ru-dialogue TALK 31 33 34 35 36
scenarios place-names PHONE 33 34 35 36 37 38
scenarios companion-words RUORD {61..71}
scenarios suggestion-bubbles PHONE 42 43
scenarios old-copy COPY 1
scenarios memories MEM 7 8 9 10
scenarios memory-search STORE 34 35
scenarios answer-words RUORD {72..93}
scenarios action-choice TALK 44 45 46 47
scenarios repeated-line TALK 48
scenarios fight-shout TALK 49
scenarios save-question PAD 17 18 19
scenarios second-answer ENG 26
scenarios new-texts I18N {31..39}
scenarios menu-texts MENU 10 11
scenarios woman-voice SPCH 18
scenarios spoken-prices RUORD 94 95 96 98
scenarios talk-words RUORD 101 102 103 104
scenarios new-actions TALK 51 52 53
scenarios russian-names TALK 54 55 56 57
scenarios purchase-question PAD {20..27}
scenarios trade-texts I18N {40..46}
scenarios dance-menu MENU 12
scenarios old-place-names PHONE 45
scenarios own-places TALK 58 59 60
scenarios property-jobs TALK 61 62 63
scenarios property-texts I18N 49 50 51 52
scenarios drive-words RUORD {105..111}
scenarios people-words RUORD 112 113 114 115 120
scenarios activity-words RUORD {116..119}
scenarios order-actions TALK 64 65
scenarios companion-guns GUN 12
scenarios auto-speech SPCH 19
scenarios game-date-age RUORD 121
scenarios activity-menu MENU 13 15 16
scenarios order-texts I18N {53..56}
scenarios snapshot-restore STORE 36
scenarios leave-words RUORD 122
scenarios focus-names CYRNAME {15..19}
scenarios line-meaning RUORD {123..126}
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

for check in "phone-tile:fork_phone_tile_test.sh fork_phone_letters_test.sh" plugin-natives:fork_plugin_check.sh settings-steps:fork_settings_steps_test.sh; do
  start=$EPOCHREALTIME
  status=pass
  for script in ${check#*:}; do
    bash "$WORK/plugin/tests/$script" || status=fail
  done
  record "${check%%:*}" "$status" "$(elapsed "$start")"
done

named() {
  local start=$EPOCHREALTIME status=pass check=$1 script="$WORK/plugin/tests/$2" id
  shift 2
  for id in "$@"; do
    grep -q -- "$id" "$script" && continue
    echo "$check -> no test for $id"
    status=fail
  done
  if [ "$status" = pass ]; then
    case $script in
      *.luau) bash "$WORK/probe/luau_load.sh" "$WORK/plugin/src/vicenet.cpp" "$WORK/plugin/tests" || status=fail ;;
      *.cpp) bash "$WORK/plugin/tests/fork_plugin_check.sh" || status=fail ;;
      *) bash "$script" || status=fail ;;
    esac
  fi
  record "$check" "$status" "$(elapsed "$start")"
}
named phone-steps fork_phone_letters_test.sh PLUG-31 PLUG-32
named display-bubbles fork_phone_letters_test.sh PHONE-40 PHONE-43
named panel-bubbles fork_vicenet_apps_test.luau PHONE-41 PHONE-43
named passenger-notices fork_plugin_russian_check.cpp PLUG-33
