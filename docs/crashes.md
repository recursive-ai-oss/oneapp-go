# Crashes

A panic in an event listener is printed and the app carries on, as a browser
would. A panic in other UI code or in an `App.Go` worker writes a crash report
and ends the program.

```go
app.OnFault(func(f *oneapp.Fault) {
    log.Printf("%v: %v\n%s", f.Source, f.Value, f.Stack)
})
```

Setting `f.Continue` where `f.CanContinue` keeps the app running.

Reports are text files in `crashes` under `App.StateDir`: time, app, version,
system, panic and stack. Nothing is sent anywhere. A panic message can hold
user data, so ask before you upload one. `WithCrashReports` moves the folder,
and an empty name turns reports off. A panic on a goroutine you started with
`go` is not seen: use `App.Go`.

`WithTrace` writes what the window receives from the system to standard error,
without typed text.
