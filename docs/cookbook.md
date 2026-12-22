# Cookbook

Task-oriented recipes for sending Microsoft Teams Adaptive Cards from Go and Laravel for Go applications. Every recipe on this page is compiled and tested in `laravelmicrosoftteams/cookbook_test.go`.

## Send a deployment alert card

**Goal:** Post a full-width deployment summary with an icon, formatted text, a fact table, and an action button through a Laravel notification.

**Setup:** Register `laravelmicrosoftteams.New()` with a default webhook URL (`TEAMS_WEBHOOK_URL` or `cfg.SetDefaultWebhookURL`).

```go
type releaseAlert struct {
	Version string
	Commit  string
	URL     string
}

func (a releaseAlert) Messages(_ context.Context, _ any) (notification.Messages, error) {
	card := microsoftteams.Create().
		FullWidth().
		Title("Deployment "+a.Version+" complete").
		Content(
			microsoftteams.NewIcon().
				SetName("CheckmarkCircle").
				SetColor("Good").
				SetSize("Medium"),
			microsoftteams.NewTextBlock().
				SetText("Release **"+a.Version+"** is serving production traffic.").
				SetWrap(true),
			microsoftteams.NewFactSet().
				SetSeparator(true).
				SetFacts(
					microsoftteams.NewFact().SetTitle("Version").SetValue(a.Version),
					microsoftteams.NewFact().SetTitle("Commit").SetValue(a.Commit),
				),
		).
		Actions(
			microsoftteams.NewActionOpenUrl().
				SetMode("Primary").
				SetStyle("Positive").
				SetTitle("View Release").
				SetURL(a.URL),
		)

	return notification.Messages{
		Channels: []any{card},
	}, nil
}

// Send to the configured default webhook:
err := notification.Send(ctx, releaseAlert{
	Version: "v1.4.0",
	Commit:  "abc1234",
	URL:     "https://example.com/releases/v1.4.0",
}, any(notification.Routes{
	laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.DefaultRoute(),
}))
```

**How it works and pitfalls:** Call `Title` before `Content`, because `Title` writes directly to `body[0]`. Keep user-controlled strings out of action URLs unless you validate their scheme first.

## Route to multiple channels with named webhooks

**Goal:** Deliver notifications to separate Teams channels (`sales`, `ops`) using `Notifiable` models without storing webhook secrets in database records or queue payloads.

**Setup:** Register each named webhook in `laravelmicrosoftteams.New(...)`.

```go
type teamDestination struct {
	ChannelKey string
}

func (t teamDestination) MicrosoftTeamsRoute() laravelmicrosoftteams.Route {
	return laravelmicrosoftteams.NamedRoute(t.ChannelKey)
}

app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
			cfg.SetWebhook("sales", salesWebhookURL)
			cfg.SetWebhook("ops", opsWebhookURL)
		}),
	},
})
```

```go
err = notification.Send(ctx, orderPlaced{OrderID: "ORD-1042"}, teamDestination{ChannelKey: "sales"})
```

**How it works and pitfalls:** `NamedRoute("sales")` marshals to `{"kind":"named","name":"sales"}`, so queued notifications never write raw webhook URLs into Redis or database tables. If a named key is not configured, delivery fails with `microsoftteams.ErrMissingWebhookURL`.

## Send an on-demand notification with `card.To`

**Goal:** Deliver a notification synchronously when the webhook URL is chosen dynamically by the notification builder rather than a `Notifiable` model.

**Setup:** Use `notification.Routes{laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.FromCard()}` and set the URL with `card.To(webhookURL)`.

```go
type incidentNotice struct {
	WebhookURL string
	Summary    string
}

func (n incidentNotice) Messages(_ context.Context, _ any) (notification.Messages, error) {
	card := microsoftteams.Create().
		To(n.WebhookURL).
		Title("Incident opened").
		Content(microsoftteams.NewTextBlock().SetText(n.Summary))

	return notification.Messages{
		Channels: []any{card},
	}, nil
}

err := notification.Send(ctx, incidentNotice{
	WebhookURL: webhookURL,
	Summary:    "Queue depth exceeded threshold.",
}, any(notification.Routes{
	laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.FromCard(),
}))
```

**How it works and pitfalls:** `card.To(...)` takes precedence over any route returned by the recipient, matching PHP's `MicrosoftTeamsChannel::send()`. For queued notifications, use `NamedRoute` or `DefaultRoute` with a card that has no destination override. `AdaptiveCard.MarshalJSON()` rejects cards with `To(...)`.

## Restrict outbound webhooks to Microsoft domains

Restrict outbound webhook hostnames to Microsoft Teams and Power Automate domains before dialing.

**Setup:** Pass `microsoftteams.WithDefaultTeamsHosts()` to `NewClient` or set `TEAMS_ALLOWED_HOSTS` in Laravel configuration.

```go
client, err := microsoftteams.NewClient(
	microsoftteams.WithDefaultTeamsHosts(),
	microsoftteams.WithTimeout(15*time.Second),
)
if err != nil {
	return err
}

_, err = client.SendURL(ctx, "https://untrusted.example.test/hook", microsoftteams.Create().Title("Test"))
if errors.Is(err, microsoftteams.ErrDisallowedHost) {
	// Blocked before any network request is made.
}
```

**How it works and pitfalls:** `WithDefaultTeamsHosts()` permits `webhook.office.com`, `outlook.office.com`, `logic.azure.com`, `api.powerplatform.com`, `webhook.office365.us`, and `logic.azure.us` (including subdomains at label boundaries). Host allowlists restrict outbound webhook hostnames before dialing. Use network egress controls when DNS or proxies may be untrusted.
