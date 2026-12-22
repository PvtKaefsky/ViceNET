package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const toolsPython = `
import ctypes, importlib.util, io, json, sys, types
from unittest import mock

def load(path, **stubs):
    sys.modules.update(stubs)
    spec = importlib.util.spec_from_file_location("tool", path)
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m

if not hasattr(ctypes, "windll"):
    ctypes.windll = mock.MagicMock()
ptt = load(sys.argv[1], winsound=mock.MagicMock())
clock = [0.0]
ptt.time = types.SimpleNamespace(time=lambda: clock[0], sleep=lambda s: clock.__setitem__(0, clock[0] + s))
ptt.threading = types.SimpleNamespace(Thread=lambda target, daemon: types.SimpleNamespace(start=target))
heard = [(16, 7, "Привет, как дела"), (24, 8, "Поехали")]
feed = lambda: json.dumps([{"kind": "player", "id": i, "text": t} for at, i, t in heard if clock[0] >= at]).encode()
ptt.urllib = types.SimpleNamespace(request=types.SimpleNamespace(urlopen=lambda url, timeout: io.BytesIO(feed())))
said = []
ptt._notify_async = said.append
ptt._log = lambda s: None
ptt._watch_whisper_transcript(3)
clock[0] = 8.0
ptt._watch_whisper_transcript(3)
assert said == ['"Привет, как дела"', '"Поехали"'], said
clock[0] = 20.0
ptt._watch_whisper_transcript(3)
assert len(said) == 2, said
heard, clock[0] = [], 0.0
ptt._watch_whisper_transcript(3)
assert said[2:] == ["Mic: nothing heard"] and 30 <= clock[0] < 60, (said, clock)

mods = {n: mock.MagicMock() for n in ("app", "app.logging_config", "app.services", "app.services.voice_cache", "app.services.voice_prep")}
sync = load(sys.argv[2], **mods)
sync.shutil = types.SimpleNamespace(which=lambda n: n)
sync.subprocess = types.SimpleNamespace(run=lambda *a, **k: types.SimpleNamespace(returncode=0))
waits = []
def junk(text):
    def urlopen(req, timeout):
        waits.append(timeout)
        return io.BytesIO(json.dumps({"text": text}).encode())
    with mock.patch.object(sync.urllib.request, "urlopen", urlopen):
        return sync._whisper_is_junk(sync.Path("clip.wav"))
for text, want in (("Привет, как дела", False), ("I don't know", False), ("Нет! Нет! Нет!", True), ("No! No!", True), ("... 42", True)):
    assert junk(text) is want, text
assert min(waits) >= 30, waits
`

func Test_COMP_17_ToolsWaitForRussianTranscripts(t *testing.T) {
	if err := exec.Command("python3", "-c", "").Run(); err != nil {
		t.Skip("python3 does not run: ", err)
	}
	cmd := exec.Command("python3", "-B", "-c", toolsPython, filepath.Join("..", "tools", "controller_ptt.py"), filepath.Join("..", "tools", "pocket_tts_sync", "vicenet_sync.py"))
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "LOCALAPPDATA="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
