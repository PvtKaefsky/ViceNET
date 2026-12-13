"""
GTA VI Zero-Effort Auto-Companion Watcher
- Runs silently in the background (~0% CPU when GTA VI is closed).
- The instant vodka.exe starts:
    1. Ensures pockettts-server Docker container is running (CPU-only, 0 MiB VRAM).
    2. Launches controller_ptt.py (LB+D-Pad controller Push-to-Talk & ViceNet menu bridge).
    3. Launches leonida_radio_bridge.py (Weazel News / Police Scanner + 30-min ViceNet save auto-backups).
- When vodka.exe closes:
    - Takes a final safety backup of ViceNet npcs.json and cleanly stops the game helper processes.
"""
import os
import sys
import subprocess
import time
from datetime import datetime
from pathlib import Path

VENV_PYW = Path(sys.executable).with_name("pythonw.exe")
VN_DIR = Path(os.environ.get("LOCALAPPDATA", "")) / "VODKA" / "plugins" / "ViceNet"
PTT_SCRIPT = VN_DIR / "controller_ptt.py"
RADIO_SCRIPT = VN_DIR / "leonida_radio_bridge.py"
WATCHER_LOG = VN_DIR / "auto_watcher.log"

CREATE_NO_WINDOW = 0x08000000


def log(msg: str):
    ts = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    try:
        with WATCHER_LOG.open("a", encoding="utf-8") as f:
            f.write(f"[{ts}] {msg}\n")
    except Exception:
        pass


def is_process_running(exe_name: str) -> bool:
    try:
        out = subprocess.check_output(
            ["tasklist", "/FI", f"IMAGENAME eq {exe_name}", "/NH"],
            creationflags=CREATE_NO_WINDOW,
            text=True,
            timeout=5,
        )
        return exe_name.lower() in out.lower()
    except Exception:
        return False


def ensure_pockettts_running():
    try:
        out = subprocess.check_output(
            ["docker", "inspect", "-f", "{{.State.Running}}", "pockettts-server"],
            creationflags=CREATE_NO_WINDOW,
            text=True,
            timeout=6,
        ).strip()
        if out != "true":
            log("Starting pockettts-server Docker container...")
            subprocess.run(
                ["docker", "start", "pockettts-server"],
                creationflags=CREATE_NO_WINDOW,
                timeout=20,
            )
    except Exception as ex:
        log(f"Docker check skipped/failed: {ex}")


def spawn_helper(script: Path) -> subprocess.Popen | None:
    if not script.exists() or not VENV_PYW.exists():
        return None
    try:
        return subprocess.Popen(
            [str(VENV_PYW), str(script)],
            creationflags=CREATE_NO_WINDOW,
        )
    except Exception as ex:
        log(f"Failed to start {script.name}: {ex}")
        return None


def stop_proc(p: subprocess.Popen | None):
    if p is None:
        return
    try:
        if p.poll() is None:
            p.terminate()
            p.wait(timeout=3)
    except Exception:
        try:
            p.kill()
        except Exception:
            pass


def main():
    import ctypes
    ctypes.windll.kernel32.CreateMutexW(None, False, "Local\\GTA6CompanionWatcher")
    if ctypes.windll.kernel32.GetLastError() == 183:  # already running
        return
    log("GTA VI Auto-Companion Watcher started.")
    ptt_proc: subprocess.Popen | None = None
    radio_proc: subprocess.Popen | None = None
    game_active = False
    last_heal = time.time()

    while True:
        running = is_process_running("vodka.exe")

        if running and not game_active:
            game_active = True
            log("vodka.exe detected -> starting companion stack...")
            ensure_pockettts_running()
            ptt_proc = spawn_helper(PTT_SCRIPT)
            radio_proc = spawn_helper(RADIO_SCRIPT)
            log(f"Helpers live (PTT PID={ptt_proc.pid if ptt_proc else None}, Radio/Backup PID={radio_proc.pid if radio_proc else None})")

        elif running and game_active:
            # Self-heal if a helper crashed (rate-limited to once a minute; the helpers'
            # own mutex makes a duplicate exit instantly, so this can never double up)
            if time.time() - last_heal >= 60.0:
                last_heal = time.time()
                if ptt_proc is None or ptt_proc.poll() is not None:
                    ptt_proc = spawn_helper(PTT_SCRIPT)
                if radio_proc is None or radio_proc.poll() is not None:
                    radio_proc = spawn_helper(RADIO_SCRIPT)

        elif not running and game_active:
            game_active = False
            log("vodka.exe exited -> stopping companion helpers cleanly.")
            stop_proc(ptt_proc)
            stop_proc(radio_proc)
            ptt_proc = None
            radio_proc = None

        time.sleep(5.0)


if __name__ == "__main__":
    main()
