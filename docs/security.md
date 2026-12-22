# Security

Understand how `laravel-go-microsoft-teams` protects Microsoft Teams webhook credentials, restricts outbound requests, and handles untrusted peer responses.

A Microsoft Teams Incoming Webhook or Power Automate Workflows URL acts as a bearer credential: anyone with the full path and query string (including `sig=...`) can post to the channel. For the full threat analysis, see the [threat model](../design/threat-model.md). To report a vulnerability, see the [security policy](../SECURITY.md).

## Controls enforced by this package

- **Webhook URL validation:** `ParseWebhookURL` requires `https://` for remote hosts and permits `http://` strictly on numeric loopback IP literals (`127.0.0.0/8` or `::1` without an IPv6 zone) for local tests. It rejects `http://localhost`, userinfo, fragments, whitespace, control characters, backslashes, and raw or percent-encoded `.`/`..` path segments without echoing the input in errors.
- **Credential redaction:** `WebhookURL` prints only `WebhookURL(scheme://host[:port]/[redacted])` across `String`, `GoString`, `Format`, `LogValue`, `MarshalText`, and `MarshalJSON`. Obtaining the full URL requires an explicit call to `WebhookURL.ExposeURL()`. `AdaptiveCard`, `Config`, `Service`, and `Route` apply the same redaction.
- **Queue payload protection:** `AdaptiveCard.MarshalJSON()` rejects explicit card destinations and destination validation errors. `Route.MarshalJSON()` rejects explicit webhook routes. Queue using `NamedRoute` or `DefaultRoute` so workers resolve the destination from configuration. Names must be 1–64 ASCII letters, digits, dots, underscores or hyphens and cannot contain `..`. Route JSON is limited to 1024 bytes, and both `AdaptiveCard.MarshalJSON()` and `AdaptiveCard.UnmarshalJSON()` enforce `MaxCardJSONBytes` (1 MiB) and 32 nested objects or arrays.
- **Optional host allowlists:** `WithDefaultTeamsHosts()`, `WithAllowedHosts(...)`, and `TEAMS_ALLOWED_HOSTS` restrict outbound POST requests to configured hostnames or DNS suffixes at label boundaries before dialing. Laravel service sends enforce these rules with a custom `Config.Sender` as well. In-memory test fakes bypass the allowlist.
- **Redirect rejection and TLS defaults:** The HTTP client disables redirects (`http.ErrUseLastResponse`) and fails on any `3xx` response, even when you pass a custom `*http.Client`. The default transport enforces TLS 1.2+, bypasses ambient proxy variables on cleartext loopback endpoints, and uses `DisableKeepAlives: true` to prevent the HTTP/1.1 idle reader from logging unsolicited peer bytes.
- **Bounded reads and sanitized errors:** Response reads are capped at `MaxResponseBytes` (1 MiB, returning `ErrResponseTooLarge` on oversized 2xx replies). `*HTTPError` preserves only an allowlist of safe phrases (`WithheldDescription` otherwise) and suppresses any overlap with webhook path segments or query values. `*CommunicationError` emits fixed transport diagnostics. `Retry-After` delays are capped at 24 hours and suppressed when the response contains duplicate headers.
- **Production fake guard:** `Package.Register` refuses `*microsoftteamstest.Fake` in `APP_ENV=production`, and `Service.InstallFake` runs only in `APP_ENV=testing`.

## Application responsibilities

- **Source webhook URLs from trusted configuration:** Do not pass unvalidated user input as a webhook URL. Enable `WithDefaultTeamsHosts()` or `TEAMS_ALLOWED_HOSTS` alongside network egress rules when destinations or DNS resolution may be adversarial.
- **Validate card content and action links:** The card builder preserves caller-supplied markdown text and `ActionOpenUrl` links. Validate user-controlled `ActionOpenUrl` URLs (for example restricting them to `https://`) before placing them on cards.
- **Treat `SendResult.Body` as untrusted:** A peer can return arbitrary bytes on a `2xx` response. Do not log `SendResult.Body` without sanitization.
- **Audit custom transports:** Any custom `http.RoundTripper` passed through `WithHTTPClient` receives the full request URL and controls TLS and proxy routing. Treat custom transports and custom senders as trusted code. Use `RedactWebhookURL` for trusted diagnostic formatting and fixed diagnostics such as `SanitizePeerMessage` or `SanitizeTransportMessage` for peer text.
