#!/bin/sh
#
# Configure and build the GrandOrgue fork (grandorgue/) with its tests.
# Runs on organ-dev (see scripts/remote.sh), never on dev-code.
#
#   scripts/build.sh            Debug build with tests, in grandorgue/build
#   BUILD_TYPE=Release scripts/build.sh
set -eu

cd "$(dirname "$0")/../grandorgue"
cmake -S . -B build -G Ninja \
	-DCMAKE_BUILD_TYPE="${BUILD_TYPE:-Debug}" \
	-DGO_BUILD_TESTING=ON \
	-DGO_BUILD_ENGINE=ON
cmake --build build -j "$(nproc)"
