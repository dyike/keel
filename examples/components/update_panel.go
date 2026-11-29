package main

import (
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/kit"
	"github.com/dyike/keel/ui/markdown"
	"github.com/dyike/keel/ui/theme"
)

func init() {
	registerSection("update_panel", "feedback", func() core.Widget { return el.Root(newUpdatePanelGallery()) })
}

type updatePanelGallery struct {
	panel  *kit.UpdatePanelView
	status string
}

func newUpdatePanelGallery() *updatePanelGallery {
	g := &updatePanelGallery{}
	g.panel = kit.UpdatePanel(
		demoText("A new version of Keel Studio is available", "新版本的 Keel Studio 已发布"),
		demoText("Keel Studio 1.10.6 is available. You have 1.10.4. Would you like to update now?", "Keel Studio 1.10.6 可供下载，您现在的版本是 1.10.4。要现在下载吗？"),
	).Icon(kit.Icon(kit.IconComputer).Size(56)).Source("Gitee").Notes(markdown.New(demoText(`## New and improved

### Icons and rings

- Memory pressure can now appear in the top indicator, arc and system monitor ring.
- Set separate colors for the left and right earbuds. Settings now explain Bluetooth permissions and battery availability.
- Charging and connected-to-power indicators have independent colors. Existing preferences are retained.

### System monitoring and status panel

- Configure separate refresh intervals for CPU, GPU, memory, network, temperature and disk activity.
- Battery details combine CPU and GPU estimates over the most recent minute.
- Energy rankings retain ten entries, show five initially and remember the expanded state.
- Bluetooth battery indicators show charging state separately for each earbud and its case.
- Power flow reflects the battery contribution in watts. System power is now called whole-device power.

## Fixes

- Correct panel positioning after switching displays.
- Improve icon contrast in dark mode.
- Preserve the release-note scroll position when reopening the update window.

These release notes are sample content for the component demo.
`, `## 新增与改进

### 图标与圆环

- 新增内存压力百分比，可作为顶部标识、顶部圆弧、底部显示和系统监控环内显示的数据源。
- 耳机圆环可分别设置左耳、右耳和单弧的颜色；设置页增加蓝牙权限和设备电量提示。
- “充电中”和“已连接电源”拆成两种状态颜色，可分别设置；旧配置自动沿用原充电颜色。

### 系统监控与状态面板

- 硬件监控支持按 CPU 占用、GPU 占用、内存、网络、温度、磁盘读写分别设置刷新间隔。
- 电池详情页优化应用能耗列表：结合 CPU 和 GPU 估算，统计窗口调整为最近 1 分钟。
- 能耗排行保留前 10 名，默认展示 5 个，可展开、收起并记住状态。
- 蓝牙设备电量旁显示充电状态，左右耳和充电盒分别展示。
- 功耗流向图按瓦数比例显示电池补电部分；“系统功耗”改名为“整机功耗”。

## 问题修复

- 修复切换显示器后面板位置异常的问题。
- 修复深色模式下部分图标对比度不足的问题。
- 修复更新窗口关闭后再次打开时滚动位置丢失的问题。

以上内容仅用于组件演示。
`))).
		OnChange(func(on bool) {
			if on {
				g.status = demoText("Demo preference: automatic updates enabled", "演示偏好：已开启自动更新")
			} else {
				g.status = demoText("Demo preference: automatic updates disabled", "演示偏好：已关闭自动更新")
			}
		}).OnSkip(func() { g.status = demoText("Demo: skip version 1.10.6", "演示：跳过 1.10.6") }).
		OnLater(func() { g.status = demoText("Demo: remind me later", "演示：稍后提醒") }).
		OnInstall(func() {
			g.status = demoText("Install callback received. Connect your updater here.", "已收到安装回调，可在此接入应用的更新程序。")
		})
	return g
}

func (g *updatePanelGallery) Render(cx *el.Context) el.Element {
	box := el.Div().WFull().HFull().MaxW(el.Dp(720)).Items(el.Stretch).Child(g.panel.Render(cx))
	if g.status != "" {
		box.Child(el.Div().NoShrink().Px(theme.SpaceXl).Child(el.Text(g.status).Role("status").TextColor(theme.Muted)))
	}
	return box
}
