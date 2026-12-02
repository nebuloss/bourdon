# bourdon

> *bourdon* — n.m. : the organ's foundation stop; a bumblebee; and, as in
> *avoir le bourdon*, the blues it cures.

A virtual pipe organ console: GrandOrgue's engine, a touch screen UI of
our own, and a VM on pve2 that drives the console (screen, MIDI keyboards,
audio interface) at the end of a 15 m fibre USB-C cable.

## Layout

- `ui/`: the console, in Go (`cmd/bourdon`, the UI under cage;
  `cmd/bourdon-engine` and `cmd/bourdon-scene`, tools). GPL-2.0-or-later.
- `grandorgue/`: our GrandOrgue fork (submodule, branch `headless`):
  the engine library the UI links, `libGrandOrgueEngine`.
- `docs/`: design and status ([engine](docs/engine.md),
  [ui](docs/ui.md), [scene format](docs/scene.md),
  [hand-off](docs/dev-handoff.md)); [PLAN.md](PLAN.md): the phases.
- `scripts/`, `tools/`: build on organ-dev, deploy to dl-test, checks.

Building: see [AGENTS.md](AGENTS.md).

## Hardware chain

```
pve2 (Proxmox)
 └─ CPU xHCI 0000:10:00.4 (IOMMU group 31), rear USB-C, 10 Gbps
     └─ MicroConnect USB3.2CC15OP, 15 m active fibre USB-C (Source end at pve2)
         └─ Belkin Connect 16-port dock INC026/INC029 (own power supply)
             ├─ DisplayLink DL-6xxx (17e9:6000) ─ HDMI screen (stop display)
             ├─ 2 x M-Audio Axiom 61 (0763:202e), USB MIDI
             ├─ MOTU M4 (to buy; dock headphone jack until then)
             └─ Realtek 2.5 GbE (unused)
```

The whole controller `10:00.4` goes to the organ VM, so every device on the
dock reaches the guest without QEMU's USB emulation in the path (MIDI timing
and isochronous audio need that).

## What was proven (2026-12-01, test VM `dl-test`, pve2 VM 106)

| Piece | Result |
|---|---|
| Fibre cable + dock | Enumerates at 10 Gbps on the front USB-C (chipset) and on the rear USB-C of `10:00.4` |
| DisplayLink | Works with `displaylink-driver` 6.3 + `evdi` 1.15.1 (Debian sid). Trixie's 6.1 never opens the dock |
| Display server | Xorg `modesetting` on the evdi card only (`kmsdev /dev/dri/card1`), started by `startx` from tty1 autologin. LightDM looped and blanked the screen |
| MIDI | Both Axiom 61 deliver notes with velocity to ALSA in the guest |
| Audio | Not tested yet |
| GrandOrgue | Not tested yet |

## Decisions

See [PLAN.md](PLAN.md) for the phases and open questions.

- **Distribution: Debian 13 (trixie)**, minimal, with a few packages pinned
  from sid (DisplayLink driver, evdi). It is what the proof ran on, it ships
  `cage`, `grandorgue`, `pipewire` and DKMS tooling, and a stable base fits an
  appliance that should not change under the organist. Alternatives
  considered:
  - Arch: rolling releases are the wrong property for an appliance; AUR
    builds on the box.
  - NixOS: attractive (declarative, `services.cage`, trivial to swap in a
    forked GrandOrgue), but the DisplayLink blob is a `requireFile` manual
    download and it is a new toolchain to learn. Revisit if the image recipe
    gets painful.
  - Buildroot: no DisplayLink path without vendoring a glibc binary blob plus
    the whole GTK/wx/PipeWire stack; too much for one appliance.
- **Kiosk: cage** (Wayland, one fullscreen client) running GrandOrgue, as a
  systemd service with autologin and restart. Fallback if wlroots and
  DisplayLink do not get along: bare Xorg + `xinit grandorgue` (the proven
  path).
- **GrandOrgue: engine only.** Fork it into a headless engine daemon with a
  control socket (docs/engine.md) and write our own console UI; built as a
  `.deb` (upstream already produces Debian packages with CPack).
- **Image: mkosi** recipe in this repository, producing a disk image that is
  imported into Proxmox. Reproducible, reviewable, and it can include local
  `.deb`s and pinned sid packages.
