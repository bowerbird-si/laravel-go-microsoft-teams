# Configuration

Configure `laravelmicrosoftteams` through `TEAMS_*` environment variables, Go configure callbacks, named webhook routes, and queue settings.

## Environment variables

`laravelmicrosoftteams.New(...)` reads environment variables from `app.Env()` first, then runs any configure callbacks you pass in code.

| Variable | Purpose | Default |
| --- | --- | --- |
| `TEAMS_WEBHOOK_URL` | Default Microsoft Teams webhook URL used by `DefaultRoute()` and `SendDefault`. | none |
| `TEAMS_ALLOWED_HOSTS` | Comma-separated hostnames or suffix patterns (for example `webhook.office.com,logic.azure.com`) restricting outbound requests. | unrestricted (`https://` and loopback `http://`) |
| `TEAMS_TIMEOUT` | Per-request HTTP timeout. Accepts Go durations (`30s`) or positive integer seconds (`30`). | `30s` |
| `TEAMS_CONNECT_TIMEOUT` | TCP dial and TLS handshake timeout. Accepts Go durations or positive integer seconds. | `10s` |

Invalid environment values fail application boot during `Package.Register` without echoing secret webhook URLs. A non-blank `TEAMS_ALLOWED_HOSTS` must contain valid host patterns with no empty entries.

`Service.Send` and `Service.SendRaw` check the allowlist before calling a configured sender, including a custom `Config.Sender`. In-memory test fakes bypass the allowlist so tests can use synthetic domains. The default HTTP transport disables keep-alives. An HTTP error exposes a bounded retry delay only when the response has a single valid `Retry-After` header.

## Configure callbacks and named webhooks

Register named webhooks in `bootstrap/app.go` so notifications can reference channels by name instead of embedding secret URLs:

```go
pkg := laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
	cfg.SetDefaultWebhookURL(os.Getenv("TEAMS_WEBHOOK_URL"))
	cfg.SetWebhook("sales", os.Getenv("TEAMS_SALES_WEBHOOK_URL"))
	cfg.SetWebhook("ops", os.Getenv("TEAMS_OPS_WEBHOOK_URL"))
	cfg.AllowedHosts = []string{
		"webhook.office.com",
		"logic.azure.com",
		"api.powerplatform.com",
	}
	cfg.Timeout = 15 * time.Second
	cfg.QueueConnection = "redis"
	cfg.Queue = "notifications"
})
```

Names in `Config.SetWebhook`, `Config.Webhooks`, and `NamedRoute` must be 1–64 ASCII letters, digits, dots, underscores or hyphens and cannot contain `..`. Use names such as `ops.alerts` or `build-alerts`.

`Config` redacts `DefaultWebhookURL` and every entry in `Webhooks` across `String`, `GoString`, `Format`, `LogValue`, `MarshalText`, and `MarshalJSON`.

## Routing notifications

The `"microsoftTeams"` channel (`laravelmicrosoftteams.Channel`) resolves destinations in this order:

1. If the card has a destination set via `card.To(...)` or `card.ToWebhook(...)`, that destination wins.
2. Otherwise, the channel resolves the recipient's `laravelmicrosoftteams.Route`:
   - `WebhookRoute(rawURL)` or `Webhook(u)`: sends directly to that URL (synchronous sends only).
   - `NamedRoute(name)`: looks up `name` in `Service.WebhookURL(name)`.
   - `DefaultRoute()`: looks up `Service.DefaultWebhookURL()` (`TEAMS_WEBHOOK_URL`).
   - `FromCard()`: expects the card to carry its own destination via `card.To(...)`.
3. If neither the card nor the route provides a webhook URL, delivery fails with `microsoftteams.ErrMissingWebhookURL`.

## Queued notifications

When queuing notifications on `laravelmicrosoftteams.Channel`, use `NamedRoute` or `DefaultRoute` on the recipient. `Route.MarshalJSON()` refuses `WebhookRoute` and `Webhook` so raw webhook URL secrets are never written into queue storage, and `AdaptiveCard.MarshalJSON()` rejects cards with a `To(...)` or `ToWebhook(...)` destination or destination validation error. Build queued cards without a destination override. For wire JSON, call `card.ToJSON()` explicitly.

Queued route JSON is limited to 1024 bytes. Both `AdaptiveCard.MarshalJSON()` and `AdaptiveCard.UnmarshalJSON()` enforce `microsoftteams.MaxCardJSONBytes` (1 MiB) and 32 nested objects or arrays.

Set `cfg.QueueConnection` and `cfg.Queue` to assign a default queue connection or queue name on `Channel`.

## Direct service calls

Outside the notification router, fetch `*laravelmicrosoftteams.Service` from context:

- `laravelmicrosoftteams.Send(ctx, webhookURL, card)`
- `laravelmicrosoftteams.SendCard(ctx, card)`
- `laravelmicrosoftteams.SendDefault(ctx, card)`
- `laravelmicrosoftteams.SendNamed(ctx, "ops", card)`
- `laravelmicrosoftteams.DefaultWebhookURL(ctx)`
