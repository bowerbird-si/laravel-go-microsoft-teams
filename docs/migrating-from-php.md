# Migrating from PHP

Side-by-side mapping from `laravel-notification-channels/microsoft-teams` 2.2.2 (PHP) to `laravel-go-microsoft-teams`, including every deliberate difference and migration trap.

## Before and after

In PHP:

```php
use NotificationChannels\MicrosoftTeams\Actions\ActionOpenUrl;
use NotificationChannels\MicrosoftTeams\ContentBlocks\Fact;
use NotificationChannels\MicrosoftTeams\ContentBlocks\FactSet;
use NotificationChannels\MicrosoftTeams\ContentBlocks\TextBlock;
use NotificationChannels\MicrosoftTeams\MicrosoftTeamsAdaptiveCard;

return MicrosoftTeamsAdaptiveCard::create()
    ->to(config('services.microsoft_teams.webhook_url'))
    ->title('Subscription Created')
    ->fullWidth()
    ->content([
        TextBlock::create()->setText('You got a **new subscription**.'),
        FactSet::create()->setFacts([
            Fact::create()->setTitle('Plan')->setValue('Pro'),
        ]),
    ])
    ->actions([
        ActionOpenUrl::create()
            ->setTitle('Open Dashboard')
            ->setMode('Primary')
            ->setStyle('Positive')
            ->setUrl('https://example.com/dashboard'),
    ]);
```

In Go:

```go
card := microsoftteams.Create().
	To(webhookURL).
	Title("Subscription Created").
	FullWidth().
	Content(
		microsoftteams.NewTextBlock().SetText("You got a **new subscription**."),
		microsoftteams.NewFactSet().SetFacts(
			microsoftteams.NewFact().SetTitle("Plan").SetValue("Pro"),
		),
	).
	Actions(
		microsoftteams.NewActionOpenUrl().
			SetTitle("Open Dashboard").
			SetMode("Primary").
			SetStyle("Positive").
			SetURL("https://example.com/dashboard"),
	)
```

## API and configuration mapping

| PHP (`laravel-notification-channels/microsoft-teams` 2.2.2) | Go (`laravel-go-microsoft-teams`) |
| --- | --- |
| `MicrosoftTeamsAdaptiveCard::create()` | `microsoftteams.Create()` or `microsoftteams.NewAdaptiveCard()` |
| `$card->title($title)` | `card.Title(title)` |
| `$card->fullWidth()` | `card.FullWidth()` |
| `$card->to($url)` | `card.To(rawURL)` or `card.ToWebhook(u)` |
| `$card->getWebhookUrl()` | `card.WebhookURL()` (`(WebhookURL, bool)`), `u.ExposeURL()` |
| `$card->toNotGiven()` | `card.ToNotGiven()` / `!card.HasWebhookURL()` |
| `$card->content([...])` | `card.Content(blocks...)` / `card.AddContent(block)` |
| `$card->actions([...])` | `card.Actions(actions...)` / `card.AddAction(action)` |
| `$card->toArray()` | `card.ToPayload()` / `card.ToJSON()` |
| `TextBlock::create()->set...()` | `microsoftteams.NewTextBlock().Set...()` |
| `Icon::create()->set...()` | `microsoftteams.NewIcon().Set...()` |
| `Fact::create()->setTitle()->setValue()` | `microsoftteams.NewFact().SetTitle().SetValue()` |
| `FactSet::create()->setFacts([...])` | `microsoftteams.NewFactSet().SetFacts(...)` |
| `ActionOpenUrl::create()->setUrl(...)` | `microsoftteams.NewActionOpenUrl().SetURL(...)` |
| `MicrosoftTeams::send($url, $data)` | `client.Send(ctx, webhook, card)` / `client.SendRaw(ctx, webhook, payload)` |
| `MicrosoftTeamsChannel` (`'microsoftTeams'`) | `laravelmicrosoftteams.Channel` (`laravelmicrosoftteams.ChannelName`) |
| `MicrosoftTeamsServiceProvider` | `laravelmicrosoftteams.New(...)` |
| `routeNotificationForMicrosoftTeams()` | `Notifiable.MicrosoftTeamsRoute() Route` |
| `Notification::route(MicrosoftTeamsChannel::class, null)` | `notification.Routes{ChannelName: laravelmicrosoftteams.FromCard()}` |
| `config('services.microsoft_teams.webhook_url')` | `TEAMS_WEBHOOK_URL` / `laravelmicrosoftteams.DefaultRoute()` |
| `CouldNotSendNotification::microsoftTeamsWebhookUrlMissing()` | `microsoftteams.ErrMissingWebhookURL` |
| `CouldNotSendNotification::microsoftTeamsRespondedWithAnError()` | `*microsoftteams.HTTPError` (`microsoftteams.ErrHTTPError`) |
| `CouldNotSendNotification::couldNotCommunicateWithMicrosoftTeams()` | `*microsoftteams.CommunicationError` (`microsoftteams.ErrCommunication`) |

