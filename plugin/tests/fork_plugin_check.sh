#!/bin/bash
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
plugin="$here/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
python3 - "$plugin/src/vicenet.cpp" "$plugin/src/gunparts.h" "$plugin/src/backgun.h" > "$work/checked_natives.inc" <<'PY' || exit 1
import re, sys
source = "\n".join(open(path, encoding="utf-8").read() for path in sys.argv[1:])
values = {}
for name, value in re.findall(r"\b(N_\w+|k\w+) = (0x[0-9A-Fa-f]+)ull", source):
    values.setdefault(name, []).append(value)
ids = []
for arg in re.findall(r"(?:nativeOk|pedIs)\((\w+)[,)]", source):
    ids += [arg.removesuffix("ull")] if arg.startswith("0x") else values.get(arg, [])
print("".join("%sull,\n" % i for i in dict.fromkeys(ids)))
PY
check() {
  ${CXX:-clang++} -std=c++17 -O1 -w -fms-extensions -fdeclspec '-D__try=if (1)' '-D__except(x)=else' \
    -D__readgsqword=vnGs -ffreestanding -fno-exceptions -fno-rtti -fno-threadsafe-statics -nostdinc++ \
    -I"$work" -I"$plugin/shim" -I"$plugin/third_party" -I"$plugin/third_party/vicehook" -o "$work/$1" "$here/$1.cpp" -lm &&
    timeout 60 "$work/$1" || { echo "$1 -> fail"; touch "$work/failed"; }
}
for test in "$here"/fork_plugin_*_check.cpp; do
  name=$(basename "$test" .cpp)
  check "$name" > "$work/$name.txt" 2>&1 &
done
wait
cat "$work"/*.txt
[ ! -e "$work/failed" ]
