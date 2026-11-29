# UpdatePanel

[English](update_panel.md) | 简体中文

`UpdatePanel` 展示桌面应用更新：应用图标、标题、当前版本与新版本说明、可滚动的更新日志、自动更新选项，以及跳过、稍后提醒、安装三个操作。颜色和内置文案跟随当前主题与语言。在 macOS 上放进普通 Keel 窗口，即可使用系统标题栏和红黄绿按钮。

```go
panel := kit.UpdatePanel(
    "新版本的 Studio 已发布",
    "Studio 2.0 可供下载，您现在的版本是 1.9。",
).Source("Gitee").Notes(markdown.New(releaseNotes))
panel.OnSkip(func() { /* 记录跳过的版本并关闭窗口 */ })
panel.OnLater(func() { /* 安排提醒并关闭窗口 */ })
panel.OnInstall(func() { /* 启动 goroutine 执行更新 */ })
panel.OnChange(func(on bool) { /* 保存自动更新偏好 */ })
panel.SetValue(savedAutomaticUpdates)
window.Open(window.Options{
    Title: "软件更新", Width: 680, Height: 660,
    Content: el.Root(panel),
})
window.Main()
```

应用按需导入 `ui/kit`、`ui/el`、`ui/window` 和 `ui/markdown`。保留 `markdown.Doc` 实例，避免重建时丢失选择和解析缓存。日志槽接受任意 `el.View`；kit 本身不导入 markdown 或 HTTP。

## API

| API | 用途 |
| --- | --- |
| `UpdatePanel(title, summary)` | 创建面板；版本说明由应用提供 |
| `SetTitle`、`SetSummary` | 修改应用文案 |
| `Icon(el.View)` | 64dp 图标槽，nil 移除；可传应用图片或图标 |
| `Source(string)` | 更新源名称，空字符串隐藏 |
| `Notes(el.View)` | 保留的日志内容，nil 移除 |
| `NotesHeight(dp)` | 默认 0，日志填满剩余高度；正数指定内容式面板的日志高度 |
| `Value`、`SetValue`、`OnChange` | 自动下载并安装更新的偏好；程序赋值不触发回调 |
| `OnSkip`、`OnLater`、`OnInstall` | 用户操作；未设置回调时对应按钮禁用 |
| `SetDisabled(bool)` | 禁用整个面板，包括日志中的自定义控件 |

默认填满有明确高度的容器：头部和底部操作按实际内容占高，剩余空间全部分配给日志区。窄容器内按钮会换行。极矮窗口可通过面板外层滚动查看，避免内容被压缩。建议从 680×660dp 窗口开始；长标题、大字体或窄窗口可能需要增加高度。面板参与普通布局，本身不是模态框或窗口。需要应用内弹窗时，可传给 `Dialog.Body(panel.NotesHeight(320))`。嵌入不限制高度的滚动容器时，也应通过 `NotesHeight` 指定日志高度。系统关闭按钮和 Escape 行为由承载窗口或 Dialog 管理；操作回调不会自动关闭它们。

## 交互与语义

Tab 移动焦点，Space/Enter 激活已聚焦的按钮或复选框。滚轮和触控板只滚动日志，底部操作保留在日志框外。面板使用 `group`，日志使用 `region`，子控件保留 `button` 和 `checkbox` 语义。禁用的操作不能获得焦点。

回调在帧锁内运行。下载、签名校验、安装和磁盘写入放到 goroutine 中，通过 `core.Update` 回写可见状态；可能没有变化的后台检查用 `core.UpdateIf`。更新源、偏好持久化、提醒、安装、重启和错误展示由应用负责。此组件不发网络请求，不轮询，也不下载或安装软件。

## 验证

`ui/kit/update_panel_test.go` 覆盖鼠标与键盘操作、程序赋值、禁用与恢复、语言切换、独立滚动，以及 320/640dp、1×/2× 布局。`ui/window/kit_update_panel_test.go` 覆盖 Agent 快照和操作回调。预览命令：

```sh
go run ./examples/components -section update_panel -lang zh-CN -theme dark
```

示例使用演示日志并显示回调结果，不安装软件，不保存偏好。
