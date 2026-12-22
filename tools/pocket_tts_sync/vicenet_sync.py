"""Background auto-sync & smart voice casting for ViceNet.

Runs as a lightweight daemon inside `pockettts-server`:
  1. Tier 1 (Real In-Game Voice Cloning):
     Watches `voices/game/<HASH>` folders. Whenever ViceNet has harvested
     >= 2.5s of clean Silero-verified speech for a game voice hash, automatically
     overrides `{HASH: HASH}` so Pocket-TTS clones that character's real GTA VI voice.
  2. Tier 2 (Smart Age / Gender / Vibe Auto-Casting for ALL NPCs):
     Polls ViceNet's `/api/npcs` (`known` + `nearby`) and casts every unharvested
     NPC hash to a calm, studio-clean voice matching their true gender (fixing
     story model gender quirks like `cs_cal`), exact age bracket, and regional/role
     vibe (Keys/Southern locals, VCPD cops, young/mid/mature/elderly).
"""

import json
import os
import re
import shutil
import subprocess
import tempfile
import threading
import time
import urllib.request
from pathlib import Path

from app.logging_config import get_logger
from app.services.voice_cache import AUDIO_EXTENSIONS, collect_source_audio_files
from app.services.voice_prep import _get_silero_vad, _score_and_extract_clip

logger = get_logger('vicenet_sync')

SYNC_URL = os.environ.get('VICENET_SYNC_URL', '').rstrip('/')
WHISPER_URL = os.environ.get('VICENET_WHISPER_URL', 'http://host.docker.internal:8178').rstrip('/')
SYNC_INTERVAL_S = float(os.environ.get('VICENET_SYNC_INTERVAL_S', '15'))
MIN_SPEECH_SECONDS = 2.50
MIN_CLIP_SPEECH_S = 0.35
MIN_CLIP_AGE_S = 10.0

JUNK_TRANSCRIPT_RE = re.compile(
    r'(\*crying\*|\*scream|\*groan|\*grunt|\(dramatic music\)|\(music\)|\(dog barking\)|\[scream|\[music|♪)',
    re.I,
)

