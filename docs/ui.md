# Drawing GrandOrgue organs in our own UI

Requirement: the console UI must draw each organ exactly as its Organ
Definition File (ODF, `.organ`, optionally packed in a `.orgue` archive)
describes it: panels, background wood, drawstops, pistons, manuals,
enclosures (swell shoes), labels, with the sample set's own images. Survey of
GrandOrgue 3.17.3, `src/grandorgue/gui/panels` (about 5.3k lines).

## How GrandOrgue does it

Every panel element is a `GOGUIControl` subclass, and each one goes through
the same four steps:

| Step | What it does | Needs a display? |
|---|---|---|
| `Load(cfg, group)` | reads the ODF keys: `PositionX/Y`, `Width/Height`, `DispDrawstopRow/Col`, `DispButtonRow/Col`, `DisplayAsPiston`, `DispImageNum`, `ImageOn/Off`, `MaskOn/Off`, `TileOffsetX/Y`, `DispLabelText/Colour/FontSize/FontName`, ... with GrandOrgue's defaults and range checks | no |
| `Layout()` | turns grid positions into pixels through `GOGUIDisplayMetrics` / `GOGUILayoutEngine` (HW1 compatibility layout, drawstop and piston grids, manual placement) | no |
| `PrepareDraw(scale, bg)` | scales and tiles the images (`GOBitmap`) | yes (wxBitmap) |
| `Draw(dc)` | picks the bitmap for the current state and blits it, then draws text (`GODC`) | yes |

The state that drives drawing is small:
- buttons (stops, couplers, pistons, switches): on/off (`IsEngaged`, with
  `DisplayInverted`);
- manuals: which keys are down (each key has its own rect and on/off image);
- enclosures: a value 0..127 that selects one image out of N;
- labels: their text, which can change (e.g. combination numbers).

So the parsing and layout, which is where ODF compatibility lives (defaults,
legacy HW1 metrics, grids), is already separate from the drawing, which is
only "blit image X at rect R, draw text T".

