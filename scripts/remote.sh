#!/bin/sh
#
# Run a command in this tree's copy on the dev VM (organ-dev).
#
#   scripts/remote.sh <command>     rsync the working tree, then run <command>
#                                   from the top of the copy on organ-dev
#
# dev-code has no compiler, so builds and tests run on organ-dev, in ~/organ
# there. The whole working tree is copied, uncommitted changes and .git
# included (grandorgue/ too, with its submodules). Build directories
# (grandorgue/build/, grandorgue/build-release/, out/, ui/bin/) are left
# alone on both sides.
#
# Example:
#   scripts/remote.sh scripts/build.sh
#   scripts/remote.sh 'cd grandorgue/build && ctest --output-on-failure'
set -eu

HERE=$(cd "$(dirname "$0")/.." && pwd)
HOST="${ORGAN_DEV_HOST:-guillaume@10.0.20.191}"
DIR="${ORGAN_REMOTE_DIR:-organ}"

if [ $# -eq 0 ]; then
	sed -n '3,6p' "$0" >&2
	exit 2
fi

rsync -a --delete --exclude '/grandorgue/build/' --exclude '/grandorgue/build-release/' --exclude '/out/' --exclude '/ui/bin/' \
	"$HERE/" "$HOST:$DIR/"

# shellcheck disable=SC2029 # the command is expanded remotely on purpose
ssh "$HOST" "cd '$DIR' && $*"