# Curated studio-clean voice catalog: (voice_id, is_male, age, tags)
# All verified calm, natural, non-screaming studio references (zero RNNoise needed).
VOICE_CATALOG: list[tuple[str, bool, int, tuple[str, ...]]] = [
    # --- MALE VOICES ---
    # Young (18-29)
    ('trusty-cherry-4050__design-voice-138d810f', True, 19, ('general',)),
    ('trusty-cherry-4050__design-voice-f44babcb', True, 19, ('street',)),
    ('snowy-river-7127__design-voice-acf470ea', True, 19, ('southern', 'keys')),
    ('snowy-river-7127__design-voice-1c7e159b', True, 21, ('southern', 'keys')),
    ('trusty-cherry-4050__design-voice-c4e5bd53', True, 25, ('general', 'working')),
    ('gta6_m_18_f0d8fd04', True, 25, ('street', 'general')),
    ('gta6_m_03_1141edac', True, 26, ('street', 'general')),
    ('snowy-river-7127__design-voice-5c6f399f', True, 28, ('southern', 'keys', 'working')),
    # Mid (30-49)
    ('trusty-cherry-4050__design-voice-ae20fa37', True, 31, ('cop', 'general')),
    ('trusty-cherry-4050__design-voice-28ee4838', True, 33, ('general',)),
    ('snowy-river-7127__design-voice-10ef1800', True, 34, ('general',)),
    ('snowy-river-7127__design-voice-36ede46b', True, 35, ('general', 'street')),
    ('snowy-river-7127__design-voice-5d350ee0', True, 35, ('southern', 'keys', 'working')),
    ('gta6_m_04_21ca9ba2', True, 36, ('general', 'working')),
    ('gta6_m_01_e4da2343', True, 38, ('general',)),
    ('gta6_m_12_96349c0b', True, 38, ('general', 'street')),
    ('gta6_m_08_4b882222', True, 40, ('general', 'cop')),
    ('gta6_m_13_a224ea3e', True, 42, ('cop', 'general')),
    ('snowy-river-7127__design-voice-f212328b', True, 45, ('general', 'working')),
    ('trusty-cherry-4050__design-voice-a6c69d31', True, 47, ('general',)),
    ('trusty-cherry-4050__design-voice-0ac37bae', True, 48, ('general',)),
    # Mature (50-69)
    ('trusty-cherry-4050__design-voice-6025e431', True, 54, ('general',)),
    ('trusty-cherry-4050__design-voice-8cfa5d8e', True, 55, ('general',)),
    ('gta6_m_14_b3f577fc', True, 56, ('general', 'deep')),
    ('snowy-river-7127__design-voice-3bb7ca76', True, 61, ('general', 'working')),
    ('snowy-river-7127__design-voice-aafd8123', True, 62, ('southern', 'keys', 'working')),
    ('snowy-river-7127__design-voice-f89d442d', True, 66, ('general', 'working')),
    # Elderly (70+)
    ('snowy-river-7127__design-voice-5cd2893f', True, 82, ('southern', 'keys', 'elderly')),
    # --- FEMALE VOICES ---
    # Young (18-29)
    ('trusty-cherry-4050__design-voice-7e214151', False, 19, ('general',)),
    ('trusty-cherry-4050__design-voice-61a505aa', False, 20, ('general',)),
    ('snowy-river-7127__design-voice-e736a3af', False, 21, ('general',)),
    ('gta6_f_10_efeefc36', False, 26, ('general',)),
    ('gta6_f_05_94cc5cfc', False, 27, ('general', 'street')),
    ('trusty-cherry-4050__design-voice-f55e18bc', False, 29, ('general',)),
    # Mid (30-49)
    ('snowy-river-7127__design-voice-fbb824d7', False, 35, ('southern', 'keys', 'general')),
    ('gta6_f_02_8fc096d7', False, 36, ('cop', 'general')),
    ('gta6_f_03_787f4292', False, 38, ('cop', 'general')),
    ('snowy-river-7127__design-voice-09d795c6', False, 45, ('southern', 'keys', 'general')),
    ('trusty-cherry-4050__design-voice-9c6801d4', False, 46, ('general',)),
    # Mature (50-69)
    ('trusty-cherry-4050__design-voice-a7dff2d7', False, 58, ('general',)),
    ('snowy-river-7127__design-voice-33a82a62', False, 60, ('southern', 'keys', 'general')),
    ('snowy-river-7127__design-voice-3d8c6c61', False, 64, ('general',)),
    ('trusty-cherry-4050__design-voice-dab5f0a3', False, 65, ('general',)),
    # Elderly (70+)
    ('snowy-river-7127__design-voice-46a6f73f', False, 77, ('southern', 'keys', 'elderly')),
    ('snowy-river-7127__design-voice-ee8142c0', False, 82, ('southern', 'keys', 'elderly')),
]

MALE_STORY_MODELS = {
    'cs_cal', 'cs_jason', 'cs_brian', 'cs_brian_heder', 'cs_raul', 'cs_raul_bautista',
    'cs_boobie', 'cs_boobie_ike', 'cs_drequan', 'cs_drequan_priest', 'cs_abel',
}
FEMALE_STORY_MODELS = {
    'cs_lucia', 'cs_shirley_baker', 'cs_keys_lady', 'cs_rhonda', 'cs_dorean',
    'cs_vicki', 'cs_mandy',
}


def _folder_signature(folder: Path) -> tuple[tuple[str, int, int], ...]:
    files = [
        p for p in folder.iterdir() if p.is_file() and p.suffix.lower() in AUDIO_EXTENSIONS
    ]
    files.sort(key=lambda p: p.name)
    return tuple((p.name, p.stat().st_size, int(p.stat().st_mtime)) for p in files)


def _fetch_json(url: str, timeout: float = 5.0):
    try:
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            return json.loads(resp.read().decode('utf-8', errors='replace'))
    except Exception:
        return None


