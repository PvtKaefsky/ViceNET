"""Portable GTA VI audio.rpf Archive 89 (Core.Speech.Ped) calm studio voice extractor for ViceNet.

Strictly read-only on game archives. Uses gta6-explorer (`gta6x`) + Silero VAD + local Whisper
to screen dry 48 kHz mono Opus ped speech banks for calm conversational dialogue (rejecting
screams, combat callouts, and police dispatch), classifies clear male/female pitch bands via
autocorrelation F0, and writes RMS-normalized 24 kHz PCM_16 reference WAVs for zero-shot TTS.

Usage:
    python extract_gta6_studio_voices.py \
        --game-dir "D:\Games\GTA6\Game" \
        --out-dir "./voices/library" \
        --whisper-url "http://127.0.0.1:8178/v1/audio/transcriptions" \
        --target-per-gender 14
"""
import argparse
import json
import re
import subprocess
import tempfile
import urllib.request
from pathlib import Path

import numpy as np
import soundfile as sf
import torch
from silero_vad import get_speech_timestamps, load_silero_vad

from gta6x import audio, audio_ogg, audio_pcm, media, rpf9_payload, rpf9_walk

BAD_PATTERNS = re.compile(
    r"(\*|\(|\[|scream|cry|grunt|groan|laugh|sigh|cough|gasp|music|"
    r"subject is|subject has|code \d|10-\d|all units|shots fired|"
    r"get down|drop the|don't shoot|oh god|help me|call 911|police|"
    r"kill you|die|motherfuck|bastard|asshole|get out of the)",
    re.I,
)


def estimate_f0_hz(wav_16k: np.ndarray, sr: int = 16000) -> float:
    frame_len = int(0.04 * sr)
    hop = int(0.02 * sr)
    min_lag = int(sr / 320)
    max_lag = int(sr / 70)
    f0s = []
    for start in range(0, len(wav_16k) - frame_len, hop):
        seg = wav_16k[start:start + frame_len]
        if float(np.sqrt(np.mean(seg * seg))) < 0.02:
            continue
        seg = seg - np.mean(seg)
        ac = np.correlate(seg, seg, mode="full")[frame_len - 1:]
        if ac[0] <= 1e-8:
            continue
        ac = ac / ac[0]
        window = ac[min_lag:max_lag]
        if len(window) == 0:
            continue
        peak_i = int(np.argmax(window))
        if window[peak_i] > 0.48:
            f0s.append(sr / (min_lag + peak_i))
    return float(np.median(f0s)) if len(f0s) >= 6 else 0.0


def whisper_transcribe(wav_path: Path, whisper_url: str) -> str:
    boundary = "----BndStudioExtract"
    body = (
        f"--{boundary}\r\n"
        f'Content-Disposition: form-data; name="file"; filename="{wav_path.name}"\r\n'
        f"Content-Type: audio/wav\r\n\r\n"
    ).encode() + wav_path.read_bytes() + (
        f"\r\n--{boundary}\r\n"
        f'Content-Disposition: form-data; name="model"\r\n\r\nwhisper-1\r\n'
        f"--{boundary}--\r\n"
    ).encode()
    req = urllib.request.Request(
        whisper_url,
        data=body,
        headers={"Content-Type": f"multipart/form-data; boundary={boundary}"},
    )
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return json.loads(r.read().decode()).get("text", "").strip()
    except Exception:
        return ""


def decode_stream(data: bytes, s: dict, tmp_dir: Path, stem: str):
    pkts = audio_pcm.strict_packets(data[s["data_offset"]:s["data_offset"] + s["data_bytes"]])
    total_48k = sum(audio_ogg.packet_frames(p) for p in pkts)
    frames_decl = max(1, total_48k - audio.PRE_SKIP)
    ogg, _ = audio_ogg.ogg_opus(pkts, frames_decl, channels=s.get("channels", 1), pre_skip=audio.PRE_SKIP)
    ogp = tmp_dir / f"{stem}.ogg"
    w24 = tmp_dir / f"{stem}_24k.wav"
    w16 = tmp_dir / f"{stem}_16k.wav"
    ogp.write_bytes(ogg)
    subprocess.run(["ffmpeg", "-y", "-v", "error", "-i", str(ogp), "-ar", "24000", "-ac", "1", "-c:a", "pcm_s16le", str(w24)], check=True)
    subprocess.run(["ffmpeg", "-y", "-v", "error", "-i", str(ogp), "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", str(w16)], check=True)
    ogp.unlink(missing_ok=True)
    return w24, w16


