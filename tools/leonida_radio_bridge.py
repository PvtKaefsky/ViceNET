"""
Leonida Live Police Scanner / Weazel News Audio Bridge + ViceNet Save Auto-Backup
- Runs 100% on CPU (0 MiB VRAM), strictly active while vodka.exe is foreground.
- Synthesizes short, realistic radio-filtered Police Dispatch / Weazel News bulletins
  using your local Pocket-TTS server (http://127.0.0.1:49112) when notable world events
  happen (storms rolling in, chases cooling down, or major ViceNet NPC diary/rumor updates).
- Strict 3.5-minute cooldown between bulletins so it NEVER talks over or spams conversations.
- Automatically takes rolling timestamped backups of ViceNet's npcs.json every 30 minutes
  (keeping the newest 12 snapshots in saves/default/_backups/).
"""
import ctypes
import hashlib
import io
import json
import os
import random
import shutil
import time
import urllib.request
import wave
import winsound
from datetime import datetime
from pathlib import Path

import numpy as np

VODKA_DIR = Path(os.environ.get("LOCALAPPDATA", "")) / "VODKA"
VISE_LOG = VODKA_DIR / "vise.log"
SAVES_DIR = VODKA_DIR / "plugins" / "ViceNet" / "saves" / "default"
NPCS_JSON = SAVES_DIR / "npcs.json"
BACKUP_DIR = SAVES_DIR / "_backups"
LOG_FILE = VODKA_DIR / "plugins" / "ViceNet" / "leonida_radio_bridge.log"

TTS_URL = "http://127.0.0.1:49112/v1/audio/speech"
VICENET_NPCS_URL = "http://127.0.0.1:8080/api/npcs"

# Calm, crisp studio voices for dispatcher & Weazel News anchor
DISPATCH_VOICE = "design-voice-e59fa938-8884-49d8-b462-4f9e20e9150a"
NEWS_VOICE = "design-voice-102f8fb1-c8fb-4a94-9091-1f5e8554958e"
FALLBACK_VOICE = "alba"

MIN_BULLETIN_COOLDOWN_S = 300.0  # 5 minutes minimum between broadcasts (never spammy)
BACKUP_INTERVAL_S = 1800.0       # 30 minutes rolling backup
MAX_BACKUPS = 12

user32 = ctypes.windll.user32
kernel32 = ctypes.windll.kernel32
psapi = ctypes.windll.psapi
PROCESS_QUERY_LIMITED_INFORMATION = 0x1000


def log(msg: str):
    ts = datetime.now().strftime("%H:%M:%S")
    line = f"[{ts}] {msg}\n"
    try:
        with LOG_FILE.open("a", encoding="utf-8") as f:
            f.write(line)
    except Exception:
        pass


def is_vodka_foreground() -> bool:
    hwnd = user32.GetForegroundWindow()
    if not hwnd:
        return False
    pid = ctypes.c_ulong()
    user32.GetWindowThreadProcessId(hwnd, ctypes.byref(pid))
    if not pid.value:
        return False
    hproc = kernel32.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, False, pid.value)
    if not hproc:
        return False
    try:
        buf = ctypes.create_unicode_buffer(260)
        size = ctypes.c_ulong(260)
        if kernel32.QueryFullProcessImageNameW(hproc, 0, buf, ctypes.byref(size)):
            return os.path.basename(buf.value).lower() == "vodka.exe"
    finally:
        kernel32.CloseHandle(hproc)
    return False


