# Panel scene format

A scene is everything a renderer needs to draw an organ's panels like
GrandOrgue does. It comes from three sources:

- **from the engine library** (`go_engine_scene`, see
  [engine.md](engine.md)): GrandOrgue's own `Load`/`Layout`, no display.
  This is what `bourdon` uses. Texts come without `lines`, `face`,
  `scaledPoints` and `fontScale`; their font has `names` (every face name
  asked for) and the UI completes them (`textmeasure.LayoutScene`).
  `bourdon-engine scene <organ> <dir>` writes it to disk, completed.
- **from the ODF**, without GrandOrgue: `bourdon-scene odf` (Go, `ui/`)
  reads the organ definition file and lays it out with a port of
  GrandOrgue 3.17.3's own rules (`ui/internal/odf`, every part names the
  C++ it follows). A second, independent oracle.
- **from GrandOrgue's GUI**: the `headless` branch of the fork writes the
  scene of a loaded organ (`GrandOrgue -g --dump-scene`), texts measured
  by wx. The oracle the other two are checked against, element by
  element.

```sh
scripts/remote.sh scripts/build-ui.sh                    # Go tools -> ui/bin
B=ui/bin/bourdon-scene
scripts/remote.sh "$B odf /usr/share/GrandOrgue/packages/demo-*.orgue /tmp/odfscene"
scripts/remote.sh 'tools/dump-scene.sh /usr/share/GrandOrgue/packages/demo-*.orgue /tmp/scene'
scripts/remote.sh "$B compare-scenes /tmp/scene /tmp/odfscene"
scripts/remote.sh "$B render /tmp/odfscene 0 out/main.png"
scripts/remote.sh "$B compare-panel -tolerance 1 -out out/main reference/demo/main-panel.png out/main.png /tmp/odfscene 0"
```

`bourdon-scene odf` covers the panels the ODF defines (the main panel and
`Panel001..NumberOfPanels`), in both ODF formats (HW1 grids and
`NumberOfGUIElements`). The 15 other panels of GrandOrgue's window list
(couplers, setter, recorder...) are built in C++, not from the ODF, and
are not reproduced. Elements that name GrandOrgue's built-in controls
(`Type=Set`, `Type=General01`, setter labels, the crescendo `Swell`) use a
table extracted from the C++ sources (`bourdon-scene builtins grandorgue >
ui/internal/odf/go-builtins.json`). Built-in images are read from
`grandorgue/src/images` (`-images` to point elsewhere). State is that of
a freshly loaded organ without a combination file.

Two things had to match GrandOrgue's libraries exactly, not just its code:

- **Texts** (`ui/internal/textmeasure`): line breaks depend on text
  widths. wxGTK measures with Pango, i.e. HarfBuzz shaping at 10 pt x
  96 dpi = 13.33 px with each glyph advance rounded to a pixel; line height
  is ascent and descent each rounded up. go-text/typesetting (a Go port of
  HarfBuzz) with that rounding gives the same extents as wx for every text
  of the demo.
- **JPEG** (`ui/internal/jpeg`): the built-in woods are JPEGs. Go's
  decoder uses another IDCT and replicates chroma; the vendored copy uses
  libjpeg-turbo's islow IDCT, fancy upsampling and fixed-point colour
  conversion, and decodes the woods to the same pixels as wx.

`dump-scene.sh` runs `GrandOrgue -g --dump-scene <dir> <organ>` on Xvfb
with a fresh profile. In that mode GrandOrgue skips the settings dialog and
the update check, cancels any modal dialog (printing it to stderr), writes
the scene once the organ is loaded and exits: 0 if the scene was written,
1 otherwise (load error included).

## Files

- `<dir>/scene.json`
- `<dir>/images/NNNN.png`: every image the scene refers to, as GrandOrgue
  holds it in memory: built-in images (`../GO:wood17`, `drawstop01_on`,
  rotated wood included), organ files and `.orgue` archive members, with
  masks already turned into alpha.

## scene.json

```
format: 1
organ: organ name
fontScale: GOGUIPanelWidget's font scale (62 / line height of a 39 pt "M")
panels: [
  index, name, groupName, width, height, isOpenAtStart,
  elements: [ in drawing order, see below ]
]
images: [ id, source (file name or ../GO:name), mask, isBuiltIn,
          width, height, hasAlpha, file (images/NNNN.png) ]
```