The images come from three places: the organ directory, inside a `.orgue`
archive (read through GrandOrgue's archive layer), and GrandOrgue's built-in
images (`GOBitmapPrefix`: `drawstop01_on`, `piston03_off`, wood, keys).

## Design: the engine exports a scene, the UI only paints

Keep `Load` and `Layout` in the engine and stop there. After an organ is
loaded the engine publishes, per panel:

```
panel: id, name, size (w, h)
  element: id, kind (button|manual|enclosure|label|image|background),
           rect, mouse rect, z-order,
           images: state -> {file, mask, tile offset}   (buttons: on/off;
                   enclosures: list of N; manuals: per key rect + on/off)
           text: string, rect, colour, font name and size, alignment
           control: id of the engine object it shows and drives
```

plus a stream of state events (`button X engaged`, `key 60 on manual 1
down`, `enclosure 2 = 87`, `label 5 text = "12"`), and an image API to read
any image the scene refers to (organ dir, `.orgue` archive or built-in).

The UI:
- loads the images once, scales the panel to the screen (GrandOrgue also
  scales; `PrepareDraw(scale)`), and repaints elements on state events;
- sends input back as engine actions on element ids (press, release,
  scroll/drag for enclosures), mapped from touch or mouse through the mouse
  rects;
- picks which panels to show (main panel on the DisplayLink screen; others
  on demand).

Why this split:
- ODF fidelity comes from GrandOrgue's own `Load`/`Layout` code, unchanged,
  so every sample set that works in GrandOrgue lays out the same way.
- What the UI reimplements is only image blitting, tiling and text, which
  is small and easy to test against screenshots of stock GrandOrgue.
- The UI stays a separate process (any toolkit, any licence).

## Changes needed in the fork

- Split each `GOGUIControl` into a model part (`Load`, `Layout`, state
  accessors) built into the engine, and the wx drawing part left to stock
  GrandOrgue.
- `Load` asks image *sizes* for defaults (`Width` defaults to the image
  width, through `GOGuiImageCache` and `wxImage`). The headless engine
  needs only the dimensions: read them from the PNG/BMP/GIF headers, or keep
  `wxImage` (in wxCore, but usable without a display).
- Serialise the scene (JSON) and the state events over the control socket.
- Text measuring: `GOGUILabel`/`GOGUIButton` compute text rects with wx
  fonts at layout time. Either let the UI lay out text inside the given
  rect, or keep wx font metrics in the engine. Decide after comparing
  screenshots.

## Validation

- Use stock GrandOrgue 3.17.3 (phase 0) as the reference: screenshot each
  panel of a few sample sets at a fixed size, and compare with our UI at the
  same size.
- Start with the fixtures in `src/tests/testing/resources/minimal.organ`
  and a real sample set with custom graphics (to cover `ImageOn/Off`, masks,
  tiling and HW1 layout).

## Where it stands (2026-12-02)

The design above holds, with two changes the user chose:

- **No socket.** `bourdon` (Go, `ui/`) links GrandOrgue's engine library
  in-process through cgo ([engine.md](engine.md), "Decision"). The UI is
  GPL like the engine.
- **The UI measures texts.** The engine scene gives each text's string,
  rect, colour, requested font names, size and break width; the UI breaks
  and measures it (`ui/internal/textmeasure`, HarfBuzz via go-text, the
  same rounding as wxGTK/Pango). The engine needs no display.

The pieces:

| Package | Role |
|---|---|
| `internal/engine` | cgo binding of `goengine.h`: `New`, `Load`, `Scene`, `Images`, `Mouse`, `Events`, `Watch` (blocks on the engine's eventfd) |
| `internal/textmeasure` | text breaking and extents; `LayoutScene`/`LayoutElement` complete the engine's texts |
| `internal/render` | draws a panel like stock GrandOrgue, clipped redraw of changed elements |
| `internal/console` | scales the panel to the screen; with the engine, sends pointer input in panel coordinates and redraws the elements the engine reports (`UpdateElement`); without it, GrandOrgue's hit testing with local echo |
| `internal/wl` | Wayland client (wl_shm, fullscreen, pointer and touch), `Do` to run engine updates between Wayland events |
| `internal/shell` | the screen around the panel: a bar with the organ and the panel shown and a Settings button, touch menus to pick another (organ list from the engine, sorted by last use; every panel of the organ, GrandOrgue's built-in ones included), a status line for the engine's errors (tap to clear), a dot when the organ settings are modified; organs load in the background |
| `cmd/bourdon-pack` | `bourdon-pack -o out.orgue -title T [-odf a.organ]... <dir>`: a GrandOrgue organ package from a directory, as `GrandOrgueTool -c` but on every core (WAVs to WavPack through the `wavpack` command, those it rejects kept as WAV; stored zip64 entries with the CRC and sizes in the local headers, as GrandOrgue checks; `organindex.ini` from each ODF). Strassburg (7.5 GB of WAVs): 55 s and 3.2 GB, against about 2.5 h for GrandOrgueTool |
| `cmd/bourdon` | the console: `bourdon [-panel N] [-sound] [organ]` under cage; without an organ, the one used last; organ settings saved automatically 3 s after the last change (`internal/shell/autosave.go`), and on close and SIGTERM |
| `cmd/bourdon-engine` | `bourdon-engine scene <organ> <dir>`: the engine's scene on disk, for `bourdon-scene compare-scenes` and `render` |
| `internal/odf`, `cmd/bourdon-scene` | Go port of GrandOrgue's ODF reading and layout, kept as a test oracle (`bourdon -odf` runs without the engine) |

Checked on organ-dev with the demo organ:

- the engine scene equals GrandOrgue's own dump (`--dump-scene`) and the
  ODF port's scene on both ODF panels, texts included (`compare-scenes`:
  0 differences); rendered, it matches `reference/demo/main-panel.png`
  outside texts within Â±1;
- `go test ./internal/engine ./internal/console`: a touch on a drawstop
  goes to the engine, comes back as an element event, and the screen
  image changes there;
- under headless cage, `bourdon` loads the demo in about 0.12 s (1.2 s
  with samples) and draws 1280x720 in 14 ms; with `-sound` and no audio
  device it reports "Output device not found" and keeps running.
- `go test ./internal/shell`: the panel menu switches panels, the organ
  menu reloads the organ, a tap on a drawstop changes the screen;
  `ORGAN_SHOTS=dir` writes screenshots of the bar and menus;
- `go test ./internal/engine`: settings saved, the organ found in the
  list after a restart with the drawstop as saved, and pushed off again;
- `tools/sound-check.sh`: the demo with samples through an ALSA loopback,
  a pedal key with Bourdon 8' recorded at about -25 dBFS peak.
- `go test ./internal/engine -run Settings`: every setting applied, bad
  values refused, the organ's ones kept across a reload;
  `./internal/shell -run SettingsScreen`: the volume stepper and the
  temperament list through taps.
- `go test ./internal/engine -run AssignKeyboard` (needs `snd-virmidi`):
  waiting on a manual, a note on the virtual MIDI port assigns its device
  and channel to it, and the next note shows on the panel;
  `./internal/shell -run KeyboardSettings`: assigning from the settings
  screen, and leaving it stops waiting.

The settings screen (Settings in the bar, `internal/shell/settings.go`)
has four sections in a sidebar, each with a one-line summary; the
section shows its settings as cards of rows (name, a line of help, the
control): round −/+ steppers, pills for a choice among a few values,
rows with › that open a list (temperament, output device) with a back
button, pill buttons. Drawn with anti-aliased shapes (`draw.go`,
`x/image/vector`), three text sizes from the bar height.

- Sound: volume (a slider, −40 to +10 dB, with −/+ for 1 dB), level
  meter; output device and state; sample rate and buffer; restart.
- Tuning: temperament, transpose.
- Keyboards: a card per manual with what plays it and Assign / Remove
  (Assign: the next key played on any keyboard tells which one, device
  and channel; the card says so meanwhile, with Cancel); the connected
  keyboards with the manuals they play and a light while they are
  played (engine event `keyPlayed`). Identical USB
  keyboards differ by their USB socket (`usb-4-1.1.2.2`). Leaving the
  settings stops waiting for a key.
- Organ: when it was last saved, combination memory; release and
  polyphony.
- Display: colour, panel style.

There is no Save button: every change to the organ (stops,
combinations, keyboards, volume, temperament...) is saved once nothing
has changed for 3 s, so a power cut loses at most that; the console's
own settings (transpose, audio, colour) are saved at once. Loading
another organ or quitting saves too. Closing an organ always saves it
(drawing a stop is not a change for GrandOrgue, but the registration is
kept). Files are written to a new file, synced to the disk, then renamed
over the old one (the fork adds the fsync to GrandOrgue's config writer;
the directory was already synced), so a power cut leaves the old file or
the new one.

When an organ starts (Settings, Organ): **All stops off** (default; the
engine's `generalCancel`, GrandOrgue's G.C.: every control to the
general cancel state the organ gives it, so a blower can stay on) or
**As left** (then stop changes are autosaved too).

Startup: the organ that loaded last (kept in prefs.json, not GrandOrgue's
list, which stamps a newly found package as just used). While a load
runs its organ is noted; still noted at the next start, that load
stopped the console (out of memory) and the organ list opens with a
message instead. A first start with several organs opens the list.
Packages dropped into "Organ packages" (~/Documents/GrandOrgue) join
the list when the engine starts. Settings, Organ, Memory: sample depth
and in-memory compression (lossless, turned on at the first start),
from the next load, with a reload button.

Memory safety: each load gets a budget of the memory free when it starts
(MemAvailable less 512 MB and a tenth), as GrandOrgue's own memory
limit when lower: past it GrandOrgue's pool refuses and loading stops
(its default limit, all the RAM less 200 MB, let the kernel kill the
console first). An organ that ran out is dropped, not kept with pipes
missing, and the load fails with "Not enough memory for this organ (N GB
were free)" and what to change. The loading card shows the memory the
console holds and what is free (/proc), amber past 85%.

Loading: the window opens first, then the organ loads behind a card
with a progress bar, the sample being read and Cancel
(`go_engine_load_progress` is polled every 150 ms;
`go_engine_cancel_load`). Cancelled or failed, no organ is left (the
engine closed the previous one) and the organ list opens with a
message.

`ORGAN_SHOTS=dir go test ./internal/shell -run Shots` writes each
section at 1920x1080.

Navigation: the bar has three tabs across its width: Console (twice as
wide: the organ, and the panel shown when it is not the main one; the
main panel is called "Main console", GrandOrgue names it after the
organ), Organs and Settings. Tapping Console while on the console opens
the list of panels (tapping again closes it); from another tab it goes
back to the console.
Messages show as a snackbar at the bottom (4 s, errors 10 s; a tap
dismisses them). The tab shown is lit and
underlined; a tab tap shows its screen, a second tap stays; choosing a
panel or an organ goes back to Console. The organ and panel lists are
cards in the settings style (`menu.go`).

Colours follow Material You (`internal/theme`): a seed colour (brown,
orange, blue, green, purple, red; Settings, Display) gives tonal palettes
built in OKLCH (tones as CIE L*), and each role of a dark scheme takes a
tone of one (surfaces 8 to 30, a little lighter than Material's 6 to
22, accents 78, text on accents 20); the shell and the panels
(`console.ApplyScheme`) draw with the roles. Stops at rest use the
secondary container (tinted), drawn stops and switches the primary,
couplers the tertiary, tremulants an extra accent.

Panel style (Settings, Display; kept with the colour in
`~/.config/bourdon/prefs.json`): **Modern** (default,
`internal/console/modern.go`) draws the elements where the organ puts
them but flat, at screen resolution: drawstops as discs (colours
above); pistons as rounded buttons; manuals as plain keys (pressed in
the accent colour); swell pedals as bars; wood and decorations left out. The panel sits on
a desk (a rounded card lit from above: a gradient of the seed's hue,
tones 36 to 27) over a tinted background (tone 18), never on black;
knobs at rest are ivory (cream, tone 83, with a ring and a soft shadow,
as on a real console); drawn stops a strong tone 58 of the seed (couplers
the tertiary hue, tremulants another), with white lettering. Knob names are bold, dark (tone 12), one size
for every knob of the panel (the largest every name fits, at least 18.5%
of the diameter; a longer name alone gets smaller), never past the knob. **Classic** draws the organ's pictures as GrandOrgue does.
Shapes and texts come from `internal/paint` (anti-aliased, shared with
the shell).

Not done yet: audio routing over
several outputs (one stereo device for now),
multi-touch, scrolling panels larger than the screen (they are scaled
down).
Input injection under headless cage (`wlrctl`) does not reach clients
(each call creates and destroys a virtual pointer, and cage gives no
pointer focus to the new one), so the input path is tested without
Wayland.
