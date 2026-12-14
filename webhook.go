package microsoftteams

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// WebhookURL holds the validated destination used by PHP MicrosoftTeamsAdaptiveCard::to().
type WebhookURL struct {
	state *webhookState
}

type webhookState struct {
	parsed *url.URL
	raw    string
}

// ParseWebhookURL validates the webhook URL accepted by PHP MicrosoftTeams::send().
func ParseWebhookURL(raw string) (WebhookURL, error) {
	if strings.TrimSpace(raw) == "" {
		return WebhookURL{}, &ValidationError{cause: ErrMissingWebhookURL}
	}
	if strings.ContainsAny(raw, "#\\") || strings.ContainsFunc(raw, unicode.IsSpace) || hasControl(raw) {
		return WebhookURL{}, &WebhookURLError{reason: "forbidden URL characters"}
	}
	if _, _, ok := strings.Cut(raw, "://"); !ok {
		return WebhookURL{}, &WebhookURLError{reason: "missing scheme separator"}
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return WebhookURL{}, &WebhookURLError{reason: "invalid authority or URL encoding"}
	}
	hostname := u.Hostname()
	ip, isIP := parseIP(hostname)
	bracketed := strings.HasPrefix(u.Host, "[")
	if strings.Contains(hostname, "%") ||
		(bracketed && (!isIP || !ip.Is6())) ||
		(!bracketed && strings.Count(u.Host, ":") > 1) ||
		(!isIP && !validHostname(hostname)) {
		return WebhookURL{}, &WebhookURLError{reason: "invalid host"}
	}
	if port := u.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return WebhookURL{}, &WebhookURLError{reason: "invalid port"}
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return WebhookURL{}, &WebhookURLError{reason: "empty port"}
	}

	if u.Scheme != "https" && !(u.Scheme == "http" && isIP && ip.IsLoopback() && !ip.Is4In6()) {
		return WebhookURL{}, &WebhookURLError{reason: "HTTPS or numeric loopback HTTP required"}
	}
	// url.Parse decodes path escapes before this check, including escaped slashes.
	if strings.ContainsRune(u.Path, '\\') || hasControl(u.Path) {
		return WebhookURL{}, &WebhookURLError{reason: "forbidden path characters"}
	}
	for segment := range strings.SplitSeq(u.Path, "/") {
		if segment == "." || segment == ".." {
			return WebhookURL{}, &WebhookURLError{reason: "dot path segments are forbidden"}
		}
	}
	query, err := url.QueryUnescape(u.RawQuery)
	if err != nil || hasControl(query) || strings.ContainsRune(query, '\\') {
		return WebhookURL{}, &WebhookURLError{reason: "invalid query"}
	}
	return WebhookURL{state: &webhookState{parsed: u, raw: raw}}, nil
}

func parseIP(host string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(host)
	return ip, err == nil
}

func validHostname(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

// ExposeURL returns the full secret URL, as PHP MicrosoftTeamsAdaptiveCard::getWebhookUrl() does.
func (u WebhookURL) ExposeURL() string {
	if u.IsZero() {
		return ""
	}
	return u.state.raw
}

// SafeSummary returns the scheme and authority, without the path or query.
func (u WebhookURL) SafeSummary() string {
	if u.IsZero() {
		return "<empty>"
	}
	return u.state.parsed.Scheme + "://" + u.state.parsed.Host
}

// Scheme returns the validated URL's scheme.
func (u WebhookURL) Scheme() string {
	if u.IsZero() {
		return ""
	}
	return u.state.parsed.Scheme
}

// Host returns the hostname or IP address, without a port or IPv6 brackets.
func (u WebhookURL) Host() string {
	if u.IsZero() {
		return ""
	}
	return u.state.parsed.Hostname()
}

// IsZero reports whether the value lacks a webhook URL.
func (u WebhookURL) IsZero() bool { return u.state == nil }

// IsLoopbackHTTP reports whether the URL uses cleartext HTTP on numeric loopback.
func (u WebhookURL) IsLoopbackHTTP() bool { return u.Scheme() == "http" }

// Equal compares the original URL strings in constant time for equal lengths.
func (u WebhookURL) Equal(other WebhookURL) bool {
	return subtle.ConstantTimeCompare([]byte(u.ExposeURL()), []byte(other.ExposeURL())) == 1
}

// String returns the redacted webhook URL.
func (u WebhookURL) String() string {
	if u.IsZero() {
		return "WebhookURL(<empty>)"
	}
	return "WebhookURL(" + u.SafeSummary() + "/" + Redacted + ")"
}

// GoString returns the redacted webhook URL for Go-syntax formatting.
func (u WebhookURL) GoString() string { return u.String() }

// Format writes the redacted webhook URL for every fmt verb.
func (u WebhookURL) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(u.String())) }

