package microsoftteams

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// DefaultTimeout bounds each webhook HTTP request, including the response read.
	DefaultTimeout = 30 * time.Second
	// DefaultConnectTimeout bounds dialing and the default transport's TLS handshake.
	DefaultConnectTimeout = 10 * time.Second
	// MaxResponseBytes is the largest accepted webhook response body.
	MaxResponseBytes = 1 << 20
)

// Sender is the transport interface for PHP MicrosoftTeams::send().
type Sender interface {
	// Send posts the wire payload of an Adaptive Card.
	Send(ctx context.Context, webhookURL WebhookURL, card AdaptiveCard) (*SendResult, error)
	// SendRaw posts a payload map, as PHP MicrosoftTeams::send() does.
	SendRaw(ctx context.Context, webhookURL WebhookURL, payload map[string]any) (*SendResult, error)
}

// SendResult holds the successful HTTP response, corresponding to the PSR
// response returned by PHP MicrosoftTeams::send().
type SendResult struct {
	// StatusCode is the HTTP success status.
	StatusCode int
	// Body contains the bounded, untrusted peer response.
	Body []byte
}

// Client sends webhook notifications, like PHP MicrosoftTeams.
type Client struct {
	state *clientState
}

type clientState struct {
	https    *http.Client
	loopback *http.Client
	hosts    HostAllowlist
}

// ClientOption configures [NewClient].
type ClientOption func(*clientOptions) error

type clientOptions struct {
	httpClient     *http.Client
	timeout        time.Duration
	connectTimeout time.Duration
	hosts          HostAllowlist
}

type hostRule struct {
	host           string
	ip             bool
	subdomainsOnly bool
}

// NewClient constructs a webhook sender, like PHP MicrosoftTeams::__construct().
func NewClient(opts ...ClientOption) (*Client, error) {
	options := clientOptions{connectTimeout: DefaultConnectTimeout}
	for _, opt := range opts {
		if opt != nil {
			if err := opt(&options); err != nil {
				return nil, err
			}
		}
	}
	return &Client{state: &clientState{
		https:    buildHTTPClient(options, false),
		loopback: buildHTTPClient(options, true),
		hosts:    options.hosts,
	}}, nil
}

// WithHTTPClient supplies a custom client. NewClient copies its configuration
// and disables redirects. Custom transports receive the secret request URL.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(o *clientOptions) error {
		o.httpClient = client
		return nil
	}
}

// WithTimeout sets the overall request timeout, overriding the custom client's
// timeout when supplied.
func WithTimeout(timeout time.Duration) ClientOption {
	return func(o *clientOptions) error {
		if timeout <= 0 {
			return &WebhookURLError{reason: "request timeout must be positive"}
		}
		o.timeout = timeout
		return nil
	}
}

// WithConnectTimeout sets the dial and TLS handshake timeout on the default transport.
func WithConnectTimeout(timeout time.Duration) ClientOption {
	return func(o *clientOptions) error {
		if timeout <= 0 {
			return &WebhookURLError{reason: "connect timeout must be positive"}
		}
		o.connectTimeout = timeout
		return nil
	}
}

// WithAllowedHosts sets the allowed destinations. A DNS name permits itself and
// its subdomains. A leading dot or "*." permits only subdomains. IPs match
// exactly. An empty list accepts any validated destination.
func WithAllowedHosts(hosts ...string) ClientOption {
	patterns := append([]string(nil), hosts...)
	return func(o *clientOptions) error {
		var err error
		o.hosts, err = ParseAllowedHosts(patterns...)
		return err
	}
}

// HostAllowlist matches validated webhook destinations against host rules.
// Its zero value allows any validated destination.
type HostAllowlist struct {
	rules []hostRule
}