def _post_overrides(base_url: str, overrides: dict[str, str]) -> bool:
    url = f'{base_url}/api/voices'
    payload = json.dumps({'overrides': overrides}).encode('utf-8')
    req = urllib.request.Request(
        url,
        data=payload,
        headers={'Content-Type': 'application/json'},
        method='POST',
    )
    try:
        with urllib.request.urlopen(req, timeout=8) as resp:
            return 200 <= resp.status < 300
    except Exception:
        return False


def _available_catalog(voices_path: Path) -> list[tuple[str, bool, int, tuple[str, ...]]]:
    stems: set[str] = set()
    for sub in ('library', 'bundled/library', 'npc'):
        d = voices_path / sub
        if d.is_dir():
            for f in d.iterdir():
                if f.is_file() and f.suffix.lower() in AUDIO_EXTENSIONS:
                    stems.add(f.stem)
    return [entry for entry in VOICE_CATALOG if entry[0] in stems]


def _normalize_hash(gv) -> str | None:
    if gv is None or gv == '' or gv == 0:
        return None
    if isinstance(gv, int):
        return f'{gv & 0xFFFFFFFF:08X}'
    s = str(gv).strip()
    if s.isdigit():
        return f'{int(s) & 0xFFFFFFFF:08X}'
    s = s.upper().removeprefix('0X')
    if len(s) == 8:
        try:
            int(s, 16)
            return s
        except ValueError:
            return None
    return None


def _true_gender(npc: dict) -> bool:
    """Return True for male, False for female, protecting swapped protagonists & model flags."""
    key = str(npc.get('key') or '')
    name = str(npc.get('name') or '').lower()
    # Protagonist Swap Identity Guard: never let swapped ped models flip Lucia/Jason/Cal gender
    if key == 'pc:D058819F' or 'lucia' in name:
        return False
    if key == 'pc:F7550E55' or name in ('cal', 'jason', 'jason duval'):
        return True
    mdl = str(npc.get('model_name') or '').lower()
    if mdl in MALE_STORY_MODELS or mdl.startswith(('a_m_', 's_m_', 'g_m_', 'u_m_')):
        return True
    if mdl in FEMALE_STORY_MODELS or mdl.startswith(('a_f_', 's_f_', 'g_f_', 'u_f_')):
        return False
    return bool(npc.get('male'))


def _whisper_is_junk(clip: Path) -> bool:
    """Ask local Whisper (if reachable) whether a harvested clip is pure SFX/music/crying/screaming."""
    if not WHISPER_URL or shutil.which('ffmpeg') is None:
        return False
    fd, tmp_name = tempfile.mkstemp(prefix='vn_janitor_', suffix='.wav')
    os.close(fd)
    tmp_wav = Path(tmp_name)
    try:
        res = subprocess.run(
            ['ffmpeg', '-y', '-hide_banner', '-loglevel', 'error', '-i', str(clip),
             '-ar', '16000', '-ac', '1', '-c:a', 'pcm_s16le', str(tmp_wav)],
            capture_output=True, timeout=10,
        )
        if res.returncode != 0 or not tmp_wav.exists():
            return False
        boundary = '----VnJanitorBnd'
        body = (
            f'--{boundary}\r\n'
            f'Content-Disposition: form-data; name="file"; filename="clip.wav"\r\n'
            f'Content-Type: audio/wav\r\n\r\n'
        ).encode() + tmp_wav.read_bytes() + (
            f'\r\n--{boundary}\r\n'
            f'Content-Disposition: form-data; name="model"\r\n\r\nwhisper-1\r\n'
            f'--{boundary}--\r\n'
        ).encode()
        req = urllib.request.Request(
            f'{WHISPER_URL}/v1/audio/transcriptions',
            data=body,
            headers={'Content-Type': f'multipart/form-data; boundary={boundary}'},
        )
        with urllib.request.urlopen(req, timeout=30) as r:
            txt = json.loads(r.read().decode('utf-8', errors='replace')).get('text', '').strip()
        if not txt:
            return True
        if JUNK_TRANSCRIPT_RE.search(txt):
            return True
        # Reject pure repeated panic screams like "No, no, no!" or "Please! Please!"
        words = [w.lower() for w in re.findall(r"(?:[^\W\d_]|')+", txt)]
        if len(words) == 0:
            return True
        if txt.count('!') >= 2 and len(set(words)) <= 2:
            return True
        return False
    except Exception:
        return False
    finally:
        tmp_wav.unlink(missing_ok=True)


