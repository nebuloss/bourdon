#!/bin/sh
# Play an organ through the engine library into an ALSA loopback card and
# measure what comes out: proves the sound path (samples, sampler, audio
# output) without speakers.
#
#   tools/sound-check.sh [organ]       (default: GrandOrgue's demo)
#
# Runs on organ-dev after scripts/build.sh and scripts/build-ui.sh, with
# alsa-utils, passwordless sudo and the user in the audio group. It loads
# snd-aloop for the run and unloads it after: with a usable audio device,
# GrandOrgue -g opens it and skips its first-run dialogs, which breaks
# tools/reference-shot.sh. GrandOrgue runs with a temporary HOME whose
# .asoundrc sends ALSA's default device to the loopback.
# Prints the engine's highest output meter and the recording's peak and RMS
# level; silence is about -200 dBFS.
set -eu

cd "$(dirname "$0")/.."
root=$PWD
organ=${1:-$(find /usr/share/GrandOrgue/packages -name "demo-*.orgue" | head -1)}
home=$(mktemp -d)
cleanup() {
	rm -rf "$home"
	sudo modprobe -r snd-aloop || true
}
trap cleanup EXIT
sudo modprobe snd-aloop
cat >"$home/.asoundrc" <<'ASOUND'
pcm.!default { type plug slave.pcm "hw:Loopback,0,0" }
ctl.!default { type hw card Loopback }
ASOUND

arecord -q -D hw:Loopback,1,0 -f S16_LE -r 48000 -c 2 -d 6 "$home/rec.wav" &
recorder=$!
sleep 0.3
HOME=$home "$root/ui/bin/bourdon-engine" play -instance sound-check "$organ"
wait "$recorder"
"$root/ui/bin/bourdon-engine" peak "$home/rec.wav"
