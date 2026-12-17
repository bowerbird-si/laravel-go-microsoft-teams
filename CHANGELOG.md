# Changelog

All notable changes to this project will be documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). This project follows the package kit's
versioning rules: while the version is `0.x`, a minor release may break, a patch will not.

## [Unreleased]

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