// ParseAllowedHosts validates host patterns with the same syntax as [WithAllowedHosts].
func ParseAllowedHosts(patterns ...string) (HostAllowlist, error) {
	rules := make([]hostRule, 0, len(patterns))
	for _, pattern := range patterns {
		subdomainsOnly := strings.HasPrefix(pattern, ".") || strings.HasPrefix(pattern, "*.")
		host := pattern
		if strings.HasPrefix(pattern, "*.") {
			host = strings.TrimPrefix(pattern, "*.")
		} else {
			host = strings.TrimPrefix(pattern, ".")
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		if ip, ok := parseIP(host); ok && ip.Zone() == "" && !subdomainsOnly {
			rules = append(rules, hostRule{host: ip.String(), ip: true})
		} else if validHostname(host) && !strings.HasSuffix(host, ".") {
			if _, ok := parseIP(host); ok {
				return HostAllowlist{}, &WebhookURLError{reason: "invalid allowed host"}
			}
			rules = append(rules, hostRule{host: host, subdomainsOnly: subdomainsOnly})
		} else {
			return HostAllowlist{}, &WebhookURLError{reason: "invalid allowed host"}
		}
	}
	return HostAllowlist{rules: rules}, nil
}

// WithDefaultTeamsHosts allows Microsoft Teams and Power Automate webhook domains.
func WithDefaultTeamsHosts() ClientOption {
	return WithAllowedHosts(
		"webhook.office.com", "outlook.office.com", "logic.azure.com",
		"api.powerplatform.com", "webhook.office365.us", "logic.azure.us",
	)
}

func buildHTTPClient(opts clientOptions, loopback bool) *http.Client {
	var client http.Client
	if opts.httpClient != nil {
		client = *opts.httpClient
	}
	if opts.timeout > 0 {
		client.Timeout = opts.timeout
	} else if client.Timeout <= 0 {
		client.Timeout = DefaultTimeout
	}
	if client.Transport == nil {
		transport := &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   opts.connectTimeout,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			DisableKeepAlives:     true, // Prevent the HTTP/1.1 idle reader from logging peer bytes.
			TLSHandshakeTimeout:   opts.connectTimeout,
			ExpectContinueTimeout: time.Second,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		}
		if !loopback {
			transport.Proxy = http.ProxyFromEnvironment
		}
		client.Transport = transport
	} else if transport, ok := client.Transport.(*http.Transport); ok && loopback {
		clone := transport.Clone()
		clone.Proxy = nil
		client.Transport = clone
	}
	client.Transport = withoutRedirectLocation{transport: client.Transport}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

// net/http parses Location before calling CheckRedirect. Strip the header so
// even a malformed redirect reaches the same status handling.
type withoutRedirectLocation struct {
	transport http.RoundTripper
}

func (t withoutRedirectLocation) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := t.transport.RoundTrip(req)
	if err == nil && response != nil && response.StatusCode >= 300 && response.StatusCode < 400 &&
		response.Header.Get("Location") != "" {
		cloned := *response
		cloned.Header = response.Header.Clone()
		cloned.Header.Del("Location")
		response = &cloned
	}
	return response, err
}

// Send delivers an Adaptive Card to the given webhook, like PHP MicrosoftTeams::send().
func (c *Client) Send(ctx context.Context, webhookURL WebhookURL, card AdaptiveCard) (*SendResult, error) {
	if err := card.Validate(); err != nil {
		return nil, err
	}
	return c.SendRaw(ctx, webhookURL, card.ToPayload())
}

// SendURL validates a raw URL and sends an Adaptive Card, like PHP MicrosoftTeams::send().
func (c *Client) SendURL(ctx context.Context, rawURL string, card AdaptiveCard) (*SendResult, error) {
	webhookURL, err := ParseWebhookURL(rawURL)
	if err != nil {
		return nil, err
	}
	return c.Send(ctx, webhookURL, card)
}

// SendCard sends to the destination set by AdaptiveCard.To, like PHP MicrosoftTeamsChannel::send().
func (c *Client) SendCard(ctx context.Context, card AdaptiveCard) (*SendResult, error) {
	webhookURL, _ := card.WebhookURL()
	return c.Send(ctx, webhookURL, card)
}

// SendRawURL validates a raw URL and posts a payload, like PHP MicrosoftTeams::send().
func (c *Client) SendRawURL(ctx context.Context, rawURL string, payload map[string]any) (*SendResult, error) {
	webhookURL, err := ParseWebhookURL(rawURL)
	if err != nil {
		return nil, err
	}
	return c.SendRaw(ctx, webhookURL, payload)
}

