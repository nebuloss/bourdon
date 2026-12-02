# Hand-off: engine and UI development

For the agent that develops the headless GrandOrgue engine and the console
UI. No organ hardware is needed: everything below runs on the dev VM with
the demo organ that ships with GrandOrgue. Read README.md, docs/engine.md
and docs/ui.md first; this file is the work order.

## Goal

1. A GrandOrgue fork whose engine runs without a display, as a library
   (`libGrandOrgueEngine`, C API) linked into the UI (cgo). The user
   chose this over a daemon with a control socket (2026-12-02); a daemon
   can still wrap the same API later.
2. The engine exports each panel as a scene (element rects, images per
   state, text) built by GrandOrgue's own ODF `Load`/`Layout` code, plus
   state-change events, and accepts pointer input on panels.
3. A UI (Go, `ui/`) that paints that scene and drives the engine.

Fidelity rule: for any organ, our UI must lay out exactly like stock
GrandOrgue. The demo organ is the first oracle.

## Environment (ready, verified 2026-12-01)

| What | Where |
|---|---|
| Edit | dev-code, `~/misc/organ` (no compiler here) |
| Build and test | `organ-dev` (pve2 VM 107, `guillaume@10.0.20.191`, Debian 13, 8 vCPU, 8 GB, passwordless sudo) |
| Fork working copy | `~/misc/organ/grandorgue`, git clone of upstream, branch `headless` from tag `3.17.3-1`, submodules initialised. Ignored by the organ repo; no remote fork yet (ask the user where to push: it is a personal project, not ZeeTim GitLab) |
| Upstream deps | installed on organ-dev with `grandorgue/build-scripts/for-linux/prepare-debian-based.sh "" "" tests` |
| Reference app | stock GrandOrgue 3.17.3 `.deb` on organ-dev (`/usr/bin/GrandOrgue`), demo at `/usr/share/GrandOrgue/packages/demo-4232D4C616E4B99145537F02B34D342D4E3E3808.orgue` |

Commands, from dev-code:

```sh
scripts/remote.sh scripts/build.sh                       # Debug + tests, Ninja, grandorgue/build
scripts/remote.sh 'cd grandorgue/build && ctest --output-on-failure'
scripts/remote.sh 'GO_BIN=$PWD/grandorgue/build/bin/GrandOrgue tools/reference-shot.sh \
  /usr/share/GrandOrgue/packages/demo-*.orgue /tmp/shot.png "GrandOrgue demo V1"'
```

`remote.sh` rsyncs the tree (with `.git`, without `grandorgue/build/` and
`out/`) to `~/organ` on organ-dev and runs the command there. A clean build
is about 1300 Ninja steps; both upstream tests pass (`GOTestFunctional`,
`GOTestPerf`).

## The oracle

`reference/demo/main-panel.png` (1007x663) is the demo's main panel from
stock GrandOrgue, captured by `tools/reference-shot.sh`: Xvfb 1920x1080,
no window manager, `GrandOrgue -g` (GUI only, no samples), first-run
dialogs dismissed by clicks. It is reproducible byte for byte: stock 3.17.3
on dl-test, stock on organ-dev, and our own build of the `headless` branch
all give the identical file. Any change that alters it is a regression of
the GUI build.

## Milestones

Each one ends with something checkable on organ-dev. Keep commits on
`headless` small and upstream-shaped (a headless build option is something
upstream could accept).

### M1: scene dump from the stock code (no refactor yet)

Done 2026-12-02 (fork changes uncommitted on `headless`): `GrandOrgue -g
--dump-scene <dir>` and `tools/dump-scene.sh` write GrandOrgue's own
scene; `bourdon-scene` (Go, `ui/`) builds the same scene from the ODF alone
(identical element by element on the demo), renders and compares it.
Format, drawing rules and results in [scene.md](scene.md): outside texts
the demo main panel rebuilt from its ODF is within ±1 of the oracle. Side fix: closing GrandOrgue after a failed organ load
crashed (`GOAppWindow::CloseOrgan`).

- Add a way to load an organ with `-g` and write its panels as JSON
  instead of (or after) showing them: e.g. a `--dump-scene <dir>` switch
  or a `GrandOrgueTool` subcommand. Walk `GOOrganController::GetPanel(i)`
  and each `GOGUIControl` after `Layout()`.
- Per element: kind, rect, mouse rect, images per state (file + mask +
  tile offset; built-in ones by name), text with rect/colour/font, and the
  id of the engine object. Panel size and background/wood images.
- Also export the built-in images it references (GrandOrgue compiles them
  in; see `GOBitmapPrefix` and the generated `Images.h`) so a renderer
  needs nothing else.
