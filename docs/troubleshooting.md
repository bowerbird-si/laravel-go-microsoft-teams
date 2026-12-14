# Troubleshooting

Diagnose and resolve common validation, routing, HTTP delivery, and testing errors in `laravel-go-microsoft-teams`.

## `microsoftteams: missing webhook URL` (`ErrMissingWebhookURL`)

**Symptom:** `card.Validate()`, `Client.Send`, or `notification.Send` returns an error matching `errors.Is(err, microsoftteams.ErrMissingWebhookURL)`.

**Cause:** Neither the card (`card.To(...)`) nor the recipient route provided a webhook URL, or a `NamedRoute` / `DefaultRoute` referenced a webhook key that is not configured.

**Fix:** Set `TEAMS_WEBHOOK_URL` (for `DefaultRoute`), register the key with `cfg.SetWebhook(name, url)` (for `NamedRoute`), return a `WebhookRoute` from `Notifiable.MicrosoftTeamsRoute()`, or call `card.To(url)` on the card.

## `microsoftteams: invalid webhook URL` (`ErrInvalidWebhookURL`)

**Symptom:** `ParseWebhookURL`, `card.To`, or application boot fails with `errors.Is(err, microsoftteams.ErrInvalidWebhookURL)`.

**Cause:** The URL uses plain `http://` on a non-loopback host (including `http://localhost`), omits `://`, contains userinfo (`user:pass@`), contains a `#fragment`, whitespace, control characters, backslashes, or `.`/`..` path segments.

**Fix:** Use a full `https://` Microsoft Teams or Power Automate webhook URL. For local `httptest.NewServer` mocks, use the server's numeric loopback URL (`http://127.0.0.1:<port>/...` or `http://[::1]:<port>/...`).

## `microsoftteams: disallowed webhook host` (`ErrDisallowedHost`)

**Symptom:** `Client.Send` returns `errors.Is(err, microsoftteams.ErrDisallowedHost)` before making an HTTP request.

**Cause:** The client was configured with `WithAllowedHosts`, `WithDefaultTeamsHosts`, or `TEAMS_ALLOWED_HOSTS`, and the webhook URL's hostname does not match any allowed host or domain suffix.

**Fix:** Verify the webhook domain (for example `*.webhook.office.com`, `*.logic.azure.com`, or `*.api.powerplatform.com`) and include it in `TEAMS_ALLOWED_HOSTS` or `WithAllowedHosts`.

## `Microsoft Teams responded with an error` (`*HTTPError` / `ErrHTTPError`)

**Symptom:** Delivery fails with `*microsoftteams.HTTPError` (`errors.Is(err, microsoftteams.ErrHTTPError)`), often with `error description withheld`.

**Cause:** Teams or the Power Automate trigger rejected the request with a 4xx or 5xx status (for example `400` malformed card, `401`/`404` revoked webhook, `429` rate limit). Unrecognized response bodies are replaced with `WithheldDescription` so peer text cannot echo credentials.

**Fix:** Inspect `httpErr.StatusCode` (and `httpErr.RetryAfter` when `httpErr.HasRetryAfter` is true). For `400`, verify the Adaptive Card 1.5 JSON structure. For `401`/`404`, rotate the webhook URL in Teams.

## `unexpected redirect rejected` (`*CommunicationError`)

**Symptom:** Delivery fails with `errors.Is(err, microsoftteams.ErrCommunication)` and message `unexpected redirect rejected`.

**Cause:** The webhook endpoint returned a `3xx` redirect. The client never follows redirects so webhook URLs and card bodies cannot be forwarded to another host.

**Fix:** Update the configured webhook URL to the final canonical `https://` endpoint.

## `raw webhook URL routes cannot be JSON-serialized`

**Symptom:** Dispatching a queued notification fails when marshaling `laravelmicrosoftteams.Route`.

**Cause:** The recipient returned `WebhookRoute(url)` or `Webhook(u)`. Raw webhook URLs are bearer credentials and are refused during JSON serialization so they cannot land in queue storage.

**Fix:** Register the destination in `laravelmicrosoftteams.New(...)` via `cfg.SetWebhook("ops", url)` or `TEAMS_WEBHOOK_URL` and return `laravelmicrosoftteams.NamedRoute("ops")` or `laravelmicrosoftteams.DefaultRoute()`.

## `testing fake can only be installed in APP_ENV=testing`

**Symptom:** `InstallFake()` returns an error or `Fake(client)` panics.

**Cause:** The application environment is not `testing`, or a `*microsoftteamstest.Fake` was supplied in `APP_ENV=production`.

**Fix:** Set `APP_ENV=testing` in test environment options (`config.NewEnv(map[string]string{"APP_ENV": "testing"})`).