// SendRaw posts a JSON payload, like PHP MicrosoftTeams::send().
func (c *Client) SendRaw(ctx context.Context, webhookURL WebhookURL, payload map[string]any) (*SendResult, error) {
	if webhookURL.IsZero() {
		return nil, &ValidationError{cause: ErrMissingWebhookURL}
	}
	if c == nil || c.state == nil {
		return nil, transportError(nil, webhookURL)
	}
	if !c.state.hosts.Allows(webhookURL) {
		return nil, &ValidationError{cause: ErrDisallowedHost}
	}
	if payload == nil {
		return nil, &ValidationError{cause: ErrInvalidCard}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, &ValidationError{cause: ErrInvalidCard}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL.ExposeURL(), bytes.NewReader(data))
	if err != nil {
		return nil, transportError(err, webhookURL)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := c.state.https
	if webhookURL.IsLoopbackHTTP() {
		client = c.state.loopback
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, transportError(err, webhookURL)
	}
	defer resp.Body.Close()

	status := resp.StatusCode
	if status >= 300 && status < 400 {
		return nil, &CommunicationError{Message: "unexpected redirect rejected"}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if status >= 400 && status < 600 {
		description := WithheldDescription
		if err == nil && len(body) <= MaxResponseBytes {
			description = SanitizePeerMessage(peerMessage(body), webhookURL)
		}
		var delay time.Duration
		var ok bool
		if values := resp.Header.Values("Retry-After"); len(values) == 1 {
			delay, ok = retryAfter(values[0], time.Now())
		}
		return nil, &HTTPError{StatusCode: status, Description: description, RetryAfter: delay, HasRetryAfter: ok}
	}
	if status < 200 || status >= 300 {
		return nil, &CommunicationError{Message: "unexpected HTTP status"}
	}
	if len(body) > MaxResponseBytes {
		return nil, ErrResponseTooLarge
	}
	if err != nil {
		return nil, transportError(err, webhookURL)
	}
	return &SendResult{StatusCode: status, Body: body}, nil
}

// Allows reports whether the validated webhook destination matches the configured rules.
func (a HostAllowlist) Allows(webhook WebhookURL) bool {
	if webhook.IsZero() {
		return false
	}
	if len(a.rules) == 0 {
		return true
	}
	host := webhook.Host()
	ip, numeric := parseIP(host)
	if numeric {
		host = ip.String()
	} else {
		host = strings.ToLower(strings.TrimSuffix(host, "."))
	}
	for _, rule := range a.rules {
		if rule.ip == numeric && !rule.subdomainsOnly && host == rule.host {
			return true
		}
		if !rule.ip && !numeric && strings.HasSuffix(host, "."+rule.host) {
			return true
		}
	}
	return false
}

func peerMessage(body []byte) string {
	var response struct {
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &response) == nil {
		if response.Message != "" {
			return response.Message
		}
		return response.Error.Message
	}
	return strings.Trim(string(body), " ")
}

func transportError(err error, webhook WebhookURL) error {
	message := "HTTP transport error"
	var cause error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		message, cause = "request timed out", context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		message, cause = "request canceled", context.Canceled
	case errors.Is(err, syscall.ECONNREFUSED):
		message = "connection refused"
	}
	return &CommunicationError{Message: SanitizeTransportMessage(message, webhook), cause: cause}
}

const maxRetryAfter = 24 * time.Hour

func retryAfter(raw string, now time.Time) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if !strings.ContainsFunc(raw, func(r rune) bool { return r < '0' || r > '9' }) {
		digits := strings.TrimLeft(raw, "0")
		if len(digits) > 5 {
			return maxRetryAfter, true
		}
		seconds, _ := strconv.Atoi(digits)
		return min(time.Duration(seconds)*time.Second, maxRetryAfter), true
	}
	date, err := http.ParseTime(raw)
	if err != nil {
		return 0, false
	}
	return min(max(date.Sub(now), 0), maxRetryAfter), true
}

// String returns a summary of the client without its transport configuration.
func (Client) String() string { return "microsoftteams.Client" }

// GoString returns the safe client summary for Go-syntax formatting.
func (c Client) GoString() string { return c.String() }

// Format writes the safe client summary for every fmt verb.
func (c Client) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(c.String())) }

// LogValue returns the safe client summary for structured logging.
func (c Client) LogValue() slog.Value { return slog.StringValue(c.String()) }