def apply_radio_filter_wav(wav_bytes: bytes, gain: float = 0.28) -> bytes:
    """Apply subtle radio bandpass + gentle ducking so bulletins sit naturally in the mix."""
    with wave.open(io.BytesIO(wav_bytes), "rb") as wf:
        sr = wf.getframerate()
        nch = wf.getnchannels()
        sw = wf.getsampwidth()
        raw = wf.readframes(wf.getnframes())

    if sw != 2:
        return wav_bytes

    samples = np.frombuffer(raw, dtype=np.int16).astype(np.float32) / 32768.0
    if nch > 1:
        samples = samples.reshape(-1, nch).mean(axis=1)

    # Lightweight FFT bandpass (320 Hz .. 3400 Hz) for authentic police/car-radio warmth
    n = len(samples)
    if n > 256:
        spec = np.fft.rfft(samples)
        freqs = np.fft.rfftfreq(n, d=1.0 / sr)
        mask = (freqs >= 300.0) & (freqs <= 3500.0)
        spec[~mask] *= 0.12
        samples = np.fft.irfft(spec, n=n).astype(np.float32)

    # Gentle radio squelch chirp (40ms subtle tone at start/end)
    chirp_n = int(0.035 * sr)
    t = np.linspace(0, 0.035, chirp_n, dtype=np.float32)
    chirp = np.sin(2.0 * np.pi * 1050.0 * t) * 0.04 * np.hanning(chirp_n)

    samples = np.clip(samples * gain, -0.85, 0.85)
    out = np.concatenate([chirp, samples, chirp * 0.7])
    pcm16 = (np.clip(out, -0.95, 0.95) * 32767.0).astype(np.int16)

    buf = io.BytesIO()
    with wave.open(buf, "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(sr)
        wf.writeframes(pcm16.tobytes())
    return buf.getvalue()


def speak_radio(text: str, voice: str):
    if not is_vodka_foreground():
        return False
    for v in (voice, FALLBACK_VOICE):
        try:
            payload = json.dumps({
                "model": "pocket-tts",
                "voice": v,
                "input": text,
                "response_format": "wav",
            }).encode("utf-8")
            req = urllib.request.Request(
                TTS_URL,
                data=payload,
                headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(req, timeout=12) as resp:
                wav_data = resp.read()
            if len(wav_data) > 1000:
                filtered = apply_radio_filter_wav(wav_data, gain=0.28)
                winsound.PlaySound(filtered, winsound.SND_MEMORY)
                log(f"Broadcast ({v[:16]}): {text}")
                return True
        except Exception:
            continue
    return False


def maybe_backup_vicenet(last_hash: str) -> str:
    """Create a timestamped snapshot of npcs.json if it changed; keep latest MAX_BACKUPS."""
    if not NPCS_JSON.exists():
        return last_hash
    try:
        raw = NPCS_JSON.read_bytes()
        h = hashlib.sha256(raw).hexdigest()
        if h == last_hash:
            return last_hash
        BACKUP_DIR.mkdir(parents=True, exist_ok=True)
        stamp = datetime.now().strftime("%Y%m%d_%H%M%S")
        dst = BACKUP_DIR / f"npcs_{stamp}.json"
        shutil.copy2(NPCS_JSON, dst)

        # Prune old snapshots beyond MAX_BACKUPS
        snaps = sorted(BACKUP_DIR.glob("npcs_*.json"), key=lambda p: p.stat().st_mtime, reverse=True)
        for old in snaps[MAX_BACKUPS:]:
            try:
                old.unlink()
            except Exception:
                pass
        log(f"Auto-backup saved: {dst.name} ({len(raw)//1024} KB, {min(len(snaps), MAX_BACKUPS)} snapshots kept)")
        return h
    except Exception as ex:
        log(f"Auto-backup error: {ex}")
        return last_hash


def fetch_latest_diary_snippet(seen_diaries: set) -> str | None:
    """Check ViceNet /api/npcs for a fresh NPC diary entry to turn into a short street rumor."""
    try:
        with urllib.request.urlopen(VICENET_NPCS_URL, timeout=4) as r:
            data = json.loads(r.read().decode("utf-8"))
        npcs = data if isinstance(data, list) else data.get("npcs", [])
        candidates = []
        for npc in npcs:
            if not isinstance(npc, dict):
                continue
            name = (npc.get("name") or "").strip()
            diary = npc.get("diary") or npc.get("diaries") or []
            if not name or not isinstance(diary, list) or not diary:
                continue
            latest = diary[-1]
            text = latest.get("text", "") if isinstance(latest, dict) else str(latest)
            text = " ".join(text.split()).strip()
            if len(text) < 25 or len(text) > 220:
                continue
            key = f"{name}:{text[:60]}"
            if key not in seen_diaries:
                candidates.append((key, name, text))
        if not candidates:
            return None
        key, name, text = random.choice(candidates)
        seen_diaries.add(key)
        # Keep only first sentence for crisp 4-second radio flash
        first = text.split(".")[0].strip()
        if len(first) > 130:
            first = first[:127] + "..."
        return f"Weazel Leonida street beat. Word around town from {name}: {first}."
    except Exception:
        return None


def main():
    kernel32.CreateMutexW(None, False, "Local\\LeonidaRadioBridge")
    if kernel32.GetLastError() == 183:  # ERROR_ALREADY_EXISTS -> another copy runs
        return
    log("Leonida Radio Bridge + Auto-Backup Watchdog started (CPU-only, 0 MiB VRAM).")

    # Take an immediate initial backup on startup
    last_backup_hash = maybe_backup_vicenet("")
    last_backup_at = time.time()

    # Seed existing diaries so we only announce genuinely NEW events
    seen_diaries = set()
    try:
        with urllib.request.urlopen(VICENET_NPCS_URL, timeout=4) as r:
            data = json.loads(r.read().decode("utf-8"))
        npcs = data if isinstance(data, list) else data.get("npcs", [])
        for npc in npcs:
            if not isinstance(npc, dict):
                continue
            name = (npc.get("name") or "").strip()
            for entry in (npc.get("diary") or npc.get("diaries") or []):
                text = entry.get("text", "") if isinstance(entry, dict) else str(entry)
                seen_diaries.add(f"{name}:{' '.join(text.split())[:60]}")
    except Exception:
        pass

    # Seek to end of vise.log so we only react to live new events
    log_pos = VISE_LOG.stat().st_size if VISE_LOG.exists() else 0
    last_bulletin_at = time.time() - 120.0  # allow first bulletin after ~90s
    last_npc_poll_at = time.time()

    while True:
        now = time.time()

        # 1. Rolling 30-min ViceNet save backup
        if now - last_backup_at >= BACKUP_INTERVAL_S:
            last_backup_hash = maybe_backup_vicenet(last_backup_hash)
            last_backup_at = now

        # 2. Watch vise.log for live weather storms & police cooldowns
        pending_msg = None
        pending_voice = DISPATCH_VOICE

        if VISE_LOG.exists():
            try:
                sz = VISE_LOG.stat().st_size
                if sz < log_pos:
                    log_pos = 0
                if sz > log_pos:
                    with VISE_LOG.open("r", encoding="utf-8", errors="ignore") as f:
                        f.seek(log_pos)
                        chunk = f.read()
                        log_pos = f.tell()
                    for line in chunk.splitlines():
                        if "leonida_coastal_weather: transitioning -> thunder" in line:
                            pending_msg = "Weazel Weather alert. A fast-moving tropical thunderstorm is rolling over Leonida. Watch for slick roads and heavy surf."
                            pending_voice = NEWS_VOICE
                        elif "leonida_coastal_weather: transitioning -> rain" in line:
                            pending_msg = "Leonida Coast traffic update. Tropical rain moving across Vice Beach. Take it easy on the causeways."
                            pending_voice = NEWS_VOICE
                        elif "BRAWL HEAT COOLED" in line or "ESCAPED POLICE" in line:
                            pending_msg = "All units, dispatch. Visual lost on suspect. Return to routine patrol across Vice City."
                            pending_voice = DISPATCH_VOICE
            except Exception:
                pass

        # 3. Every 45s check for fresh autonomous ViceNet NPC diary/rumor updates
        if pending_msg is None and (now - last_npc_poll_at >= 45.0):
            last_npc_poll_at = now
            if now - last_bulletin_at >= MIN_BULLETIN_COOLDOWN_S:
                rumor = fetch_latest_diary_snippet(seen_diaries)
                if rumor:
                    pending_msg = rumor
                    pending_voice = NEWS_VOICE

        # 4. Play bulletin if cooldown passed and GTA VI is foreground
        if pending_msg and (now - last_bulletin_at >= MIN_BULLETIN_COOLDOWN_S):
            if speak_radio(pending_msg, pending_voice):
                last_bulletin_at = time.time()

        time.sleep(2.5)


if __name__ == "__main__":
    main()
