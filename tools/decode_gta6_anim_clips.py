"""Portable GTA VI 1.0.2.1 anim.rpf .ycd clip dictionary decoder for ViceNet paired_anims.

Requires gta6-explorer (`gta6x`) on PYTHONPATH and a local GTA VI game directory.
Usage:
    python decode_gta6_anim_clips.py --game-dir "D:\Games\GTA6\Game" --archive-index 155 --filter "greet|wave|nod|slap"
"""
import argparse
import re
import sys
from pathlib import Path

from gta6x import anim_clips, rpf9_payload, rpf9_walk


def main() -> None:
    ap = argparse.ArgumentParser(description="Decode GTA VI 1.0.2.1 .ycd clip names & 0x hashes from anim.rpf")
    ap.add_argument("--game-dir", required=True, help="Path containing anim.rpf and game_scarlett_master.exe")
    ap.add_argument("--archive-index", type=int, default=155, help="Nested archive index in anim.rpf (155=clip_gestures, 49=clip_melee)")
    ap.add_argument("--filter", default=r"(greet|wave|nod|headshake|slap|hug|hand|defuse|dismiss|mock)", help="Regex filter on clip names")
    ap.add_argument("--out", default="", help="Optional output .txt path")
    args = ap.parse_args()

    game = Path(args.game_dir)
    anim_rpf = str(game / "anim.rpf")
    exe = str(game / "game_scarlett_master.exe")
    pat = re.compile(args.filter, re.I)

    root = rpf9_walk.inspect_archive(anim_rpf, exe, recursive=False)
    arch = root["entries"][args.archive_index]
    sub = rpf9_walk.inspect_archive(anim_rpf, exe, start=arch["offset"], length=arch["size"], recursive=False)

    lines = []
    for e in sub.get("entries", []):
        if e["kind"] not in ("file", "resource") or e["size"] < 2048 or e["size"] > 8_000_000:
            continue
        try:
            blob = rpf9_payload.read_member(anim_rpf, e["index"], exe, start=arch["offset"], length=arch["size"])
            parsed = anim_clips.parse_dictionary(blob)
            if not isinstance(parsed, dict) or not parsed.get("entries"):
                continue
            dict_hash = parsed.get("unknown_tag") or ("0x" + (e.get("hash32") or "00000000"))
            for ent in parsed.get("entries", []):
                nm_obj = ent.get("name") or {}
                nm = nm_obj.get("value", "") if isinstance(nm_obj, dict) else str(nm_obj)
                if pat.search(nm):
                    dur = (ent.get("duration_candidate") or {}).get("value")
                    d_ms = int(round(dur * 1000)) if isinstance(dur, float) else 2500
                    line = f"a{args.archive_index}:m{e['index']} | dict={dict_hash} | clip={ent.get('key')} | ms={d_ms} | {nm}"
                    lines.append(line)
                    print(line)
        except Exception:
            continue

    print(f"\nDecoded {len(lines)} matching clip(s) from anim.rpf[{args.archive_index}].")
    if args.out:
        Path(args.out).write_text("\n".join(lines) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