def main() -> None:
    ap = argparse.ArgumentParser(description="Extract calm 24kHz studio GTA VI voices from audio.rpf Archive 89")
    ap.add_argument("--game-dir", required=True, help="Directory containing audio.rpf and game_scarlett_master.exe")
    ap.add_argument("--out-dir", required=True, help="Output directory for 24kHz PCM_16 reference WAVs")
    ap.add_argument("--whisper-url", default="http://127.0.0.1:8178/v1/audio/transcriptions")
    ap.add_argument("--archive-index", type=int, default=89, help="Nested archive index for Core.Speech.Ped (default 89)")
    ap.add_argument("--target-per-gender", type=int, default=14)
    args = ap.parse_args()

    game = Path(args.game_dir)
    audio_rpf = str(game / "audio.rpf")
    exe = str(game / "game_scarlett_master.exe")
    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)

    root = rpf9_walk.inspect_archive(audio_rpf, exe, recursive=False)
    a89 = root["entries"][args.archive_index]
    sub = rpf9_walk.inspect_archive(audio_rpf, exe, start=a89["offset"], length=a89["size"], recursive=False)
    banks = [e for e in sub.get("entries", []) if e["kind"] == "file"]
    banks.sort(key=lambda x: -x["size"])

    step = max(1, len(banks) // 90)
    picks = banks[10:640:step][:90]
    vad_model = load_silero_vad()
    added_m = added_f = 0

    with tempfile.TemporaryDirectory() as td:
        tmp_dir = Path(td)
        for e in picks:
            if added_m >= args.target_per_gender and added_f >= args.target_per_gender:
                break
            try:
                data = rpf9_payload.read_member(
                    audio_rpf, e["index"], exe,
                    start=a89["offset"], length=a89["size"],
                    max_output_bytes=200 * 1024 * 1024, max_stored_bytes=200 * 1024 * 1024,
                )
                meta = media.validate_awc(data)
                if not meta or meta["streams"] < 12:
                    continue
            except Exception:
                continue

            cands = [
                (si, s, (s.get("samples") or 0) / max(1, s.get("sample_rate") or 48000))
                for si, s in enumerate(meta["stream_list"])
                if s.get("codec_name") == "opus" and s.get("channels") == 1
                and 2.3 <= ((s.get("samples") or 0) / max(1, s.get("sample_rate") or 48000)) <= 6.2
            ]
            if len(cands) < 5:
                continue

            good = []
            for si, s, _dur in cands[::max(1, len(cands) // 14)][:14]:
                if sum(c["dur"] for c in good) >= 11.5 and len(good) >= 3:
                    break
                try:
                    w24, w16 = decode_stream(data, s, tmp_dir, f"a89_{e['index']}_{si}")
                    wav16, _ = sf.read(str(w16), dtype="float32")
                    wav24, _ = sf.read(str(w24), dtype="float32")
                    peak = float(np.max(np.abs(wav24)))
                    rms = float(np.sqrt(np.mean(wav24 * wav24)))
                    if peak > 0.90 or rms < 0.028 or rms > 0.22:
                        w24.unlink(missing_ok=True); w16.unlink(missing_ok=True)
                        continue
                    ts = get_speech_timestamps(torch.from_numpy(wav16), vad_model, sampling_rate=16000)
                    speech_sec = sum(t["end"] - t["start"] for t in ts) / 16000.0
                    if speech_sec < 1.9 or (speech_sec / max(0.1, len(wav16) / 16000.0)) < 0.60:
                        w24.unlink(missing_ok=True); w16.unlink(missing_ok=True)
                        continue
                    t0 = max(0, int((ts[0]["start"] / 16000.0 - 0.08) * 24000))
                    t1 = min(len(wav24), int((ts[-1]["end"] / 16000.0 + 0.08) * 24000))
                    trimmed24 = wav24[t0:t1]
                    txt = whisper_transcribe(w16, args.whisper_url)
                    w24.unlink(missing_ok=True); w16.unlink(missing_ok=True)
                    if len(re.findall(r"[A-Za-z']+", txt)) < 5 or "!" in txt or BAD_PATTERNS.search(txt):
                        continue
                    f0 = estimate_f0_hz(wav16)
                    if 78 <= f0 <= 290:
                        good.append({"audio": trimmed24, "dur": len(trimmed24) / 24000.0, "f0": f0})
                except Exception:
                    continue

            if len(good) < 3 or sum(c["dur"] for c in good) < 8.5:
                continue
            med_f0 = float(np.median([c["f0"] for c in good]))
            h32 = (e.get("hash32") or f"{e['index']:08x}").lower()
            if med_f0 <= 142.0 and added_m < args.target_per_gender:
                added_m += 1
                vname = f"gta6_m_{added_m:02d}_{h32}"
            elif med_f0 >= 174.0 and added_f < args.target_per_gender:
                added_f += 1
                vname = f"gta6_f_{added_f:02d}_{h32}"
            else:
                continue

            sil = np.zeros(int(0.22 * 24000), dtype=np.float32)
            parts, acc = [], 0.0
            for c in good:
                if acc + c["dur"] > 12.0 and acc >= 8.5:
                    break
                c_rms = float(np.sqrt(np.mean(c["audio"] ** 2))) + 1e-8
                parts.append(np.clip(c["audio"] * (0.11 / c_rms), -0.90, 0.90))
                parts.append(sil)
                acc += c["dur"] + 0.22
            stitched = np.concatenate(parts[:-1])
            pk = float(np.max(np.abs(stitched)))
            if pk > 0.90:
                stitched = stitched * (0.90 / pk)
            sf.write(str(out_dir / f"{vname}.wav"), stitched, 24000, subtype="PCM_16")
            print(f"Extracted {vname}.wav | F0={med_f0:.1f}Hz | {len(stitched)/24000.0:.1f}s")

    print(f"Done: extracted {added_m} male + {added_f} female calm GTA VI studio voices.")


if __name__ == "__main__":
    main()
