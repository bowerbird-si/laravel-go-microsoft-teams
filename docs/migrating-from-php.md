# Migrating from PHP

This page lists each laravel-notification-channels/microsoft-teams call and its Go equivalent, for code moving from PHP.

| PHP | Go |
| --- | --- |

## Differences from PHP

- HTTP errors keep the status code and expose only recognized, safe response descriptions.
- Transport errors use fixed diagnostics to keep webhook credentials out of error messages.
- PHP skips delivery when `toMicrosoftTeams()` returns a non-card value. In Go, omit the Adaptive Card from `notification.Messages.Channels` to skip the typed Teams channel.
