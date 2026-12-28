# Button

[English](button.md) | 简体中文

基于 el 的操作按钮，支持鼠标、键盘、图标和加载状态。默认 Primary 外观、32dp 高度、6dp 圆角；颜色在 Render 中读取当前主题。

```go
save := kit.Button("保存", saveOrder).Icon(kit.IconPlus)
deleteButton := kit.Button("删除", deleteOrder).Variant(kit.ButtonDanger)
```

Variant 接受 ButtonVariant：ButtonPrimary（零值）、ButtonSecondary、ButtonGhost、ButtonDanger、ButtonLink、ButtonText、ButtonSuccess、ButtonWarning、ButtonInfo、ButtonGlass。仅用 Variant 配置外观，不提供 Danger 等快捷入口。`ButtonGlass` 绘制胶囊形 Liquid Glass 表面并随指针移动高光边；配合 `GlassTint(color.NRGBA)`（或 `Selected(true)`，默认 `theme.Primary`）可呈现着色的醒目玻璃操作按钮。Size(float32) 指定高度 dp，推荐 28 / 32 / 40；非正数和非有限数忽略。窄容器限制为单行，遵守可用宽度。

Outline(true) 为兼容保留，表示无边框的着色样式：背景透明，文字使用对应变体色，悬停使用 `Subtle`，按下使用 `SubtleHover`。Compact(true) 缩小水平内边距，保留高度。Link 默认无水平内边距，Text 保留内边距。只有图标、没有文案的按钮为正方形，使用 Name 设置可访问名称。

Content(el.View) 替换可见文案和图标，传 nil 恢复。内容应为展示元素，不嵌套按钮或输入框；构造时的文案（或 Name）仍作为可访问名称。加载时隐藏内容的绘制并保留布局，在中央显示进度环。

Appearance(func(ButtonAppearance) ButtonAppearance) 在每次 Render 时修改当前变体配色，可配置正常、悬停、按下和键盘焦点颜色。`ButtonAppearance.Border` 已弃用并忽略。传 nil 恢复主题配色；自定义配色不使用 PrimaryGradient。成功、警告、信息变体按底色选择黑字或白字。禁用按钮仍无边框，使用主题禁用色。

Icon(IconName) 配置前置图标。Loading(bool) 设置加载状态，SetLoading 可在回调中更新。加载时会锁定按钮的静止宽度，避免切换时塌缩，并复用 Spinner 动画（有图标时替换图标，无图标时在保留的文案宽度上居中绘制 Spinner）。减少动画设置开启时显示静止进度环。

`TabStop(bool)` 与 `TabIndex(int)` 控制按钮是否参与顺序 Tab 导航及其排序位置（默认 0）。

SetText 更新文案，SetDisabled 更新禁用状态，均不触发点击回调。后台更新必须放在 core.Update 中。加载时保持焦点和 Tab 顺序，只忽略激活；不显示悬停、按下外观，使用默认光标。禁用时不参与 Tab 导航；父元素的 Disabled 同样限制按钮交互，同时禁用和加载时按禁用处理。Ghost、Link、Text 和 Outline 禁用时保持透明背景。

Tab / Shift+Tab 聚焦；Space / Enter 松开时激活一次。Hover、Active 和 FocusStyle 分别提供悬停、按下、焦点外观，不改变布局。按钮在默认、悬停、按下、选中、禁用和加载状态都不绘制常驻边框；只有键盘或程序聚焦时显示内嵌焦点环，鼠标聚焦不显示。

Agent 角色为 button，name 为文案；加载时 value 为 loading，disabled 为 false；只有自身或父元素禁用时 disabled 为 true。图标和 Spinner 是按钮内部装饰，不单独列入快照。

验证：`go run ./examples/components -section button`，加 `-theme dark` 检查深色。示例覆盖九种变体、着色/紧凑配置、自定义内容/配色、三个尺寸、图标、禁用、加载切换和窄容器。

## 选中状态

`Selected(true)` / `SetSelected(on)` 把按钮显示为已选中，例如工具栏里当前的视图、已启用的筛选；Agent 看到的 `selected` 为 true。实心按钮颜色加深；次要、轻量、文字和着色按钮使用 `Highlight` 底色与 `PrimaryText` 文字。点击不会自动切换，需要在 OnClick 里设置；一组互斥选项直接用 [ToggleGroup](toggle_group.zh-CN.md)。

按钮组见 [ButtonGroup](button_group.zh-CN.md)。

按钮尺寸设置最小高度。文字与自定义内容可随无障碍字体缩放撑高按钮，
并保留上下留白。
