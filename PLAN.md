# Plan

Each phase ends with something observable on the console. Nothing here is
built yet.

## Phase 0: GrandOrgue on the proven stack

Goal: hear and see an organ before investing in the image and the fork.

- [x] On `dl-test`, install upstream GrandOrgue 3.17.3 (`grandorgue_3.17.3-1_amd64.deb`
      from the GitHub release; trixie ships 3.15.4). Installed with
      `pipewire-jack`, `wireplumber`, `xvfb`, `xdotool`, `imagemagick`.
- [x] Reference screenshot of the shipped demo organ
      (`/usr/share/GrandOrgue/packages/demo-*.orgue`): main panel 1007x663,
      `reference/demo/main-panel.png`, captured by `tools/reference-shot.sh`
      (Xvfb, `GrandOrgue -g`, GUI only). Two runs give byte-identical
      images, so it can serve as a pixel-exact test oracle.
- [ ] Load the demo with samples and play both manuals (needs the dock back
      on pve2: it disconnected at 21:59 on 2026-12-01).
- [ ] Audio through the dock's headphone jack via PipeWire (JACK API through
      `pipewire-jack`). Note buffer size and any xruns.
- [ ] Note every friction point that would need a patch (see "Fork" below).

## Phase 1: the organ VM

- [ ] New VM `organ` on pve2, replacing `dl-test` (VM 106) once proven.
- [ ] `hostpci0: 0000:10:00.4,pcie=1`; drop the per-device `usbN` entries.
      The CPU USB controllers are already bound to vfio-pci from the
      initramfs, so the host needs no change (the chipset controller
      `1022:43fc` must stay with the host, see pve2/AGENTS.md).
- [ ] No VGA (`vga: none`) or a serial console only: the only screen is
      DisplayLink.
- [ ] Memory: sample set size + 2 GB, ballooning off. CPU: 4 cores pinned
      (`affinity`), `cpu: host`.
- [ ] Starts with pve2 (`onboot: 1`).

## Phase 2: image recipe (mkosi)

- [ ] `mkosi/` config: Debian trixie, sid pinned at low priority for
      `displaylink-driver` and `evdi-dkms` only.
- [ ] DKMS build of evdi for the image kernel at build time.
- [ ] `organ` user, autologin, `cage -- grandorgue` systemd unit with
      `Restart=always`.
- [ ] PipeWire low-latency profile (quantum 128 or 256 at 48 kHz),
      realtime limits for the `organ` user.
- [ ] Sample sets on a separate data disk, not in the image.
- [ ] Script to import the image into pve2 as the VM's boot disk.

## Phase 3: headless GrandOrgue engine + our own UI

Upstream: https://github.com/GrandOrgue/grandorgue (CMake, wxWidgets).
Analysis and options: [docs/engine.md](docs/engine.md). Chosen direction
(revised 2026-12-02): fork GrandOrgue into an engine library without a
display, linked into our console UI (Go, cgo); no socket.

Engine fork:
- [ ] Split `golib` into `goengine` (no `gui/` sources) and the GUI.
- [ ] Move panel construction out of `GOOrganController`; keep the ODF panel
      model, drop rendering.
- [x] Replace the `wxMessageBox`/`wxWindow` uses outside `gui/` with
      callbacks (`GOPostAppEvent`, `GOAskYesNo`).
- [x] Engine library `libGrandOrgueEngine` (`-DGO_BUILD_ENGINE=ON`), C API
      `goengine.h`: load organ, scene, images, pointer input, events.
- [x] Organ list, loading from it, saving the organ settings.
- [x] Engine API for volume, transpose, temperament, audio device.
- [x] MIDI device setup in the API (inputs, keyboards per manual, assign
      by playing a key). Audio routing over several outputs: not yet.
- [x] Identical keyboards: both Axiom 61 report the same name and
      GrandOrgue matches MIDI devices by name. Matched by USB port path
      (to check on dl-test with both keyboards).
- [ ] Recover when the dock or the audio interface disappears and comes
      back (cable unplugged) without restarting.
- [ ] Keep the patch upstreamable (a headless build option).

UI ([docs/ui.md](docs/ui.md)):
- [x] Engine keeps GrandOrgue's ODF `Load`/`Layout` code and exports each
      panel as a scene ([docs/scene.md](docs/scene.md): element rects,
      images per state, text) plus element events, and serves the images
      (organ dir, `.orgue` archive, built-in). The Go ODF port (`ui/`)
      stays as a test oracle.
- [x] UI (`bourdon`, Go, raw Wayland shm under cage, CPU only) lays out
      texts, paints images and sends pointer input to the engine.
- [x] Panel and organ selection on the console.
- [x] Settings screen (volume, transpose, temperament, audio).
- [ ] Multi-touch.
- [ ] Compare against screenshots of stock GrandOrgue for several sample
      sets.

Build: C++ cannot be compiled on dev-code. Build the fork's `.deb` on a
Debian 13 machine (dev-build today) through a `scripts/remote.sh` helper, to
be written, and keep the artifacts there.

## Phase 4: MOTU M4

- [ ] Class-compliant USB audio; plug into a powered dock port.
- [ ] Route divisions to the two output pairs; headphones as a separate mix.
- [ ] Re-measure latency and xruns under load (DisplayLink updates while
      playing).

## Open questions

- Which sample set(s), and their size (drives the VM's RAM).
- Does cage (wlroots) drive the evdi card reliably? Needs
  `WLR_RENDERER=pixman` and probably `WLR_DRM_NO_MODIFIERS=1`.
- Are the two Axiom 61 distinguishable without a patch (udev rules on the
  ALSA card id)?
- Does the second rear USB-C port sit on `10:00.3`? Only `10:00.4` was
  identified.