// LogValue returns the redacted webhook URL for structured logging.
func (u WebhookURL) LogValue() slog.Value { return slog.StringValue(u.String()) }

// MarshalText encodes the redacted webhook URL as text.
func (u WebhookURL) MarshalText() ([]byte, error) { return []byte(u.String()), nil }

// MarshalJSON encodes the redacted webhook URL as a JSON string.
func (u WebhookURL) MarshalJSON() ([]byte, error) { return json.Marshal(u.String()) }

// Redacted replaces secret URL material in display strings.
const Redacted = "[redacted]"

// WithheldDescription replaces unrecognized or unsafe peer messages.
const WithheldDescription = "error description withheld"

const withheldTransport = "transport error (details withheld)"

const maxRedactionDecodeRounds = 5

// RedactWebhookURL provides best-effort credential redaction for trusted
// diagnostic formatting. Use [SanitizePeerMessage] or [SanitizeTransportMessage]
// to extract fixed diagnostics from untrusted peer text.
func RedactWebhookURL(text string, webhook WebhookURL) string {
	if webhook.IsZero() {
		return text
	}
	result := strings.ReplaceAll(text, webhook.ExposeURL(), Redacted)
	current := result
	for range maxRedactionDecodeRounds {
		if webhook.overlaps(current, false) {
			return Redacted
		}
		decoded, err := url.QueryUnescape(current)
		if err != nil {
			return Redacted
		}
		if decoded == current {
			return result
		}
		current = decoded
	}
	return Redacted
}

func (u WebhookURL) overlaps(text string, checkFragments bool) bool {
	if u.IsZero() || text == "" {
		return false
	}

	text = strings.ToLower(text)
	overlaps := func(part string) bool {
		part = strings.ToLower(part)
		return part != "" && (strings.Contains(text, part) ||
			checkFragments && strings.Contains(part, text))
	}
	if overlaps(u.state.raw) || overlaps(u.state.parsed.RawQuery) {
		return true
	}

	overlapsValue := func(value string, unescape func(string) (string, error)) bool {
		for range maxRedactionDecodeRounds + 1 {
			if overlaps(value) || overlapsCredentialFragment(text, value) {
				return true
			}
			decoded, err := unescape(value)
			if err != nil || decoded == value {
				break
			}
			value = decoded
		}
		return false
	}
	for _, path := range []string{u.state.parsed.EscapedPath(), u.state.parsed.Path} {
		for part := range strings.SplitSeq(path, "/") {
			if overlapsValue(part, url.PathUnescape) {
				return true
			}
		}
	}
	// Inspect values individually, including query strings containing a
	// semicolon that url.ParseQuery would discard.
	for field := range strings.SplitSeq(u.state.parsed.RawQuery, "&") {
		_, value, ok := strings.Cut(field, "=")
		if !ok {
			value = field
		}
		if overlapsValue(value, url.QueryUnescape) {
			return true
		}
	}
	return false
}

func overlapsCredentialFragment(text, value string) bool {
	value = strings.ToLower(value)
	for _, token := range strings.FieldsFunc(value, func(r rune) bool {
		return strings.ContainsRune("-_./=+:", r)
	}) {
		if len(token) >= 6 && strings.Contains(text, token) {
			return true
		}
	}
	const window = 8
	for i := 0; i+window <= len(value); i++ {
		if strings.Contains(text, value[i:i+window]) {
			return true
		}
	}
	return false
}

// SanitizePeerMessage returns a recognized Teams or HTTP error phrase, or
// [WithheldDescription] if it could contain untrusted or credential text.
func SanitizePeerMessage(raw string, webhook WebhookURL) string {
	if raw == "" || len(raw) > 256 || hasControl(raw) || webhook.overlaps(raw, true) {
		return WithheldDescription
	}
	for status := 400; status < 600; status++ {
		if phrase := http.StatusText(status); phrase != "" && strings.EqualFold(raw, phrase) && !webhook.overlaps(phrase, true) {
			return phrase
		}
	}
	for _, phrase := range [...]string{
		"Invalid webhook URL", "Invalid payload", "Invalid request", "Webhook not found",
		"Summary or Text is required.", "Bad payload received by generic incoming webhook.",
		"Microsoft Teams endpoint returned HTTP error 429",
	} {
		if strings.EqualFold(raw, phrase) && !webhook.overlaps(phrase, true) {
			return phrase
		}
	}
	return WithheldDescription
}

// SanitizeTransportMessage preserves only fixed transport diagnostics that
// do not overlap with the webhook credential.
func SanitizeTransportMessage(raw string, webhook WebhookURL) string {
	if webhook.overlaps(raw, true) {
		return withheldTransport
	}
	switch raw {
	case "request canceled", "request timed out", "connection refused",
		"unexpected redirect rejected", "unexpected HTTP status", "HTTP transport error":
		return raw
	default:
		return withheldTransport
	}
}
