# AGENTS.md

bourdon: planning and build recipes for a GrandOrgue appliance VM on pve2. Read
README.md (hardware, decisions) and PLAN.md (phases, open questions) first.

## Machines

- pve2 (`root@10.0.20.142`): Proxmox host. Its own notes live in
  `../pve2/AGENTS.md` (iGPU passthrough rules, USB port map, VM list).
- `organ-dev` (pve2 VM 107, `guillaume@10.0.20.191`): build and test VM
  for the GrandOrgue fork and the UI. Debian 13 with upstream build deps,
  Xvfb, stock GrandOrgue 3.17.3. Development work order:
  docs/dev-handoff.md.
- `dl-test` (pve2 VM 106, `root@10.0.20.80`): the hardware proof-of-concept VM. Console only
  since 2026-12-02: no desktop (Xfce, LightDM and X purged, multi-user
  target); tty1 autologin runs `/opt/bourdon/session.sh` (cage + bourdon)
  in a loop. Maintenance through ssh.
  Debian 13 + Xfce, DisplayLink 6.3/evdi 1.15.1 from sid, Xorg on the evdi
  card started by `startx` from tty1 autologin. Since 2026-12-02 it gets the
  whole controller `hostpci0: 0000:10:00.4,pcie=1` (the old per-device
  `usbN` entries are in `/root/106.conf.before-hostpci-2026-12-02` on
  pve2). Everything is behind it: the dock (DisplayLink, its audio, LAN),
  both Axiom 61, a CH345 MIDI adapter and an ILITEK touch screen.
  The console runs there: `scripts/deploy-dl-test.sh` (from dev-code)
  copies a Release engine (`grandorgue/build-release` on organ-dev) and the
  Go binaries to `/opt/bourdon`; tty1's autologin runs
  `/opt/bourdon/session.sh` (cage on evdi + `bourdon -sound` through
  PipeWire) while `~guillaume/.bourdon` exists, then falls back to
  startx/Xfce. Log: `~guillaume/cage.log`. Restart it:
  `systemctl restart getty@tty1`.
- The organ controller is `0000:10:00.4` (CPU xHCI, IOMMU group 31). On
  2026-12-01 the three CPU controllers (`10:00.3`, `10:00.4`, `11:00.0`)
  were bound to `xhci_hcd` on the host for a port test; they normally sit on
  `vfio-pci` and go back there on reboot.
- **Never pass `10:00.3` or `11:00.0` to a VM.** On 2026-12-02 ~14:00,
  starting VM 106 with them (plus `10:00.4`) froze pve2: every VM went
  down, nothing in the journal, the host rebooted by itself.

## Building

dev-code has no compiler. Everything builds and runs on organ-dev:

```sh
scripts/remote.sh scripts/build.sh      # rsync to organ-dev:~/organ, Debug build + tests + engine library
scripts/remote.sh 'cd grandorgue/build && ctest --output-on-failure'
scripts/remote.sh scripts/build-ui.sh   # Go: vet, tests, ui/bin (after build.sh: links the engine)
```

`grandorgue/` is the GrandOrgue fork, a submodule (github.com/nebuloss/grandorgue,
branch `headless`; `upstream` is GrandOrgue/grandorgue). Commit there first,
push it, then commit the new submodule commit here. Both repositories commit
as `nebuloss <cvbc8393@gmail.com>` (set in their local git config). `tools/reference-shot.sh` captures a panel from stock or forked
GrandOrgue on Xvfb; `reference/demo/main-panel.png` is the byte-exact
oracle.

`ui/` is a Go module (the console UI): `bourdon` links the fork's engine
library (`grandorgue/build/lib/libGrandOrgueEngine.so`, cgo, rpath to the
build tree) and shows a panel under cage (docs/ui.md, docs/engine.md);
`bourdon-scene` builds a panel scene from an ODF, renders and compares it
(docs/scene.md). Build with `scripts/build-ui.sh` on organ-dev; binaries
in `ui/bin`. The cgo package (`internal/engine`) and its users only build
there; the other packages also vet and test on dev-code.
`tools/dump-scene.sh` writes GrandOrgue's own scene with the fork (Xvfb).
`tools/sound-check.sh` plays the demo through the engine into an ALSA
loopback card (loaded and unloaded by the script) and prints the level.
Keep organ-dev without a usable audio device otherwise: with one,
`GrandOrgue -g` skips its first-run dialogs and `reference-shot.sh`'s
clicks land on drawstops, so the shot no longer matches.
No Python in this repository: use Go (or Zig, C).

`remote.sh` syncs one way: format C++ on organ-dev (`clang-format -i`) and
copy the files back.

## Rules

- pve2 freezes take every VM down: never touch the iGPU (`10:00.0`) from
  this project.
- VM IDs on pve2 are shared with other work (105 is `router-build`, not
  ours): get a free one with `pvesh get /cluster/nextid`.
