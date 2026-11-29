# UpdatePanel

English | [简体中文](update_panel.zh-CN.md)

`UpdatePanel` presents an application update: icon, title, installed/available
version summary, scrollable release notes, an automatic-update preference and
skip/later/install actions. It uses the active theme and locale. On macOS, put
it in a normal Keel window to get the system title bar and traffic lights.

```go
panel := kit.UpdatePanel(
    "A new version of Studio is available",
    "Studio 2.0 is available. You have 1.9.",
).Source("Gitee").Notes(markdown.New(releaseNotes))
panel.OnSkip(func() { /* persist the skipped version and close */ })
panel.OnLater(func() { /* schedule a reminder and close */ })
panel.OnInstall(func() { /* start the updater in a goroutine */ })
panel.OnChange(func(on bool) { /* persist the automatic-update preference */ })
panel.SetValue(savedAutomaticUpdates)
window.Open(window.Options{
    Title: "Software Update", Width: 680, Height: 660,
    Content: el.Root(panel),
})
window.Main()
```

Import `ui/kit`, `ui/el`, `ui/window`, and optionally `ui/markdown` in the
application. Keep a `markdown.Doc` instance to retain selection and parsed
content. The panel accepts any `el.View`; kit does not import markdown or HTTP.

## API

| API | Purpose |
| --- | --- |
| `UpdatePanel(title, summary)` | Create a panel; the app supplies version text |
| `SetTitle`, `SetSummary` | Replace application text |
| `Icon(el.View)` | Optional app image or icon in a 64dp slot; nil removes it |
| `Source(string)` | Optional release feed label; empty hides it |
| `Notes(el.View)` | Retained release-note content; nil removes it |
| `NotesHeight(dp)` | Zero (default) fills available height; positive values set a content-sized note viewport |
| `Value`, `SetValue`, `OnChange` | Automatic-download-and-install preference; assignment does not call back |
| `OnSkip`, `OnLater`, `OnInstall` | User actions; a nil handler disables its button |
| `SetDisabled(bool)` | Disable the panel, including custom note controls |

By default, the panel fills its bounded host: the header and actions keep their
measured height, and the notes absorb the remaining space. Buttons wrap in narrow containers.
Very short hosts fall back to outer scrolling instead of compressing content. Start with a 680×660dp window; long titles,
large fonts and narrow windows may require more height. The panel participates
in normal layout and is not itself a modal or a window. Use `Dialog.Body(panel.NotesHeight(320))`
for an in-window modal. Set `NotesHeight` when embedding in an unbounded scrolling host. Native close and Escape behavior belong to the hosting
window or dialog; clicking an action does not automatically close either.

## Interaction and semantics

Tab moves among controls; Space/Enter activate a focused button or checkbox.
Wheel/trackpad scrolling moves the notes without moving the footer. The panel
uses `group`, the release notes use `region`, and its children retain standard
`button` and `checkbox` semantics. A disabled action does not receive focus.

Callbacks run under the frame lock. Run downloads, signature verification,
installation and disk writes outside callbacks, returning visible changes through
`core.Update` (or `core.UpdateIf` for unchanged background checks). The application
owns the update feed, persistence, reminders, installation, restart and error UI.
This component performs no network requests, polling, downloads or installation.

## Validation

`ui/kit/update_panel_test.go` covers pointer/keyboard actions, preference
assignment, disabling/re-enabling, locale changes, scrolling and 320/640dp
layouts at 1×/2×. `ui/window/kit_update_panel_test.go` covers agent snapshots and
action routing. Preview with:

```sh
go run ./examples/components -section update_panel -lang zh-CN -theme dark
```

The gallery uses sample release notes and reports callbacks; it does not
install software or persist preferences.
