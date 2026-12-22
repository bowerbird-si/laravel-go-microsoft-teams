# Getting started

Install `laravel-go-microsoft-teams`, build a Microsoft Teams Adaptive Card 1.5 payload, and register the `"microsoftTeams"` notification channel in Laravel for Go.

## Prerequisites

- Go 1.27 or newer.
- A Microsoft Teams Incoming Webhook or Power Automate Workflows webhook URL.
- For Laravel integration: `go.laravel.com` v0.5.0.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-microsoft-teams
```

The module contains three packages:

- `github.com/bowerbird-si/laravel-go-microsoft-teams` (`microsoftteams`): standard-library-only Adaptive Card builder, `WebhookURL`, and HTTP client.
- `github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams`: Laravel for Go package, `"microsoftTeams"` notification channel, and `Service`.
- `github.com/bowerbird-si/laravel-go-microsoft-teams/microsoftteamstest`: standard-library-only in-memory fake for tests.

## Minimal standalone example

Build an Adaptive Card and inspect its wire payload:

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
)

func main() {
	card := microsoftteams.NewAdaptiveCard().
		Title("Build complete").
		Content(microsoftteams.NewTextBlock().SetText("All checks passed")).
		Actions(microsoftteams.NewActionOpenUrl().
			SetTitle("View build").
			SetURL("https://example.com/builds/42"))

	fmt.Println(card.ToPayload()["type"])
}
```

To send the card to a webhook URL:

```go
client, err := microsoftteams.NewClient()
if err != nil {
	return err
}

result, err := client.SendURL(ctx, webhookURL, card)
if err != nil {
	return err
}
fmt.Println(result.StatusCode)
```

## Laravel for Go setup

Register `laravelmicrosoftteams.New()` in your application options and configure named or default webhook URLs:

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
			cfg.SetWebhook("alerts", os.Getenv("TEAMS_ALERTS_WEBHOOK_URL"))
		}),
	},
}
```

Implement `laravelmicrosoftteams.Notifiable` on a recipient or use on-demand `notification.Routes`:

```go
recipient := notification.Routes{
	laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.NamedRoute("alerts"),
}
err := notification.Send(ctx, alertNotification, any(recipient))
```

## Next

- Learn every card block and button option in [Adaptive Cards](adaptive-cards.md).
- Configure timeouts, host allowlists, and queues in [Configuration](configuration.md).
- See complete end-to-end patterns in [Cookbook](cookbook.md).