Rects are `[x, y, width, height]` in unscaled panel pixels, after
`Layout()`. Image references are ids into `images`, `null` when none.
Every element has `index`, `kind`, `group` (its ODF section) and `rect`
(GrandOrgue's bounding rect). Elements tied to an engine object have
`control: {type, group, name}` (`type` is GrandOrgue's MIDI object type:
`Stop`, `Coupler`, `General`, `Switch`, `Enclosure`, `Manual`, `Label`...).

| kind | fields |
|---|---|
| `background` | `tiles: [{rect, tileOffset, image}]` (HW1 wood areas) |
| `manualBackground` | `manualNumber`, `tiles` (vertical and horizontal wood strips) |
| `image` | `tiles` (one) |
| `button` | `control`, `isPiston`, `tileOffset`, `images: {on, off}`, `mouseRect`, `mouseRadius`, `state: {isEngaged, isDisplayInverted, isReadOnly}`, `text` |
| `label` | `control` (or null), `tileOffset`, `image` (or null), `text` |
| `enclosure` | `control`, `tileOffset`, `images: [...]`, `mouseRect`, `mouseAxisStart`, `mouseAxisEnd`, `state: {value, maxValue}`, `text` |
| `manual` | `control`, `manualNumber`, `keys: [{midiNumber, isSharp, rect, mouseRect, images: {on, off}, isDown}]` |

`text`: `{text, rect, colour (#rrggbb), font: {name, points, face,
scaledPoints, isBold}, breakWidth, isAlignTop, lines: [{text, width,
height}]}`. Nothing is drawn when `breakWidth` is 0. `lines` is the text as
`GODC::WrapText` breaks it, with the extent of each line measured by wx at
scale 1 (an empty line has the height of "W"), so a renderer does not need
GrandOrgue's font metrics to lay it out.

## Drawing rules (what stock GrandOrgue does)

- Tiled elements (everything except manual keys): the image is tiled over
  `rect` starting at `-tileOffset` (alpha copied, not blended), then drawn
  at `rect`. Manual keys: the image at its own size at the key rect.
- Shown image: buttons `on` when `isDisplayInverted XOR isEngaged`;
  enclosures `images[(n - 1) * value / maxValue]`; keys `on` when `isDown`.
- Text (`wxDC::DrawLabel`, centred horizontally, and vertically unless
  `isAlignTop`): block width = widest line, block height = sum of line
  heights; `x = (2 * rect.x + rect.w - blockWidth) / 2`, same for `y`;
  each line is centred in the block and they are `height` apart. Long lines
  spill out of the rect.
- GrandOrgue draws the panel twice. Pass 1 draws every element over black;
  the result becomes the background (BG). Pass 2 starts from BG and draws
  every element again; an image with alpha is first composited over the BG
  pixels under it and given back its own alpha (`GOBitmap::BuildBitmapFrom`)
  before being drawn. But `GOBitmap` keeps its pass 1 bitmap when its cache
  check says nothing changed, and `BuildTileBitmap` compares the cached
  width with the new height and the reverse: square tiles (drawstops,
  pistons) and every manual key (`BuildScaledBitmap`) skip that composite
  and are simply drawn over the canvas a second time. Texts are drawn in
  both passes. So translucent edges come out darker than a single alpha
  blend, and differently for square and non-square elements. Our UI does
  not have to copy these quirks, but `bourdon-scene render` does, to prove
  the scene is complete (`-simple` and `-no-cache` turn them off).

## Result on the demo main panel (2026-12-02)

`bourdon-scene compare-scenes` between GrandOrgue's dump and the scene built
from the ODF: 0 differences on the 60 elements of the two ODF panels
(rects, images, mouse areas, states, texts, line breaks and extents).

`bourdon-scene render` of the ODF scene against
`reference/demo/main-panel.png` (1007x663):

| | pixels differing by more than 1 outside texts | max difference outside texts |
|---|---|---|
| two passes with the cache quirk (default) | 0 | 1 |
| two passes, composite everywhere (`-no-cache`) | 905 | 29 |
| one alpha-blended pass (`-simple`) | 37 | 27 |

Outside texts means outside the text rects and the line boxes (4 px
margin for glyph overhang). The remaining ±1 (563 pixels) is compositing
rounding (ours versus cairo); rendering GrandOrgue's dumped scene gives the
same numbers, so the images are identical. Inside texts the pictures
differ by the rasteriser (x/image/font versus cairo), as expected.

The engine library's scene (`bourdon-engine scene`, texts laid out by the
UI) gives the same results: 0 differences against GrandOrgue's dump with
`compare-scenes`, and the same render numbers.
