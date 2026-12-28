# Liquid Glass Gallery

[简体中文](README.zh-CN.md)

Run the GPU backdrop-refracting Liquid Glass gallery:

```sh
go run ./examples/liquid-glass
```

This example showcases Keel's GPU backdrop-refracting Liquid Glass surfaces (Metal on macOS/iOS, OpenGL ES and Vulkan on Linux/Android/Windows) across six pages:

- **Overview**: Summary cards with quick navigation to every effect.
- **Over a page**: A floating Liquid Glass toolbar refracting colorful scrolling sections underneath.
- **Interactive**: Tinted glass pill buttons and an interactive glass pane that light their rim on hover and grow while pressed.
- **Clarity**: Side-by-side comparison of `GlassClarity(0)`, `GlassClarity(0.5)`, and `GlassClarity(1)` on large panes.
- **Scroll edges**: Soft, Hard, and Progressive blur scroll edge effects above scrolling cards.
- **Blur**: Standalone progressive GPU backdrop blur (`BackdropBlur` + `BackdropBlurMask`) without a refractive rim.
