# Audio, video and speech

`audio` and `video` elements play local files and bundled resources, with the
usual events and script-like control from the component. Media at an `http`
address is not played.

Windows and macOS decode with the system's codecs. On Linux, sound is decoded
in Go: MP3, AAC, FLAC, Opus and Vorbis.

On Linux a video element shows no picture yet.

`App.SoundAvailable` says whether sound can be heard. Where it cannot (headless,
no sound server) elements still play: a clock keeps position and events.

A video can float above other windows: `Window.RequestPictureInPicture`.

## Speech

```go
remove := app.OnSpeech(func(e speech.Event) {
    if e.Type == speech.End {
        log.Print("done")
    }
})
defer remove()
app.Speech().Speak(speech.Utterance{Text: "Ready", Lang: "en-GB", Mute: true})
```

Voices come from Speech Dispatcher on Linux (none if it is not installed), SAPI
on Windows and AVSpeechSynthesizer on macOS.

Recording from a microphone or camera and playing raw samples are
[oneplatform](https://pkg.go.dev/recursiveai.org/go/oneplatform)'s.
