#!/bin/sh
# Write the panels of an organ as a scene (JSON + PNG images) with the fork.
#
#   tools/dump-scene.sh <organ file or .orgue> <output dir>
#
# Runs on organ-dev. Uses the fork's GrandOrgue (GO_BIN, default
# grandorgue/build/bin/GrandOrgue) with -g --dump-scene on the same Xvfb
# display as tools/reference-shot.sh, and a fresh profile so the result
# does not depend on earlier runs. No clicks needed: in dump mode the
# settings dialog is not opened.
set -eu

organ=$1
out=$2
bin=${GO_BIN:-$(cd "$(dirname "$0")/.." && pwd)/grandorgue/build/bin/GrandOrgue}

export DISPLAY=:9
pgrep -x Xvfb >/dev/null || {
	Xvfb :9 -screen 0 1920x1080x24 >/tmp/xvfb.log 2>&1 &
	sleep 2
}
pkill -x GrandOrgue || true
rm -rf ~/.config/GrandOrgue ~/GrandOrgue "$out"
mkdir -p "$out"
timeout 120 "$bin" -g --dump-scene "$out" "$organ"
