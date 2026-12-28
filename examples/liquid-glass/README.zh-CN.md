# Liquid Glass 演示画廊

[English](README.md)

运行 GPU 背景折射 Liquid Glass 演示程序：

```sh
go run ./examples/liquid-glass
```

该示例通过 6 个页面完整展示 Keel 的 GPU 背景折射 Liquid Glass 能力（macOS/iOS 使用 Metal，Linux/Android/Windows 使用 OpenGL ES 与 Vulkan）：

- **Overview**：全部特性的概览卡片与快捷跳转。
- **Over a page**：悬浮 Liquid Glass 工具栏实时折射下方滚动的彩色区块。
- **Interactive**：带色玻璃胶囊按钮与大块交互玻璃面板，悬停提亮高光边，按压向外放大。
- **Clarity**：大尺寸玻璃面板在 `GlassClarity(0 / 0.5 / 1)` 下的同背景清晰度对比。
- **Scroll edges**：滚动卡片上方的 Soft、Hard 与 Progressive blur 滚动边缘效果。
- **Blur**：无高光边、无折射的纯 GPU 渐进背景模糊（`BackdropBlur` + `BackdropBlurMask`）。
