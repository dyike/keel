# Three-panel picture stories

English | [简体中文](README.zh-CN.md)

Run from the repository root with an offscreen GPU and FFmpeg with libx264 and AAC. The sample uses the macOS Tingting voice and ffprobe. Check frame 30, three story stages, the recap and a separate 3:4 cover before exporting the 60-second portrait movie.

```sh
go run ./examples/storybook -check examples/storybook/stars.json
go run ./examples/storybook examples/storybook/stars.json
```

The default output is `work/story`. Use `-out directory` to change it and pass one or more JSON files after the flags. Reruns replace matching outputs.

Copy the sample and edit the titles, hook, three panels, prompts and captions. The fixed scene boundaries are 0, 6, 18, 32 and 44 seconds. Supported `art` values are scarf, stars and snow. Add new props and actions in panel in art.go. Each of the two title lines accepts up to 14 characters. Check long titles visually.

Audio paths resolve from `../public` relative to the episode directory. Music is optional. Set `audio.voiceover` to a timed narration file to skip system speech. Otherwise each caption uses its own voice, rate and millisecond start time. An overlong utterance fails the export. Caption intervals exclude the end time. Maintain publishing copy and topic records separately.

## Fingertip Magic

Set `series` to `magic` for guided air drawing. Trace a circle in `flower.json` and an arch in `rainbow.json`. Follow the light, repeat with a smaller motion and try independently. Playback is timed and does not sense gestures. Leave 45.6–53 seconds free of narration for the independent turn.

```sh
go run ./examples/storybook -check examples/storybook/{flower,rainbow}.json
go run ./examples/storybook examples/storybook/{flower,rainbow}.json
```

In `magic.go`, rounds defines cue times and pointOnPath defines the gesture. Unless you supply a music file, `score.go` synthesizes a melody and chimes from the same cues. Set the level with audio.musicVolume.
