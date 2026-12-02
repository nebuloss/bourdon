#!/bin/bash
# Capture a reference screenshot of stock GrandOrgue's main panel.
#
#   tools/reference-shot.sh <organ file or .orgue> <output.png> <window title>
#
# The panel window is titled after the organ's ChurchName (the demo:
# "GrandOrgue demo V1"). It must be given: other windows ("Log messages",
# "Error") appear depending on the machine's audio setup.
#
# Runs on organ-dev (or dl-test), as a normal user, with GrandOrgue 3.17.3
# installed from the upstream .deb plus xvfb, xdotool and imagemagick.
# GO_BIN=<path> runs another build instead (e.g. the fork).
# GrandOrgue starts with -g (GUI only, no samples) on a 1920x1080 Xvfb
# display with no window manager. On a fresh profile it opens "Settings
# Reason" and "Program Settings" because no audio device is configured;
# the clicks below dismiss them at their 1920x1080 positions (OK on the
# reason popup, Cancel on the settings dialog). Adjust if the layout moves.
set -eu

organ=$1
out=$2
title=$3

export DISPLAY=:9
pgrep -x Xvfb >/dev/null || {
	Xvfb :9 -screen 0 1920x1080x24 >/tmp/xvfb.log 2>&1 &
	sleep 2
}
pkill -x GrandOrgue || true
pkill -f "^${GO_BIN:-GrandOrgue} " || true
sleep 1
rm -rf ~/.config/GrandOrgue ~/GrandOrgue
"${GO_BIN:-GrandOrgue}" -g "$organ" >/tmp/go.log 2>&1 &
sleep 25

xdotool mousemove 1104 582 click 1
sleep 2
xdotool mousemove 1135 907 click 1
sleep 5

id=$(xdotool search --name "^${title}\$" | head -1)
eval "$(xdotool getwindowgeometry --shell "$id")"
import -window root -crop "${WIDTH}x${HEIGHT}+${X}+${Y}" +repage "$out"
echo "$title: ${WIDTH}x${HEIGHT} -> $out"