def _quarantine_clip(clip: Path, game_dir: Path, reason: str) -> None:
    """Move a bad/non-speech harvested clip out of the active folder into game/_rejected/<HASH>/."""
    try:
        dest_dir = game_dir / '_rejected' / clip.parent.name
        dest_dir.mkdir(parents=True, exist_ok=True)
        dest = dest_dir / clip.name
        shutil.move(str(clip), str(dest))
        logger.info(f'Quarantined bad harvest {clip.parent.name}/{clip.name} ({reason}) -> _rejected/')
    except Exception as exc:
        logger.debug(f'Could not quarantine {clip}: {exc}')


def _pick_best_voice(
    voice_hash: str,
    npc: dict,
    catalog: list[tuple[str, bool, int, tuple[str, ...]]],
) -> str | None:
    is_male = _true_gender(npc)
    age = int(npc.get('age') or 38)
    mdl = str(npc.get('model_name') or '').lower()
    occ = str(npc.get('occupation') or '').lower()
    is_police = bool(npc.get('police')) or any(w in occ for w in ('police', 'officer', 'deputy', 'vcpd', 'sheriff', 'cop'))
    is_keys_southern = (
        '_kl_' in mdl
        or mdl in ('cs_shirley_baker', 'cs_keys_lady', 'cs_cal')
        or any(w in occ for w in ('fisherman', 'fisherwoman', 'marina', 'rusty anchor', 'keys', 'boat', 'retired', 'mechanic', 'bartender'))
    )

    cands = [c for c in catalog if c[1] == is_male]
    if not cands:
        return None

    # Exclude 75+ elderly voices unless the NPC is actually >= 66
    if age < 66:
        non_elderly = [c for c in cands if 'elderly' not in c[3]]
        if non_elderly:
            cands = non_elderly

    # Score every candidate: lower score is better
    scored: list[tuple[float, str]] = []
    for vid, _m, v_age, tags in cands:
        score = abs(age - v_age) * 1.0
        # Penalize cross-tier mismatches heavily (e.g. young <26 with 50+ voice)
        if (age < 28 and v_age >= 45) or (age >= 50 and v_age < 30):
            score += 25.0
        if is_police and 'cop' in tags:
            score -= 8.0
        elif not is_police and 'cop' in tags:
            score += 4.0
        if is_keys_southern and ('southern' in tags or 'keys' in tags):
            score -= 6.0
        scored.append((score, vid))

    scored.sort(key=lambda x: (x[0], x[1]))
    best_score = scored[0][0]
    # Keep top tied/close voices (within +7 score) for natural variety across similar NPCs
    top = [vid for sc, vid in scored if sc <= best_score + 7.0][:4]
    idx = int(voice_hash, 16) % len(top)
    return top[idx]


