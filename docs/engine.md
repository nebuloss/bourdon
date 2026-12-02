# GrandOrgue as an engine

Survey of GrandOrgue 3.17.3 (tag `3.17.3-1`, cloned into `vendor/grandorgue`,
not committed) to answer: can we keep only its engine and write our own UI?

## Layout and size

| Part | Path | Lines (.cpp) | Role |
|---|---|---|---|
| core | `src/core` | 7.4k | files, WavPack, memory pools, threads, settings, temperaments. Library `GrandOrgueCore` |
| sound | `src/grandorgue/sound` | 6.3k | sampler, scheduler, reverb, audio ports (PortAudio, RtAudio, JACK) |
| model | `src/grandorgue/model` | 3.7k | manuals, stops, ranks, pipes, couplers, tremulants |
| midi | `src/grandorgue/midi` | 5.5k | MIDI in/out, matching, recorder/player |
| combinations | `src/grandorgue/combinations` | 3.5k | generals, divisionals, setter, crescendo |
| loader, config, control | | 2.7k | ODF reading, settings, buttons |
| **gui** | `src/grandorgue/gui` | **18k** | wx frames, dialogs, panel rendering |

Everything outside `gui/` (about 30k lines) is the engine we want.

## Coupling to wxWidgets

- wx is used everywhere, but mostly its **base** library: `wxString` (50
  files), `wxIntl`/`_()` (50), `wxLog` (32), `wxFile`/`wxFileName`. The
  top-level `find_package(wxWidgets REQUIRED base)` already treats base as
  the minimum. wxBase runs without a display, so it can stay.
- The **GUI** library leaks into the engine in a few places:
  - `GOOrganController` (the central object) builds the panel objects
    itself (`m_panels`, `m_panelcreators`, `GOGUI*Panel`) and includes
    `gui/dialogs/go-message-boxes.h` and `gui/frames/GOMainWindowData.h`.
  - `model/GOManual.cpp` and `control/GOButtonControl.cpp` include
    `gui/GOGuiOrgan.h`; `config/GOConfig.h` includes a dialog size helper.
  - `GOSoundSystem.cpp`, `GOSetter.cpp`, `GOOrganReader.cpp`, `GOEvent.*`
    use `wxWindow`/`wxMessageBox`/`wxImage` directly.
  - `GOGUIPanel` mixes the ODF panel *model* (positions, which control is
    where, wood and label images) with rendering (`wxImage`).
- The build compiles `gui/` sources into the same static library (`golib`)
  as the engine; only `GOGuiApp.cpp` is outside it.

So there is no headless mode today, and no library boundary to link against.

## Licence

GPL-2.0-or-later. A fork, and anything that links the engine, stays GPL. A
UI in a separate process talking over IPC is not a derived work of the
engine and can be licensed freely.

## Options

1. **Unmodified GrandOrgue, our UI drives it over MIDI.** GrandOrgue can
   map every stop, coupler, combination and the volume to MIDI input, and
   send state changes back on MIDI output. Our UI would be a separate app on
   a virtual ALSA MIDI port. No fork. Downside: GrandOrgue's own window
   still has to exist somewhere (cage shows one fullscreen client), the
   MIDI mapping has to be configured per organ, and anything not mappable
   to MIDI (loading an organ, audio settings) stays out of reach.
2. **Fork with a headless engine and a control socket.** Keep wxBase, drop
   wxCore/wxGTK from the engine:
   - move panel construction out of `GOOrganController` behind an interface
     (the panel *model* stays, rendering goes),
   - replace the handful of `wxMessageBox`/`wxWindow` calls with callbacks,
   - split `golib` into `goengine` (no gui sources) and the existing GUI,
   - add a small daemon (`wxAppConsole`) exposing a control API over a Unix
     socket: load organ, list/set stops, couplers, combinations, volume,
     audio/MIDI config, and an event stream of state changes.
   Our UI is a separate process (any toolkit, any licence). The patch is
   mostly mechanical and could be proposed upstream as a headless mode,
   which would keep the fork's maintenance small.
3. **Rewrite the engine.** Out of scope: the sampler, release alignment,
   tremulants, temperaments and ODF quirks are years of work that
   GrandOrgue already got right.

## Recommendation

Option 2, after a phase 0 run of stock GrandOrgue (to learn which UI parts
matter on this console). The UI only needs what an organist touches: stop
jambs, couplers, combination pistons, crescendo/swell indicators and an
organ picker. The ODF panel model (positions and images per control) can be
sent over the socket so the UI can reproduce the organ's own layout, or the
UI can generate a simpler layout from the stop list.

## Decision (2026-12-02): the engine as a library inside the UI

The user chose a Go binding over a socket: the UI process links
GrandOrgue's engine (cgo) and is therefore GPL-2.0-or-later too, which is
fine for this project. A daemon stays possible later as a thin wrapper over
the same C API. One consequence: a crash of the UI stops the sound, so the
UI code stays small and recovers from panics in its event handlers.

