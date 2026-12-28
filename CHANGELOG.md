# Changelog

All notable changes to this project will be documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). This project follows the package kit's
versioning rules: while the version is `0.x`, a minor release may break, a patch will not.

## [Unreleased]

## [0.4.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Migration from 0.3

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.3.0
    go.laravel.com v0.5.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-microsoft-teams@v0.4.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.4.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.3.0] - 2026-12-22

Requires `go.laravel.com` v0.5.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.5.0 (was v0.4.0).
- Updated `notification.Notification` examples and tests for Laravel for Go v0.5.0's `Messages(ctx context.Context, notifiable)` signature.
- Changed `HTTPError` and `CommunicationError` `Error`, formatting, logging, JSON marshaling, and `Unwrap`/`Is` methods to value receivers so dereferenced values redact identically to pointers (#5).
- Enforced `MaxCardJSONBytes` and nesting depth limits during `AdaptiveCard.MarshalJSON()` so oversized or deeply nested cards fail before enqueue (#5).
- Upgraded package kit scaffolding to `kit-v0.3.31`.

### Fixed

- Preserved large integer JSON numbers in `microsoftteamstest.Fake.SendRaw` via `json.Decoder.UseNumber()` instead of `float64` rounding (#5).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.5.0 github.com/bowerbird-si/laravel-go-microsoft-teams@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.3.0
    go.laravel.com v0.5.0
)
```

Update your `notification.Notification` implementations to accept `context.Context` as the first parameter:

```go
// Before (go.laravel.com v0.4.0)
func (n AlertNotification) Messages(notifiable any) (notification.Messages, error)

// After (go.laravel.com v0.5.0)
func (n AlertNotification) Messages(ctx context.Context, notifiable any) (notification.Messages, error)
```

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-microsoft-teams@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-microsoft-teams v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-14

Requires `go.laravel.com` v0.3.0 (when importing `laravelmicrosoftteams`) and Go 1.27.

### Added

- Standard-library-only `microsoftteams` core package with immutable Adaptive Card 1.5 builders (`AdaptiveCard`, `TextBlock`, `Icon`, `Fact`, `FactSet`, `ActionOpenUrl`), validated self-redacting `WebhookURL`, hardened webhook HTTP client (`Client`, `Sender`, `HostAllowlist`, `WithDefaultTeamsHosts`), and 8 fuzz targets.
- `laravelmicrosoftteams` Laravel for Go v0.3.0 adapter (`Package`, `Config`, `Service`, `"microsoftTeams"` `Channel`, `Notifiable`, queue-safe `NamedRoute` and `DefaultRoute`, `FromCard`, and production-guarded testing fake helpers).
- `microsoftteamstest` in-memory recording fake for offline tests.
- Full PHP parity verified against 37 shared PHP 8.5 fixtures from `laravel-notification-channels/microsoft-teams` 2.2.2 (20 covered, 4 diverged, 0 planned).
- Package documentation (`docs/`), landing page (`docs/home.toml`), tested cookbook recipes, and threat model (`design/threat-model.md`).
