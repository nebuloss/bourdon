#!/bin/sh
#
# Copy the console (bourdon, bourdon-engine and the Release engine library
# with its resources) from organ-dev to dl-test, into /opt/bourdon:
#
#   /opt/bourdon/bin/{bourdon,bourdon-engine}
#   /opt/bourdon/lib/libGrandOrgueEngine.so*   (GOStdPath finds lib/../share)
#   /opt/bourdon/share/GrandOrgue/...
#   /opt/bourdon/run.sh                        (sets LD_LIBRARY_PATH)
#   /opt/bourdon/session.sh                    (cage + bourdon, tools/console-session.sh)
#
# Build first on organ-dev:
#   scripts/remote.sh 'cd grandorgue && cmake -S . -B build-release -G Ninja \
#     -DCMAKE_BUILD_TYPE=Release -DGO_BUILD_TESTING=OFF -DGO_BUILD_ENGINE=ON \
#     && cmake --build build-release'
#   scripts/remote.sh scripts/build-ui.sh
# Runs on dev-code; the files go through it (organ-dev and dl-test do not
# know each other's keys). dl-test has GrandOrgue 3.17.3's .deb installed,
# so the library's dependencies are there.
set -eu

DEV="${ORGAN_DEV_HOST:-guillaume@10.0.20.191}"
TEST="${ORGAN_TEST_HOST:-root@10.0.20.80}"

ssh "$TEST" 'rm -rf /opt/bourdon.new && mkdir -p /opt/bourdon.new/bin'
ssh "$DEV" 'cd organ/grandorgue/build-release && tar -c lib share/GrandOrgue' |
	ssh "$TEST" 'tar -C /opt/bourdon.new -x'
ssh "$DEV" 'cd organ/ui/bin && tar -c bourdon bourdon-engine' |
	ssh "$TEST" 'tar -C /opt/bourdon.new/bin -x'
ssh "$TEST" "cat > /opt/bourdon.new/session.sh && chmod +x /opt/bourdon.new/session.sh" \
	<"$(dirname "$0")/../tools/console-session.sh"
ssh "$TEST" 'cat > /opt/bourdon.new/run.sh <<"EOF"
#!/bin/sh
# /opt/bourdon/run.sh <bourdon|bourdon-engine> [args]
d=$(dirname "$(readlink -f "$0")")
cmd=$1
shift
LD_LIBRARY_PATH="$d/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" exec "$d/bin/$cmd" "$@"
EOF
chmod +x /opt/bourdon.new/run.sh && rm -rf /opt/bourdon && mv /opt/bourdon.new /opt/bourdon && du -sh /opt/bourdon'