- Acceptance: a throwaway renderer rebuilds the
  demo main panel from the dump; element rects match the reference exactly
  (overlay check), and the image differs only in text antialiasing.

### Engine library and UI on it: done 2026-12-02 (replaces M3/M4's socket)

`-DGO_BUILD_ENGINE=ON` builds `libGrandOrgueEngine.so` (C API
`engine/goengine.h`; design in [engine.md](engine.md), "Decision").
`ui/internal/engine` binds it; `bourdon` runs on it under cage.
Acceptance met on the demo: `go test ./internal/engine` loads it, clicks
a drawstop ("Montre 8'" is a `Switch` in the demo), gets the element
event and sees it in the next scene; `./internal/console` does the same
through the view and checks the screen changes; the engine scene equals
the `--dump-scene` one (`compare-scenes`) and renders like the oracle;
the GUI build still gives the byte-identical reference shot. Fork changes
uncommitted on `headless`, like M1's.

Since then (same day): organ and panel menus on the console
(`ui/internal/shell`), the organ list and saving in the API (settings
saved on close), controls started without sound, `tools/sound-check.sh`
(sound through an ALSA loopback, measured).

Then: settings in the API (`go_engine_settings`/`go_engine_set`) and a
settings screen on the console (volume, transpose, temperament, release,
polyphony, audio device, rate, buffer, meters).

Then: MIDI keyboards. Identical USB keyboards are told apart by USB port
path (in the fork's ALSA port names); the API lists MIDI inputs and each
manual's keyboards, assigns one by its next key (`learnKeyboard`) and
clears them; the settings screen has a Keyboards section. JACK MIDI is
off in the engine (a JACK server bridges the ALSA ports: notes twice).
`bourdon-engine settings [organ]` prints the settings, MIDI inputs
included. `TestAssignKeyboard` needs `sudo modprobe snd-virmidi` on
organ-dev (unload it before a reference shot: an audio card there
changes GrandOrgue's first run).

Next: check on dl-test (audio through the dock, both Axiom 61 assigned
to two manuals); then M2 below, which makes the
library link wxBase only.

### M2: engine without wxGTK

- Split `golib` into `goengine` (no `gui/` sources) and the GUI.
- Move panel construction out of `GOOrganController` behind an interface;
  separate each `GOGUIControl` into model (`Load`, `Layout`, state) and wx
  drawing. Replace `wxMessageBox`/`wxWindow` uses outside `gui/` with
  callbacks (list in docs/engine.md).
- Image sizes needed by `Load` defaults come from image headers or
  `wxImage` (no display needed).
- Acceptance: `goengine` links only wxBase (check `ldd`); tests pass; the
  GUI build still produces the byte-identical reference shot.

### M3: `goengined` and the socket protocol

- `wxAppConsole` daemon: load organ (with or without samples), scene
  (M1 format), state events, actions (press/release/scroll on element ids),
  audio and MIDI configuration. JSON lines over a Unix socket is enough;
  document it in `docs/protocol.md`.
- No hardware here: run without samples, or with samples and JACK's dummy
  backend / a null output.
- Acceptance: a script loads the demo, toggles "Montre 8'" through the
  socket, gets the state event, and sees it in the next scene query.

### M4: UI prototype

- Paint the scene from the daemon on Xvfb, repaint on events, send
  clicks as actions. Toolkit is open (it will run under cage on a
  DisplayLink screen, CPU rendering only, 1920x1080): pick one and say why
  in `docs/ui.md`.
- Acceptance: screenshot of the UI at the reference size matches the
  oracle within the M1 tolerance; clicking a drawstop toggles it.

The Go tools build on organ-dev with `scripts/remote.sh
scripts/build-ui.sh` (Debian's golang-go 1.24, installed). No Python: the
user prefers compiled languages (Go, Zig, C). `clang-format` is installed
there too. Format the fork's changed C++ files with
clang-format on organ-dev and copy them back: `remote.sh` only syncs one
way.

## Out of scope for now

- Real hardware, audio latency, MIDI keyboards, DisplayLink, cage, the
  mkosi image: they belong to other phases of PLAN.md.
- `dl-test` (VM 106) is the hardware test VM: leave it alone.
- Other organs than the demo, until M4 works; then add one with custom
  graphics and explicit positions (the demo uses the HW1 grid layout and
  built-in images only).

## Rules

- Licence: the fork stays GPL-2.0-or-later, and so does the UI, which
  links the engine (the user accepted this, 2026-12-02).
- Never touch pve2 itself (host config, the iGPU `10:00.0`); a pve2 freeze
  kills every VM. Work only inside organ-dev.
- Upstream's own guidance for the code base is in `grandorgue/CLAUDE.md`
  (build, tests, code style with clang-format).
