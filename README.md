# laravel-go-microsoft-teams

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-microsoft-teams/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-microsoft-teams/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-microsoft-teams) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-microsoft-teams/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2037%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`laravel-notification-channels/microsoft-teams`](https://github.com/laravel-notification-channels/microsoft-teams) 2.2.2: Microsoft Teams Adaptive Card webhook notification channel for Go and Laravel for Go.

The module has three packages. The root `microsoftteams` package imports only the Go standard library: it builds PHP-compatible Adaptive Card 1.5 payloads (`AdaptiveCard`, `TextBlock`, `Icon`, `Fact`, `FactSet`, `ActionOpenUrl`), validates and redacts Incoming Webhook and Power Automate Workflows URLs, rejects HTTP redirects, and sanitizes peer error responses. `laravelmicrosoftteams` adds the `"microsoftTeams"` Laravel for Go v0.5.0 notification channel, `TEAMS_*` configuration, queue-safe named webhook routing, and `Service`. `microsoftteamstest` provides an in-memory fake for tests.

## Quick start

```shellscript
go get github.com/bowerbird-si/laravel-go-microsoft-teams
```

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

This matches [`example_test.go`](example_test.go); CI compiles and runs it.

In a Laravel for Go application, register `laravelmicrosoftteams.New()`, configure default or named webhooks, and deliver cards through `notification.Send`:

```go
package main

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

type alertNotification struct {
	card microsoftteams.AdaptiveCard
}

func (n alertNotification) Messages(_ context.Context, _ any) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.card}}, nil
}

func main() {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}),
		Packages: []laravel.Package{laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
			cfg.SetWebhook("alerts", "https://webhook.example.test/alerts")
		})},
	})
	if err != nil {
		panic(err)
	}
	defer app.Close()

	ctx := app.Context(context.Background())
	fake, err := laravelmicrosoftteams.From(ctx).InstallFake()
	if err != nil {
		panic(err)
	}

	card := microsoftteams.Create().Title("Build finished")
	recipient := notification.Routes{laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.NamedRoute("alerts")}
	if err := notification.Send(ctx, alertNotification{card: card}, any(recipient)); err != nil {
		panic(err)
	}
	fmt.Println(fake.Count())
}
```

This example records a delivery in memory and prints `1`. Its counterpart runs in CI. [Laravel example](laravelmicrosoftteams/example_test.go)

## PHP parity

<!-- kit:parity -->
Follows [laravel-notification-channels/microsoft-teams](https://github.com/laravel-notification-channels/microsoft-teams) 2.2.2 (commit `ded5e6d8a266`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 24 | 20 | 4 | 0 | 37 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-microsoft-teams/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Every deliberate difference is recorded in [`parity.toml`](parity.toml) and detailed in [Migrating from PHP](docs/migrating-from-php.md).

- **Custom card elements (`card.custom_elements`):** PHP accepts application-defined `toArray()` objects in card content and actions. Go exposes built-in elements through sealed `ContentBlock` and `Action` interfaces. Use `Client.SendRaw` for custom payloads.
- **Redirects and error filtering (`client.redirect_and_error_filtering`):** Go rejects every HTTP `3xx` response (including `304`) without following `Location`, caps response reads at 1 MiB, preserves only recognized safe phrases in `*microsoftteams.HTTPError` (`WithheldDescription` otherwise), and exposes fixed transport diagnostics in `*microsoftteams.CommunicationError` to protect webhook credentials.
- **Skipping non-card notifications (`channel.skip_non_card`):** Go's `notification.NewChannel` is statically typed to `microsoftteams.AdaptiveCard`. Omit the card from `notification.Messages.Channels` when a recipient should skip the `"microsoftTeams"` channel.
- **Framework channel routing (`channel.framework_routing`):** Laravel for Go registers the typed `"microsoftTeams"` channel and `*laravelmicrosoftteams.Service` singleton via `laravelmicrosoftteams.New(...)`, resolves `Route` via `Notifiable.MicrosoftTeamsRoute()` or `FromCard()` without a notification argument, and returns `error` instead of an HTTP response.
- **Webhook URL validation and redaction:** `ParseWebhookURL` requires `https://` (or `http://` strictly on numeric loopback IPs `127.0.0.0/8` or `::1`), rejects userinfo, fragments, control characters, backslashes, and `.`/`..` path segments, redacts paths and query strings across formatting/logging/JSON.
- **Queue-safe named routes:** `Route.MarshalJSON()` refuses raw `WebhookRoute` values and `AdaptiveCard.MarshalJSON()` refuses cards with explicit destinations. For queued delivery, build cards without `To(...)` and use a configured `NamedRoute` or `DefaultRoute`. Use `ToJSON()` for wire JSON.

## Installation and configuration

Install the module, register `laravelmicrosoftteams.New()` in `bootstrap/app.go`, and configure:

| Variable | What | Default |
| --- | --- | --- |
| `TEAMS_WEBHOOK_URL` | Default Microsoft Teams webhook URL for `DefaultRoute()` and `SendDefault`. | none |
| `TEAMS_ALLOWED_HOSTS` | Comma-separated hostnames or suffixes restricting outbound POST requests. | unrestricted (`https://` and loopback `http://`) |
| `TEAMS_TIMEOUT` | Per-request HTTP timeout (Go duration such as `30s`, or positive integer seconds `30`). | `30s` |
| `TEAMS_CONNECT_TIMEOUT` | TCP dial and TLS handshake timeout (duration or positive integer seconds). | `10s` |

See [Getting started](docs/getting-started.md), [Configuration](docs/configuration.md), [Cookbook](docs/cookbook.md), and [Security](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-microsoft-teams` | `go.laravel.com` v0.5.0 | v0.5.0 | v0.5.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
46 tests · 37 PHP fixtures · 8 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-microsoft-teams`](https://github.com/bowerbird-si/laravel-rust-microsoft-teams): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, and features. Contributions written with AI coding agents are welcome too; please say what you checked. Run `scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you are unsure, open an issue first.

## Credits

Based on [`laravel-notification-channels/microsoft-teams`](https://github.com/laravel-notification-channels/microsoft-teams) 2.2.2 (MIT). Its licence notice is kept in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
