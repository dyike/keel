# Theme

English | [简体中文](theme.zh-CN.md)

`ui/theme` tube color, size scale and font. The component reads from the theme every time it renders, so after switching the theme, all windows will be changed to a new look in the next frame without rebuilding the view.

## Switch themes

```go
theme.Use("nord")          // Apply registered themes by name and remember names
theme.CurrentName()        // "nord"
theme.Names()              // All registered names can be used directly in the theme selection box
theme.Apply(myPalette)     // Apply an unnamed palette
```

`Use` and `Apply` should be called before opening the window, or called in the interface callback (holding the frame lock). Other goroutines use `core.Update(func() { theme.Use("dark") })`.

Built-in themes: `light`, `dark`, `nord`, `paper`, `solarized-dark`, `high-contrast`, and `aurora` with gradient.

## Palette and caching

Components use a subtle translucent `Palette.Outline` by default so cards, fields and overlays stay legible across every theme and nested surface, while `Border` provides slightly stronger dividers and explicit borders. To hide default component outlines, set `p.Outline = color.NRGBA{}` and apply the palette, or use `cx.Themed(p, view)` for one subtree. Per-component `Bordered(true)`, outline variants and style callbacks such as `.Border(1, theme.Border)` remain explicit overrides. Input fields use a `Primary` border for keyboard focus when `Outline` is visible, and fall back to a subtle background fill when `Outline` is transparent. Validation errors retain their state indicators.

Set `Palette.Frameless` to remove element outlines, including focus borders. Keyboard and input focus use a background fill instead; per-edge separators remain visible. This is opt-in and follows palette scopes.

`Light()`, `Dark()`, `Current()` returns a copy of the palette. Modify the copy when customizing and replace all colors with `Apply`; zero value fields are also applied.

```go
p := theme.Light()
p.Primary = theme.RGB(0x15803d)
theme.Apply(p)
```

`Apply` increments `theme.Revision()`, invalidates `cx.Cache` and requests a redraw. Your own rendering cache should also include the version number in the key. Colors should be read during Render; already constructed static elements, custom fixed colors, and Markdown independent colors need to be updated by the application itself. Modifying package-level color variables directly does not synchronize the Material, refresh the cache, or request a redraw.

| color | light default value | where to use |
| --- | --- | --- |
| `Bg` | `#f5f6f8` | Window background |
| `Surface` | `#ffffff` | Card and input box background color |
| `Outline` | `#0f172a17` | Subtle default component outlines |
| `Border` | `#0f172a1f` | Explicit borders, dividers |
| `Text` / `Muted` | `#1f2328` / `#6b7280` | Main text / secondary text, placeholder text |
| `Primary` / `PrimaryHover` / `PrimaryText` | `#2563eb` / `#1d4ed8` / `#1d4ed8` | Main button, focus border/hover/link and other blue text |
| `Danger` / `DangerHover` / `DangerText` | `#dc2626` / `#b91c1c` / `#b91c1c` | Danger Button / Hover / Wrong Text |
| `Success` / `Warning` / `Info` | `#15803d` / `#a16207` / `#0369a1` | Status text, icon |
| `Subtle` / `SubtleHover` | `#eceef1` / `#e2e5e9` | Secondary button, hover background color |
| `OnColor` | `#ffffff` | Text on solid primary color, dangerous background |
| `Highlight` | `#dbeafe` | Selected rows, selected items |
| `Scrim` | 40% black | Mask behind modal overlay |
| `CodeBg` / `CodeText` | `#f0f1f3` / `#1f2328` | CODE BLOCK |
| `Chart` | 8 classified colors | Chart series colors, used in order; one set of light colors and one set of dark colors, all passed color vision deficiency verification |

`OnColor` is for use on Primary / Danger solid backgrounds and is not guaranteed to fit all status colored backgrounds. Success, warning and prompt colors can be used for text and icons.

## Theme files

