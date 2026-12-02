#!/bin/sh
#
# The organ console session on dl-test: cage on the DisplayLink screen
# (evdi), CPU rendering, with bourdon fullscreen, playing through
# PipeWire's JACK API. Deployed as /opt/bourdon/session.sh by
# scripts/deploy-dl-test.sh; ~/.bash_profile on tty1 runs it instead of
# startx when ~/.bourdon exists, and starts the desktop again when it
# ends.
#
# Log: ~/cage.log (cage, bourdon and the engine).
# Screenshot from ssh: WAYLAND_DISPLAY=wayland-0 XDG_RUNTIME_DIR=/run/user/1000 grim out.png

d=$(dirname "$(readlink -f "$0")")

# the evdi card: card0 is the VM's own (bochs) display
evdi=""
for _ in $(seq 1 30); do
	for card in /sys/class/drm/card[0-9]; do
		if [ "$(basename "$(readlink -f "$card/device/driver")")" = evdi ]; then
			evdi=/dev/dri/$(basename "$card")
		fi
	done
	[ -n "$evdi" ] && break
	sleep 1
done
[ -n "$evdi" ] || evdi=/dev/dri/card1

export WLR_DRM_DEVICES="$evdi"
export WLR_RENDERER=pixman
export WLR_DRM_NO_MODIFIERS=1
export WLR_NO_HARDWARE_CURSORS=1

exec cage -s -- pw-jack "$d/run.sh" bourdon -sound "$@" >"$HOME/cage.log" 2>&1
