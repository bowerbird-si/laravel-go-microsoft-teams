# Testing

Test Microsoft Teams notifications offline with `microsoftteamstest.Fake`, `laravelmicrosoftteams.Fake`, or `httptest.NewServer` over numeric loopback HTTP.

## In-memory fake in standalone code

`microsoftteamstest.New()` implements `microsoftteams.Sender`, records deep-copied snapshots of sent cards and raw payloads, and makes no network requests.

```go
fake := microsoftteamstest.New()
webhook, err := microsoftteams.ParseWebhookURL("https://webhook.example.test/workflows/ci-001")
if err != nil {
	t.Fatal(err)
}

card := microsoftteams.Create().
	Title("Nightly backup finished").
	Content(microsoftteams.NewTextBlock().SetText("Archive verified."))

if _, err := fake.Send(t.Context(), webhook, card); err != nil {
	t.Fatal(err)
}

fake.AssertSentCount(t, 1)
fake.AssertSent(t, func(r microsoftteamstest.Record) bool {
	return r.WebhookURL.Equal(webhook) && r.Card != nil
})
```

To test error handling without a network server, configure `fake.FailWith(&microsoftteams.HTTPError{StatusCode: 429, Description: "Too Many Requests"})` or `fake.RespondWith(202, []byte("accepted"))`. Call `fake.Reset()` to clear recorded deliveries.

## Faking in Laravel for Go tests

In `APP_ENV=testing`, install the fake on the application's `*laravelmicrosoftteams.Service`:

```go
fake := laravelmicrosoftteams.Fake(client)
defer laravelmicrosoftteams.From(client.Context()).RestoreFake()

if err := notification.Send(client.Context(), alert, recipient); err != nil {
	t.Fatal(err)
}

fake.AssertSentCount(t, 1)
```

Or call `laravelmicrosoftteams.From(ctx).InstallFake()` directly when you have an application context rather than a test client.

## Production guard

`InstallFake()` returns an error outside `APP_ENV=testing`, and `Package.Register` rejects a `*microsoftteamstest.Fake` configured on `Config.Sender` when `APP_ENV=production`.

## Testing HTTP transport with `httptest`

`ParseWebhookURL` permits plain `http://` strictly on numeric loopback IP literals (`127.0.0.0/8` and `::1`), and the default client transport bypasses `HTTP_PROXY` for numeric loopback endpoints. That lets you test full JSON encoding, headers, status handling, and redirect rejection against `httptest.NewServer`:

```go
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
}))
defer srv.Close()

client, err := microsoftteams.NewClient()
if err != nil {
	t.Fatal(err)
}

res, err := client.SendURL(t.Context(), srv.URL+"/workflows/test", microsoftteams.Create().Title("Ping"))
```

Never point tests at live Microsoft Teams endpoints or real webhook URLs.