## Deliberate differences from PHP

The parity matrix tracks the following differences as `diverged`. [Parity matrix](../parity.toml)

1. **HTTP error descriptions (`client.http_error`):** `*microsoftteams.HTTPError` preserves the HTTP status code and exposes only recognized, safe error phrases from the response body (`WithheldDescription` otherwise), keeping webhook credentials out of error strings.
2. **Transport error diagnostics (`client.communication_error`):** `*microsoftteams.CommunicationError` exposes fixed transport diagnostics (`request timed out`, `request canceled`, `connection refused`, `HTTP transport error`) and unwraps `context.Canceled` or `context.DeadlineExceeded`, keeping raw URLs out of error strings.
3. **Skipping non-card notifications (`channel.skip_non_card`):** Go's `notification.NewChannel` is statically typed to `microsoftteams.AdaptiveCard`. To skip delivery for a recipient, omit the card from `notification.Messages.Channels` in your notification's `Messages` method.

4. **Custom elements (`card.custom_elements`):** PHP accepts application-defined objects implementing `toArray()` in `content()` and `actions()`. Go provides built-in elements through sealed `ContentBlock` and `Action` interfaces. Use `Client.SendRaw` for custom payloads.
5. **Redirect rejection (`client.redirect_rejection`):** PHP's `Http::post()->throw()` throws on HTTP `4xx` and `5xx`. Go rejects every `3xx` response, including `304`, without following `Location`.

## Migration traps

- **Immutable builders:** Every Go builder method returns a new copy. Write `card = card.Title("...")`, not `card.Title("...")` with the return value discarded.
- **`Title` overwrites `body[0]`:** Just like PHP, calling `Title` after `Content` replaces index 0 of `body`. Call `Title` first if you want a heading above content blocks.
- **Queued notifications use configured routes.** `Route.MarshalJSON()` rejects explicit URLs and `AdaptiveCard.MarshalJSON()` rejects cards with `To(...)` or `ToWebhook(...)`. Register destinations with `Config.SetWebhook` and use `NamedRoute` or `DefaultRoute` with cards that have no override. Names must be 1–64 ASCII letters, digits, dots, underscores or hyphens and cannot contain `..`. Card JSON decoding accepts up to `MaxCardJSONBytes` (1 MiB) and 32 nested objects or arrays.
- **Webhook URL validation:** `ParseWebhookURL` requires `https://` (or `http://` strictly on numeric loopback IPs `127.0.0.0/8` or `::1`) and rejects `http://localhost`, userinfo, and fragments.
- **HTTP transport defaults.** The default transport disables keep-alives, and the client suppresses retry delays when it sees duplicate `Retry-After` headers. The Laravel service applies its host allowlist to custom `Config.Sender` values during delivery. In-memory test fakes bypass the allowlist.
