package main

import (
	"os/exec"
	"testing"
)

func runLLWScript(t *testing.T, script string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	cmd := exec.Command(py, "-B", "-c", llwStub+script)
	cmd.Env = append(cmd.Environ(), "PYTHONIOENCODING=utf-8")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

const llwStub = `
import sys, json, time
from datetime import datetime, timedelta, timezone
from pathlib import Path
sys.path.insert(0, "llw")
import leonida_living_world as w
sent, language, calls = [], "ru", {}
def fake(method, path, body=None, timeout=6.0, base=""):
    if method == "POST":
        sent.append((path, body))
        return {}
    if path == "/config?key=language":
        return {"key": "language", "value": language}
    if path == "/phone/contacts":
        return [{"vn_id": "c1", "name": "Ann"}]
    assert not path.startswith("/api/") or base == "http://127.0.0.1:8080", base
    if path.startswith("/api/calls?"):
        return [{k: v for k, v in c.items() if k != "input"} for c in calls.values()]
    if path.startswith("/api/calls/"):
        return calls[int(path.rsplit("/", 1)[1])]
    return None
w.api_req = fake
w.save_state = lambda state: None
w.log = lambda msg: None
def world():
    return json.loads(json.dumps(w.DEFAULT_STATE))
def said(line, source, state, mic, locs=()):
    now = time.time()
    timers = {k: now for k in ("last_tick", "last_news", "last_gossip", "last_narration", "last_director_hook")}
    w.handle_event({"eventType": "dialogue_player", "data": {"dialogue": line, "source": source, "listener": "Ann"}}, state, timers, list(locs), mic)
mic = w.MicToneMonitor()
`

func Test_EVT_2_LivingWorldTextsRussian(t *testing.T) {
	runLLWScript(t, `
import re
summaries = []
state = world()
timers = {k: time.time() for k in ("last_tick", "last_news", "last_gossip", "last_narration", "last_director_hook")}
for ev in ({"eventType": "wanted_level_changed", "data": {"stars": 3}}, {"eventType": "wanted_lost", "data": {"stars": 3}},
           {"eventType": "explosion", "data": {}}, {"eventType": "fight", "data": {}}, {"eventType": "assault", "data": {}}, {"eventType": "robbery", "data": {}}):
    w.handle_event(ev, state, timers, [], mic)
    summaries.append(state["rumors"][-1])
assert len({r["summary"] for r in summaries}) == 6
def texts(state):
    sent.clear()
    w.director_spark_hook(state)
    return [b["text"] for p, b in sent if p == "/phone/npc-text"]
cases = [dict(world(), rumors=[r]) for r in summaries] + [world()]
w.random.random = lambda: 0.0
for reason in ("fight", "assault", "robbery"):
    state = world()
    state["nemeses"] = {"Rex": {"id": "x", "score": 1, "tier": "Rival", "reason": reason, "district": "Vice City"}}
    cases.append(state)
for state in cases:
    language = "ru"
    out = texts(state)
    assert len(out) == 1, out
    left = out[0].replace("Vice City", "")
    assert re.search("[а-я]", left) and not re.search("[A-Za-z]", left), out
    language = "en"
    out = texts(state)
    assert len(out) == 1 and not re.search("[а-яё]", out[0], re.I), out
assert texts(cases[-1]) == ["Don't think I forgot about robbery in Vice City. Watch your back around Vice City."]
assert texts(world()) == ["Slow night out here. You around Vice City? Got something to tell you in person."]
`)
}

func Test_EVT_12_LoudnessFromSpeechTime(t *testing.T) {
	runLLWScript(t, `
def heard(line, ago, seconds, i=1):
    at = datetime.now(timezone.utc) - timedelta(seconds=ago)
    calls[i] = {"id": i, "kind": "stt", "error": "", "preview": line, "input": "%.1f s of microphone audio" % seconds, "time": at.isoformat()}
def level(ago, rms):
    mic.levels.append((time.time() - ago, rms))
def tone(line, source):
    state = world()
    said(line, source, state, mic)
    return state["voice_tone"]
line = "Let's go see the boats"
heard("something else", 5, 2.0, 9)
heard(line, 16, 2.0)
level(17, 0.08)
for ago in (12, 8, 4, 0.5):
    level(ago, 0.01)
assert tone(line, "voice") == "calm and conversational", tone(line, "voice")
assert tone(line, "typed") == "calm and conversational"
assert tone("A line nobody transcribed", "voice") == "calm and conversational"
assert tone("Stop it!! Now!!", "typed") == "shouting / aggressive and loud"
when, calls[1]["time"] = calls[1]["time"], "bad"
mic.levels.clear()
level(17, 0.3)
assert tone(line, "voice") == "calm and conversational"
calls[1]["time"] = when
mic.levels.clear()
level(17, 0.01)
level(1, 0.3)
assert tone(line, "voice") == "speaking in a low, quiet whisper"
mic.levels.clear()
level(17, 0.3)
level(1, 0.01)
assert tone(line, "voice") == "shouting / aggressive and loud"
long = "I want to tell you a long story about the boats " * 4
heard(long[:139] + "…", 16, 2.0)
assert tone(long.strip(), "voice") == "shouting / aggressive and loud"
`)
}

func Test_EVT_13_RussianOrders(t *testing.T) {
	runLLWScript(t, `
locs = w.load_locations(Path("../package"))
assert len(locs) > 1000
def marker(line):
    sent.clear()
    state = world()
    said(line, "voice", state, mic, locs)
    names = [b["text"].removeprefix("МЕТКА: ") for p, b in sent if p == "/notify"]
    assert len(names) == len([p for p, b in sent if p == "/waypoint"])
    return names[0] if names else None, len(state["obligations"])
name, promised = marker("Поставь метку на пляж")
assert name.endswith("Beach") and promised == 0, name
assert marker("Я обещаю") == (None, 1)
for line, end in {
    "поставь мне точку на карте на аэропорт, пожалуйста": "Airport",
    "Проложи маршрут до больницы сейчас": "Hospital",
    "Отвези меня в полицейский участок": "Police Station",
    "Поехали на участок": "Police Station",
    "Мне поставь метку на пляж": "Beach",
    "Поехали к Марине": None,
    "Отвези меня к церкви": "Church",
    "Поехали на заправку": "Gas Station",
    "Отметь пляж": "Beach",
    "Маршрут до вокзала": "Train Station",
    "Поставь метку на Vice City Casino": "Vice City Casino",
    "Set a waypoint to the airport": None,
    "Set a waypoint to Tingle Ocean Beach": "Tingle Ocean Beach",
    "Take me to Vice City Casino": "Vice City Casino",
    "Не ставь метку на пляж": None,
    "Поехали домой": None,
    "Поставь метку на барбершоп": None,
    "Поехали отсюда, быстро": None,
}.items():
    got = marker(line)[0]
    assert got is None if end is None else got and got.endswith(end), (line, got)
for line, want in {
    "Не обещаю": 0, "Я ничего не обещаю": 0, "Клянусь, это не я": 1, "Я тебе должен": 1, "Я тебе должна сотню": 1, "Я должен тебе денег": 1,
    "Я должен тебе сказать кое-что": 0, "Я тебе должен признаться": 0, "Ты должен мне": 0,
    "Я тебе должен пять баксов": 1, "Я тебе должен двадцать": 1, "Я тебе должна двести за ночь": 1, "Я должен тебе кое-что сказать": 0, "Я тебе должен всё объяснить": 0,
    "Вдвойне заплачу тебе": 1, "Не стоит на меня рассчитывать": 0, "Можешь смело рассчитывать на меня": 1, "Можешь не рассчитывать на меня": 0, "Я тебе должен за эти два дня": 1, "Встретимся на пляже": 1, "Заплачу тебе завтра": 1,
    "Можешь на меня рассчитывать": 1, "Рассчитывай на меня": 1, "Не рассчитывай на меня": 0, "Я тебя прикрою": 1, "Я тебя не прикрою": 0, "Прикрою тебя": 1,
    "I promise": 1, "I owe you": 1, "Hello": 0,
}.items():
    assert marker(line)[1] == want, line
`)
}

func Test_EVT_14_LivingWorldNotices(t *testing.T) {
	runLLWScript(t, `
events = ({"eventType": "dialogue_player", "data": {"dialogue": "set a waypoint to Ocean Beach", "source": "typed"}},
          {"eventType": "wanted_level_changed", "data": {"stars": 3}}, {"eventType": "explosion", "data": {}})
def notices():
    sent.clear()
    state = world()
    state["district"] = "Little Haiti"
    for ev in events:
        w.handle_event(ev, state, dict.fromkeys(("last_tick", "last_news", "last_gossip", "last_narration", "last_director_hook"), 0.0), [("Ocean Beach", 1.0, 2.0, 3.0)], mic)
    return [b["text"] for p, b in sent if p == "/notify"]
assert notices() == ["МЕТКА: Ocean Beach", "СКАНЕР VCPD: погоня, район Little Haiti, звёзд розыска: 3", "WEAZEL NEWS: взрыв, район Little Haiti"], sent
language = "en"
assert notices() == ["GPS SET: Ocean Beach", "VCPD SCANNER: 3-star pursuit in Little Haiti", "WEAZEL NEWS: Explosion reported in Little Haiti"], sent
`)
}
