#!/bin/sh
#
# Build the Go tools of ui/ (bourdon-scene) into ui/bin, with vet and tests.
# Runs on organ-dev (see scripts/remote.sh); Go 1.24 from Debian.
set -eu

cd "$(dirname "$0")/../ui"
go vet ./...
# -count=1: the engine library changes without Go noticing
go test -count=1 ./...
go build -o bin/ ./cmd/...