The theme file is JSON: choose a basic theme and only write the colors you want to change. The color name is the field name of `Palette`, which is not case-sensitive. The value can be written as `#rgb`, `#rgba`, `#rrggbb` or `#rrggbbaa`.

```json
{
  "name": "forest",
  "base": "light",
  "colors": {
    "bg": "#e8f3ea",
    "primary": "#2f7d4a",
    "primaryHover": "#26693d",
    "chart": ["#2f7d4a", "#c2410c"]
  }
}
```

```go
name, palette, err := theme.ParseTheme(data)
theme.Register(name, palette)
```

`chart` has up to 8 colors, and the basic theme will be used if not specified. `ParseTheme` returns an error when the wrong color name or color value is written.

## Gradient

`bgGradient` gives the window background, and `primaryGradient` gives the main button, progress bar, and user's chat bubble:

```json
"bgGradient":      {"from": "#10142b", "to": "#1f1843", "angle": 120},
"primaryGradient": {"from": "#7c5cff", "to": "#2fb8ff", "angle": 0}
```

`angle` is measured in degrees: 0 from left to right, 90 from top to bottom. The main button is dimmed when hovered and pressed, and the gradient does not disappear.

The gradient is just the appearance. `Bg` and `Primary` are still solid colors in these two places. The selected border, focus box, link and other places use solid colors. Therefore, you need to set `bg` and `primary` to a certain color in the gradient to look harmonious. When there is no gradient (zero value), the original solid color is not affected at all.

Elements drawn by yourself can also be used: `el.Div().BgGradient(theme.Gradient{From: a, To: b, Angle: 90})`. Passing a zero value will not change anything, so you can directly pass `theme.PrimaryGradient`, which will be a solid color without a gradient theme. Adjusting `Bg` later will replace the gradient.

## Watch theme files

When the designer changes the theme file, the effect can be seen without restarting the program:

```go
w, err := theme.WatchThemes("./themes", time.Second, func(names []string, err error) {
    if err != nil {
        log.Print(err) // A file was written incorrectly; other files are loaded as usual
    }
})
defer w.Stop()
theme.Use("forest")
```

- All `*.json`s in the directory are immediately registered on startup, so you can `Use` them immediately.
- Then check the modification time of the file at intervals. Changed files will be re-registered in the next frame (when the frame lock is held); if the theme being used (`CurrentName`) changes, it will be re-applied immediately.
- Using polling instead of file system events requires no additional dependencies and the behavior is consistent across platforms.
- Deleting the file will not unregister the registered theme.
- The component library example can be tried like this: `go run ./examples/components -themes ./mythemes -theme forest`.

## Spacing and sizing

The component takes its value from the scale and does not write numbers by itself. The same purpose looks the same everywhere, and if you want to change the design, you only need to change one place.

| Scale | Constant |
| --- | --- |
| Spacing (dp) | `SpaceXxs` 2, `SpaceXs` 4, `SpaceSm` 6, `SpaceMd` 8, `SpaceLg` 12, `SpaceXl` 16, `Space2xl` 24, `Space3xl` 32 |
| Rounded corners (dp) | `RadiusSm` 4, `RadiusMd` 6, `RadiusLg` 8, `RadiusXl` 12, `RadiusFull` |
| Font size (sp) | `TextXs` 11, `TextSm` 12, `TextMd` 13, `TextControl` 14, `TextBody` 15, `TextLg` 17, `TextXl` 20, `TextHeading` 22 |
| Shades | `ElevationSm`, `ElevationMd`, `ElevationLg`, color `theme.Shadow` |

Usage of spacing: `SpaceSm` between icons and text, `SpaceMd` between controls in a row, `SpaceLg` between control inner margins and form fields, `SpaceXl` for card inner margins, and `Space2xl` for dialog box and page inner margins.

```go
el.Div().Row().Gap(theme.SpaceMd).P(theme.SpaceXl).Rounded(theme.RadiusLg)
```

