# 三幅图讲故事

[English](README.md) | 简体中文

在仓库根目录运行。需要离屏 GPU、支持 libx264 和 AAC 的 FFmpeg。示例使用 macOS 的 Tingting 语音和 ffprobe。先检查第 30 帧、三个故事阶段、复述页和独立的 3:4 封面，再导出 60 秒竖屏视频。

```sh
go run ./examples/storybook -check examples/storybook/stars.json
go run ./examples/storybook examples/storybook/stars.json
```

默认写到 `work/story`。用 `-out 目录` 指定输出目录，可在选项后列出多个 JSON 文件。重跑会替换同名输出。

复制示例 JSON 后修改标题、问题、三句分镜、引导语和字幕。固定时间点为 0、6、18、32、44 秒。`art` 支持 scarf、stars、snow。新道具和动作在 art.go 的 panel 中实现。标题最多两行，每行最多 14 字，长标题请先检查排版。

音频路径以剧集 JSON 所在目录的 `../public` 为根。`audio.music` 可留空。设置 `audio.voiceover` 可使用整条已对齐的旁白并跳过系统语音，否则按每句的 voice、rate 和起始毫秒合成，读不完时返回错误。字幕区间左闭右开。发布文案和选题台账由制作人另行维护。

## 指尖魔法铺

用 `series: "magic"` 选择隔空跟画系列。第一集 `flower.json` 画圆，第二集 `rainbow.json` 画弧线。先观察光点，再缩小动作，最后独立画一次。视频按时间播放，不检测手势。第三轮从 45.6 秒到 53 秒留给孩子，不插入旁白。

```sh
go run ./examples/storybook -check examples/storybook/{flower,rainbow}.json
go run ./examples/storybook examples/storybook/{flower,rainbow}.json
```

`magic.go` 中的 rounds 定义动作起止时间，pointOnPath 控制轨迹。未指定外部音乐时，`score.go` 用相同的时间点合成音符和完成提示音，音量由 audio.musicVolume 控制。
