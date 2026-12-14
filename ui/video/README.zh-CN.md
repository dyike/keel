# 用 Keel 生成视频

[English](README.md) | 简体中文

在仓库根目录运行以下命令，生成一段 8 秒的海上日落动画。需要 Gio 支持的离屏 GPU 后端，以及 PATH 中带 libx264 的 FFmpeg。

```sh
CGO_ENABLED=0 go run ./examples/video -out sunset.mp4 -fps 30
```

[示例源码](../../examples/video/main.go) 用 Go 绘制每一帧。已有的 Keel 组件也可以直接放进场景。

```go
func export(ctx context.Context, widget core.Widget) error {
    movie := video.Movie{Width: 1920, Height: 1080, FPS: 30, Frames: 150}
    return movie.MP4(ctx, "clip.mp4", func(gtx core.C, f video.Frame) {
        widget.Layout(gtx)
    })
}
```

- 画布为黑底，1 dp 对应 1 像素，无窗口边距。`Movie.MP4` 输出无声 H.264 视频，yuv420p 要求宽高为偶数。导出成功后替换目标文件。
- 第 i 帧的时间是 i/FPS 秒，从 0 开始。用 `f.Time.Seconds()` 驱动动画，组件的 `gtx.Now` 从 Unix 纪元同步推进。150 帧在 30 fps 下播放 5 秒，最后一帧采样于 149/30 秒。
- 在帧锁外启动导出。界面回调中可启动 goroutine，使用独立的组件状态和预加载的素材。场景在帧锁内执行，不会主动处理 `core.Update` 队列。取消 context 可停止导出。
- 用 `Movie.Render` 可以跳过 FFmpeg，逐帧读取 RGBA。消费函数在锁外同步执行，返回错误可中止渲染。像素缓冲区会复用，保留画面前请复制。
- 本包依赖 Keel 的 Gio、`ui/core`、`ui/theme` 和 `ui/internal/loop`。只有调用 MP4 或 MP4WithAudio 时才需要外部编码器。

## 旁白、配乐和封面

`Movie.MP4WithAudio(ctx, path, scene, tracks)` 将本地音频按 `[]video.Track` 混成 48 kHz 立体声 AAC。每轨指定文件 `Path`、毫秒精度的起始偏移 `Start` 和线性增益 `Gain`（1 为原音量，0 为静音）。短音轨补静音，长音轨截到视频末尾。混音不自动归一化，请为叠加留出余量。

`Movie.Still(ctx, scene, 30)` 直接渲染第 30 帧并返回独立的 RGBA 图像。它不会运行前面的帧，场景应根据采样时间计算姿态。参见[绘本示例](../../examples/storybook/README.zh-CN.md)。

## 图层与特效

运行[技术样片](../../examples/video/effects/main.go)可以看到三条光带汇聚、粒子飞散的效果。无需外部素材。

```sh
CGO_ENABLED=0 go run ./examples/video/effects -out effects.mp4
```

场景作者负责内容、分镜和素材。框架只接收 Go 函数。为保持抽帧和连续渲染一致，在创建场景时准备好轨迹、粒子和纹理，用当前时间直接计算位置。

```go
light := video.NewGlow(color.NRGBA{R: 70, G: 210, B: 255, A: 255})
movie := video.Movie{Width: 1280, Height: 720, FPS: 60, Frames: 240}
scene, err := movie.Compose(video.Layer{
    Start: 30, Frames: 180,
    Scene: func(g core.C, f video.Frame) {
        u := float32(f.Progress(0, 2*time.Second))
        light.Draw(g.Ops, f32.Pt(140+1000*u, 360), 96)
    },
})
if err != nil { return err }
return movie.MP4(ctx, "light.mp4", scene)
```

- `Movie.Compose` 按传参顺序从后往前叠画，使用同一个 Movie 预览和导出。图层从 Start 帧开始，持续 Frames 帧，0 表示到片尾。图层的 Index、Time 和 gtx.Now 都从本地零点起算。Transform 和 Opacity 只作用于当前层。
- `Path.ByLength` 预先按折线长度建立查找表。用归一化进度取点，曲率较大时增加分段数。
- `Frame.Trail` 按时间回采。`Trail.Draw` 允许采样时绘制光点，随后统一绘制连线。每个并行使用者需要独立的 Trail，顺序绘制可复用。
- `NewParticles` 接受固定种子和初始化函数。`Sample` 直接计算出生后的位置和归一化年龄，绘制方式由调用方决定。
- `Perspective.Project` 把相机坐标投影为像素位置和缩放比例。近裁面及其后方返回零缩放。调用方负责遮挡和深度排序。
- `NewGlow` 创建可复用的径向光斑，采用普通透明度混合。它不会对整幅画面执行泛光后处理。