The fork builds it with `-DGO_BUILD_ENGINE=ON` (`scripts/build.sh` sets
it): `grandorgue/build/lib/libGrandOrgueEngine.so`, C API in
`grandorgue/src/grandorgue/engine/goengine.h`, implementation in
`engine/GOEngine.cpp`. Only `go_engine_*` symbols are exported.

| Function | What it does |
|---|---|
| `go_engine_new(instance, config, &err)` | starts the engine thread; `instance` is GrandOrgue's `--instance` (settings and cache apart from a stock install) |
| `go_engine_load(e, path, with_sound, &err)` | `.organ` or `.orgue` (installed like `GrandOrgue <file.orgue>` does). Without sound: panels only, controls still work |
| `go_engine_scene(e)` | JSON scene of every panel ([scene.md](scene.md)), texts not measured |
| `go_engine_image(e, id, &w, &h, &rgba)` | an image of the scene, non-premultiplied RGBA |
| `go_engine_mouse(e, panel, kind, x, y, amount)` | press / drag / release / right press / wheel in unscaled panel coordinates; GrandOrgue's own hit testing (`GOGUIPanel::HandleMouse*`) |
| `go_engine_event_fd(e)`, `go_engine_events(e)` | an eventfd, readable when `go_engine_events` has something: elements to redraw (the element as in the scene), messages (message boxes, log errors and warnings), commands (`exit`), `modified` (the organ settings changed or were saved) |
| `go_engine_organs(e)`, `go_engine_load_organ(e, index, with_sound, &err)` | GrandOrgue's organ list (installed packages, organs loaded before) and loading one of it |
| `go_engine_save(e, &err)` | saves the organ settings; closing the organ (another load, destroy) saves them when they changed, as stock GrandOrgue does when told to save on close |
| `go_engine_load_progress(e, &value, &max, &text)`, `go_engine_cancel_load(e)` | the load going on, from any thread (the load blocks the engine thread): progress, and a cancel that leaves no organ (GrandOrgue keeps a part of it; the engine drops it) |
| `go_engine_settings(e, refresh)`, `go_engine_set(e, name, value, &err)` | console settings: volume, release length, temperament, combination memory (saved with the organ); transpose, polyphony, audio device, sample rate, buffer (saved at once; the audio ones reopen the audio); audio panic; meters on/off; MIDI inputs, the keyboards of each manual, assigning one by playing a key on it (`learnKeyboard`, event `keyboardAssigned`) and removing them (`clearKeyboards`); event `keyPlayed` (a keyboard played a note). Events `settings` (something changed) and `meters` (about 14 per second while on). MIDI comes through ALSA only: JACK MIDI is off, since a JACK server (PipeWire's too) bridges every ALSA port and notes would come twice |

How it runs without a display, although `golib` still links wxGTK:

- The engine runs wx's event loop in a thread of its own as a
  `wxAppConsole` (never `gtk_init`): timers, `CallAfter` and pending events
  work, no window or display connection is ever made. Every API call is
  marshalled onto that thread (`CallAfter` + future), the way GrandOrgue's
  GUI thread does its work. MIDI input is processed on the MIDI threads as
  in `GOGuiOrgan`.
- The engine code posted its application events (message boxes, meters,
  setter values, menu commands) to `wxTheApp->GetTopWindow()`. They now go
  through `GOPostAppEvent()` (`GOEvent.h`): the top window by default, the
  engine's handler when one is set. Same for the two `wxMessageBox`
  questions of `GOOrganReader` (`GOAskYesNo`) and the setter's
  `UpdateWindowUI`.
- `GOFont` built `wxNORMAL_FONT` in its constructor, which needs GTK. It now
  records the names and size asked for and builds the `wxFont` when it is
  first drawn. The engine scene therefore gives the requested font names;
  the UI picks the last one fontconfig knows, as `wxFont::SetFaceName`
  would, and measures the texts itself.
- `GOGUIPanel` gained a listener (`GOGUIPanelListener`) told about every
  control change of its elements, from whatever thread; the engine turns
  those into element events.
- `GOStdPath::SetBaseDir`: resources (metronome sounds, translations) are
  found next to the library (`<prefix>/lib/..`) instead of next to the
  executable.

Controls work the same with or without sound: when no audio device is
open (no `-sound`, or the device is missing) the engine starts the
organ's controls only (`GOOrganController::StartControls`, what
`StartOrgan` does minus the sound and MIDI), so combinations, the setter
and drawstops engaged by default behave as with sound. Without it an
engaged drawstop could not be pushed off (its internal state is only set
when playback starts), as in stock `GrandOrgue -g`. Audio panic (a setter
button) closes and reopens the audio and starts whichever applies.

The GUI build is unchanged (byte-identical reference shot). The next step
toward upstream's shape is still the `golib` split: then the engine library
would link wxBase only (`ldd` shows wxGTK today, unused).