def start_vicenet_sync(voices_dir: str | None) -> None:
    """Start the background ViceNet smart voice caster & harvest sync thread."""
    if not SYNC_URL or not voices_dir:
        return
    voices_path = Path(voices_dir)
    game_dir = voices_path / 'game'

    def _loop() -> None:
        logger.info(
            f'ViceNet smart voice sync enabled: {voices_path} -> {SYNC_URL} '
            f'(every {int(SYNC_INTERVAL_S)}s, harvest_min={MIN_SPEECH_SECONDS}s)'
        )
        seen_sigs: dict[str, tuple] = {}
        checked_clips: set[tuple[str, int, int]] = set()
        clean_harvested: set[str] = set()
        cast_applied: dict[str, str] = {}

        while True:
            try:
                voices_resp = _fetch_json(f'{SYNC_URL}/api/voices')
                if voices_resp is not None:
                    current_overrides: dict[str, str] = {
                        row['hash'].upper(): row['override']
                        for row in voices_resp.get('table', [])
                        if row.get('hash') and row.get('override')
                    }
                    updates: dict[str, str] = {}

                    # --- TIER 1: Bad-Harvest Janitor + clean >= 2.5s real voice sync ---
                    if game_dir.is_dir():
                        now_ts = time.time()
                        for child in sorted(game_dir.iterdir()):
                            if not child.is_dir() or child.name.startswith('_'):
                                continue
                            h = child.name.upper()
                            sig = _folder_signature(child)
                            if not sig:
                                clean_harvested.discard(h)
                                continue
                            if seen_sigs.get(h) != sig:
                                vad = _get_silero_vad()
                                speech_s = 0.0
                                quarantined_any = False
                                for p in sorted(child.iterdir()):
                                    if not p.is_file() or p.suffix.lower() not in AUDIO_EXTENSIONS:
                                        continue
                                    st = p.stat()
                                    if now_ts - st.st_mtime < MIN_CLIP_AGE_S:
                                        continue
                                    ck = (str(p), st.st_size, int(st.st_mtime))
                                    sc = _score_and_extract_clip(p, vad)
                                    if sc is None or sc.speech_seconds < MIN_CLIP_SPEECH_S:
                                        _quarantine_clip(p, game_dir, 'no_speech')
                                        quarantined_any = True
                                        continue
                                    if ck not in checked_clips:
                                        checked_clips.add(ck)
                                        if _whisper_is_junk(p):
                                            _quarantine_clip(p, game_dir, 'sfx_or_scream')
                                            quarantined_any = True
                                            continue
                                    speech_s += sc.speech_seconds
                                seen_sigs[h] = _folder_signature(child) if quarantined_any else sig
                                if speech_s >= MIN_SPEECH_SECONDS:
                                    clean_harvested.add(h)
                                else:
                                    clean_harvested.discard(h)

                            if h in clean_harvested and current_overrides.get(h) != h:
                                updates[h] = h

                    # --- TIER 2: Smart age/gender/vibe casting for all unharvested NPCs ---
                    npcs_resp = _fetch_json(f'{SYNC_URL}/api/npcs')
                    if isinstance(npcs_resp, dict):
                        catalog = _available_catalog(voices_path)
                        if catalog:
                            all_npcs: list[dict] = []
                            for bucket in ('nearby', 'known'):
                                lst = npcs_resp.get(bucket)
                                if isinstance(lst, list):
                                    all_npcs.extend(lst)
                            # Prefer persistent/story NPCs if multiple NPCs share one game_voice hash
                            by_hash: dict[str, dict] = {}
                            for n in all_npcs:
                                if not isinstance(n, dict):
                                    continue
                                h = _normalize_hash(n.get('game_voice'))
                                if not h:
                                    continue
                                prev = by_hash.get(h)
                                if prev is None or (
                                    bool(n.get('persistent') or n.get('persistent_char'))
                                    and not bool(prev.get('persistent') or prev.get('persistent_char'))
                                ):
                                    by_hash[h] = n

                            for h, npc in by_hash.items():
                                if h in clean_harvested or h in updates:
                                    continue
                                # Preserve an already-valid real-harvest override if set
                                existing_ov = current_overrides.get(h, '')
                                if existing_ov == h and h in clean_harvested:
                                    continue
                                target = _pick_best_voice(h, npc, catalog)
                                if target and existing_ov != target and cast_applied.get(h) != target:
                                    updates[h] = target

                    if updates and _post_overrides(SYNC_URL, updates):
                        for h, v in updates.items():
                            cast_applied[h] = v
                        logger.info(
                            f'Smart-synced {len(updates)} ViceNet voice assignment(s) '
                            f'(clean_harvested={len(clean_harvested)})'
                        )
            except Exception as exc:
                logger.debug(f'ViceNet smart voice sync tick error: {exc}')

            time.sleep(SYNC_INTERVAL_S)

    threading.Thread(target=_loop, daemon=True, name='vicenet-sync').start()
