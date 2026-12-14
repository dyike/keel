# Generate video with Keel

English | [简体中文](README.zh-CN.md)

Run this command from the repository root to make an eight-second sunset animation.
It requires a working Gio offscreen GPU backend and FFmpeg with libx264 on PATH.

```sh
CGO_ENABLED=0 go run ./examples/video -out sunset.mp4 -fps 30
```

The [example](../../examples/video/main.go) draws each frame in Go.
You can also lay out an existing Keel widget directly in a scene.

```go
func export(ctx context.Context, widget core.Widget) error {
    movie := video.Movie{Width: 1920, Height: 1080, FPS: 30, Frames: 150}
    return movie.MP4(ctx, "clip.mp4", func(gtx core.C, f video.Frame) {
        widget.Layout(gtx)
    })
}
```

- The black canvas has one pixel per dp and no window padding. MP4 produces silent H.264 video in yuv420p, requires even dimensions and replaces the destination on success.
- Frame i samples i/FPS seconds from zero. Animate with `f.Time.Seconds()`. Widgets receive the same clock in `gtx.Now`, starting at the Unix epoch. At 30 fps, 150 frames play for five seconds with the last sample at 149/30 seconds.
- Start the export outside the frame lock. From a UI callback, launch a goroutine with independent widget state and preloaded assets. Scenes run under the frame lock. Rendering does not drain the `core.Update` queue. Cancel the context to stop.
- Use `Movie.Render` to consume RGBA frames without FFmpeg. The consumer runs synchronously outside the lock and may return an error to stop. Copy pixels before retaining them because the buffer is reused.
- This package depends on Keel's Gio, `ui/core`, `ui/theme` and `ui/internal/loop`. Only MP4 and MP4WithAudio require an external encoder.

## Narration, music and covers

`Movie.MP4WithAudio(ctx, path, scene, tracks)` mixes local files into 48 kHz stereo AAC. Each `video.Track` sets a file `Path`, a nonnegative `Start` offset at millisecond precision, and linear `Gain` (1 for unity, 0 for silence). Short tracks are padded with silence and long tracks end with the video. Leave headroom for overlapping tracks since mixing does not normalize levels.

`Movie.Still(ctx, scene, 30)` returns an owned RGBA image sampled directly at frame 30. Derive poses from time because earlier frames do not run. See the [storybook example](../../examples/storybook/README.md).

## Composition and effects

Run the [procedural demo](../../examples/video/effects/main.go) to see three light trails converge into a particle burst. It needs no external assets.

```sh
CGO_ENABLED=0 go run ./examples/video/effects -out effects.mp4
```

Keep storyboards, content and assets in the application. The framework accepts Go functions. Prepare paths, particles and textures once, then derive poses directly from the clock so seeking and sequential rendering agree.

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

- `Movie.Compose` draws layers back to front in argument order. Use the same Movie to preview and export. Start is inclusive and Frames counts frames, with zero extending to the end. Index, Time and gtx.Now restart locally. Transform and Opacity apply only to that layer.
- `Path.ByLength` precomputes a polyline distance table for normalized progress. Increase the segment count for tight bends.
- `Frame.Trail` samples past times. `Trail.Draw` lets you paint lights during sampling and then draws the connecting stroke. Reuse a Trail serially and keep separate instances for concurrent use.
- `NewParticles` accepts a seed and initializer. `Sample` computes position and normalized age directly. The caller chooses how to paint each particle.
- `Perspective.Project` returns a screen position and scale for a camera-space point. It returns zero scale at or behind the near plane. The caller handles occlusion and depth sorting.
- `NewGlow` builds a reusable radial sprite with normal alpha compositing. It does not apply a full-frame bloom filter.
