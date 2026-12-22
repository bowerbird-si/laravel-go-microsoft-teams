# Microsoft Teams threat model

This package sends Adaptive Cards to Microsoft Teams Incoming Webhooks and Power Automate Workflows. The
webhook path and query may contain bearer credentials. Anyone with the full URL may be able to post
messages or trigger the associated workflow.

## Trust boundaries and assets

| Asset | Who may see it |
| --- | --- |
| Full webhook URL | The application, the intended peer, and any caller-supplied sender or transport. Access in Go requires an explicit call to `WebhookURL.ExposeURL()`. |
| Card and raw payload | The application, the intended peer, and the test fake when installed. |
| Peer response | The client reads untrusted headers and bodies. Successful response bodies are returned to the caller as untrusted bytes. |

Webhook destinations come from application configuration or notification routing. Card text and action
links may come from application users. Proxy variables and custom HTTP clients can affect routing.

## Controls

- URL parsing requires HTTPS or cleartext HTTP on numeric loopback. It rejects userinfo, fragments,
  malformed authorities, IPv6 zones, control characters, backslashes, and traversal segments.
- `WithAllowedHosts` restricts destinations to configured hosts or DNS suffixes at label boundaries.
  `WithDefaultTeamsHosts` supplies Microsoft suffixes. The Laravel service checks the URL before calling its sender, including a custom `Config.Sender`. In-memory test fakes bypass the host check. Non-blank `TEAMS_ALLOWED_HOSTS` values with empty or invalid entries fail registration.
- The default transport requires TLS 1.2 or newer and bypasses ambient proxies for cleartext loopback.
  The default transport sets `DisableKeepAlives: true` to prevent the HTTP/1.1 idle reader from logging unsolicited peer bytes. The client rejects every 3xx response, including 304, before following any redirect.
- The URL type redacts the path and query in formatting, logging and serialization. Card JSON encoding rejects explicit card destinations and destination validation errors. Both `AdaptiveCard.MarshalJSON()` and `AdaptiveCard.UnmarshalJSON()` enforce `MaxCardJSONBytes` (1 MiB) and 32 nested objects or arrays, and decoding requires objects for body and action entries.
- The Laravel adapter refuses to JSON-serialize raw webhook routes created with `WebhookRoute` or
  `Webhook`. Use `NamedRoute` or `DefaultRoute` for queued notifications so the worker resolves the
  webhook from its configuration. Named routes use 1–64 ASCII letters, digits, dots, underscores or hyphens, with no consecutive dots. Queued route JSON is limited to 1024 bytes. Set card-level webhook destinations only for synchronous delivery.
- The Laravel adapter rejects configured test fakes in `APP_ENV=production`. Installing a runtime
  fake through the service requires `APP_ENV=testing`.
- The client bounds response reads to one byte beyond 1 MiB. HTTP error descriptions pass through a
  fixed allowlist of canonical phrases and credential overlap checks. Transport errors expose fixed diagnostics and keep only cancellation or deadline sentinels. Retry-After delays are capped at 24 hours. Duplicate Retry-After headers suppress the delay.
- The fake makes no network calls. It keeps defensive snapshots of cards and payloads and exposes
  recorded webhook destinations through the same redacting URL type.

## Residual risks and application responsibilities

- Source webhook URLs from trusted configuration. HTTPS accepts arbitrary hosts by default. The
  optional allowlist matches the validated URL hostname. It does not constrain the DNS result or proxy.
  Use network egress controls when destinations, DNS answers, or proxies may be adversarial.
- A custom sender receives the validated destination. A custom transport receives the full request, can change its destination, and controls TLS and proxy behavior. Treat both as trusted code and keep request URLs out of their diagnostics.
- The sender preserves card text and action URLs supplied by the caller. Validate user-controlled links
  and text for the audience. Keep credentials out of card content and raw payloads.
- Treat successful response bodies as untrusted. A peer can return arbitrary content, including a
  webhook credential it received. Keep those bytes out of application logs.