The spacing of the kit has been changed to this set of scales; the remaining 10, 14, and 20dp are deliberate visual fine-tuning, such as aligning the input box text and button text.

## Local themes

If you want to change the color of a certain area in a window (such as a dark sidebar in a light-colored window), use `cx.Themed`, see [Elements and Views · Local Theme](el.md#local-topic).

When writing your own Gio drawing code, you can use `theme.Scope(p)` to temporarily replace the palette and call the returned function to restore it; Scope does not trigger redrawing or change the version number. Partial themes do not automatically follow the system appearance.

## Fonts

`theme.Face` specifies the font priority of the main text, with glyph fallback; `theme.MonoFace` specifies the same-width font priority. Desktop and iOS builds give priority to system fonts, and bundled fallback fonts are only used when the system does not provide a glyph.

On Linux desktop, Keel queries the user's desktop font preferences once at startup (`gsettings` `org.gnome.desktop.interface` `font-name` / `monospace-font-name` and `fc-match`, including CJK fallback) and prepends them before `Face` and `MonoFace`. On macOS and Windows desktop builds, only Go Regular is embedded as the bundled fallback font (saving ~646 KB) unless built with `-tags embedgofonts`.

`MonoFace` tries monospaced families first, then reuses the full `Face` fallback list for CJK and other missing glyphs, so terminal text uses the same Chinese face as body text instead of an arbitrary Han fallback such as Arial Unicode MS. Latin text retains its monospaced font. On macOS, Keel's go-text copy also indexes the system font assets (`/System/Library/AssetsV2`), where PingFang lives; with upstream go-text, Chinese falls back to Hiragino Sans GB.

`theme.LoadFonts(data...)` receives the byte content of TTF, OTF, and TTC files, and redraws all windows after loading. The browser downloads and loads through `theme.FetchFonts("font.ttf")`; for Chinese font preparation, see [Run](web.md#build) in the browser.

For custom editors or code views that shape raw horizontal tabs (`'\t'`), `theme.TabAwareFaces(faces)` and `theme.NewTabAwareShaper(faces, options...)` map `'\t'` to a blank advance width in the same face without mutating shared font tables, preventing missing-glyph tofu boxes while preserving single-rune caret and selection offsets.

`BodySize` / `SmallSize` / `HeadingSize` are 15 / 13 / 22sp respectively, and the standard single-line field height is `ControlHeight` (36dp). `theme.Material`'s glyph formatter can be reused when drawing directly with Gio.

### Platform text (macOS)

With Keel's Gio and go-text copies (see `third_party/README.md`), macOS draws solid-color text with CoreText through purego (zero cgo), as native and WebKit apps do: the same antialiasing, stem darkening and gamma, where Gio's vector outlines blended in linear light looked thin and grey. iOS shares the same native CoreText system font lookup and shaping path. Shaping, layout and metrics stay Gio's; only glyph pixels change. Labels, inputs, rich ranges, markdown, the code editor, shimmer and `GlyphRenderer` use it. Text CoreText cannot draw — fonts built in memory, color emoji, sizes over 160 px — keeps vector outlines. Masks are cached in up to 128 256×256 pages (32 MiB). Smaller pages limit each fallback color copy to 256 KiB when path clipping or opacity requires a tinted texture.

`theme.PaintGlyphs(ops, shaper, glyphs, color, origin)` draws one shaped line the same way from custom code; `theme.PlatformText(shaper)` reports whether a shaper uses it. `theme.UsePlatformText(false)`, or `KEEL_TEXT=vector` in the environment, keeps vector outlines for comparison. With upstream Gio the hooks are absent and text keeps vector outlines.

## Reduced motion

macOS defaults to following the system "reduce dynamic effects" after running `window.Main()`, including runtime changes. Apps can override or restore this preference:

```go
theme.SetReducedMotion(true) // Explicitly turn off animation
theme.FollowSystemMotion()   // Restore follows the most recent system value
```

Called within a UI callback or `core.Update`. Automation mode uses explicit overrides to keep screenshots stable; other platforms allow animation by default and the app can still be closed.

### Glyph image cache

Custom terminal renderers can opt into `theme.GlyphAtlas`. For each frame, call `BeginFrame(shaper)`, `Prepare(params, glyphs, color)` for every run, then `Commit()` and `Paint(ops, params, glyphs, color)`. Prepare only the current frame; do not precompute future screens. A changed page gets one new immutable `ImageOp` for the frame. Call `Release()` when the renderer closes.

Use it at integral pixel translations, with font size already expressed in physical pixels and no extra scale or rotation. Other transforms should use `GlyphPainter`. Complex runs, translucent colors, unavailable GPU support and cache overflow use vector drawing. Color bitmap glyphs retain Gio's bitmap rendering.

Page pixels are limited to eight 512×512 RGBA pages (8 MiB), masks to 2 MiB and 4096 entries, and each mask to eight colors. Older page snapshots and GPU copies also use memory; `Stats()` reports current CPU cache storage, draw counts and successful mask batches. New masks are rasterized in batches of up to 64 isolated 64×64 tiles on one 512×512 scratch surface, sharing a GPU submission and readback. The temporary RGBA readback buffer adds 1 MiB until released. The first frame prepares its needed masks synchronously; later frames prepare up to 32 new masks each; the scratch GPU and readback buffer are released after the initial frame, then after 60 frames without a new mask if later glyphs recreate them. A static custom renderer can call `ReleaseScratch()` serially after `Commit()` when idle; cached masks and pages remain usable, and new glyphs recreate the temporary resources. `SubpixelPhases` is opt-in rounding, with the same quality tradeoff as `GlyphPainter`.

### Custom glyph renderer

`GlyphRenderer` coordinates the existing atlas and vector caches for custom single-line views. Keep one renderer per view. After shaping and positioning the glyphs, use the same `GlyphRun` in the prepare and paint passes:

```go
renderer.BeginFrame(shaper)
run := theme.GlyphRun{Params: params, Glyphs: glyphs, Color: color, Position: baseline}
renderer.Prepare(run) // prepare all visible runs before Commit
renderer.Commit()
renderer.Paint(ops, run)
```

`Position` is the baseline origin in physical pixels. Horizontal fractional positions are baked into the masks at four subpixel phases, and vertical fractions are cached at 1/64-pixel precision, avoiding an extra image interpolation. Edges can look sharper than fractionally translating a vector coverage texture. Complex runs, translucent text, unavailable GPUs and exhausted budgets retain the existing fallbacks. The caller owns shaping, clipping and semantic text; extra scale or rotation should use `GlyphPainter` directly. Glyph slices must stay valid until painting.

The custom renderer lazily allocates up to 32 image pages (32 MiB) and 32 colors per mask, while retaining the 2 MiB/4096 mask limits. The standalone `GlyphAtlas` keeps its eight-page/eight-color defaults. Pending masks are grouped into batches by vertical phase; changing the phase recreates the temporary GPU coverage cache so Gio cannot reuse coverage from another fractional translation.

Call `Release()` on close or when replacing a view. `ReleaseScratch()` can free temporary rasterization resources after `Commit()` when idle. Font changes invalidate both caches automatically. `Stats()` exposes the atlas budgets and draw counts. `BenchmarkGlyphRendererScrolling` compares a changing grid with whole-run drawing so downstream regressions can be reproduced in Keel.

CoreText faces are matched by the selected sfnt face’s PostScript name, not by the position in CoreText’s descriptor array. Variable fonts expand into named instances in that array, so a TTC face index can otherwise select a different region or weight. Missing exact identities use the outline fallback. System font scanning includes named weight instances whose other axes remain at their defaults. The shaper applies their variation coordinates and passes the instance identity to CoreText, so a Regular request can select PingFang SC Regular instead of the file’s default Medium. Instances without an exact PostScript identity retain outline rendering; arbitrary variation-axis selection is not provided.
