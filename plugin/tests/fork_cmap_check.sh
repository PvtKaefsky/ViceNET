#!/bin/sh
set -eu
VISE_REV=0c4beeab52380a7ae997bcbd4c456f54494a8484
IMGUI_TAG=v1.91.6
here=$(cd "$(dirname "$0")" && pwd)
font=${1:-/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf}
[ -f "$font" ] || { echo "FONT-1 not run: no font at $font (pass a TrueType font with Cyrillic)"; exit 2; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/vise"
curl -fsSL -o "$work/vise/overlay_asset_validation.hpp" "https://raw.githubusercontent.com/letilav0/VISE/$VISE_REV/core/include/vise/overlay_asset_validation.hpp"
curl -fsSL -o "$work/imstb_truetype.h" "https://raw.githubusercontent.com/ocornut/imgui/$IMGUI_TAG/imstb_truetype.h"
(cd "$work" && sha256sum -c --quiet) <<SUMS
cbdab419aadc165b34426a50e0b71b8e525e2ea2d3a5b0e553fd3cc10adad329  vise/overlay_asset_validation.hpp
87f08919ae8e7223451d0e9d06b62829075d3e920c9e6ad436db9d7e7427ffce  imstb_truetype.h
SUMS
${CXX:-clang++} -std=c++20 -O1 -w -I"$work" -o "$work/fork_cmap_check" "$here/fork_cmap_check.cpp"
"$work/fork_cmap_check" "$font"
