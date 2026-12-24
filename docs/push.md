# Push messages

Package `push` is for your server: it sends notifications to phones through
Apple's APNs and Firebase Cloud Messaging.

```go
p8, err := os.ReadFile("AuthKey.p8") // from your own secret store
if err != nil {
    log.Fatal(err)
}
key, err := push.ParseAPNsKey(p8, "KEYID12345", "TEAMID1234")
if err != nil {
    log.Fatal(err)
}
client, err := push.NewAPNs(key, "org.example.notes", push.Options{})
if err != nil {
    log.Fatal(err)
}
res, err := client.Send(ctx, deviceToken, &push.Message{Title: "Hello", Body: "A new note"})
if err != nil {
    log.Fatal(err) // misuse, a bad key or a cancelled context
}
if !res.Succeeded() {
    log.Print(res.Code, ": ", res.Advice())
}
```

`push.NewFCM` does the same with a Firebase service account. Keep keys out of
the app and the repository.

Receiving pushes in a phone app: not in this release.
