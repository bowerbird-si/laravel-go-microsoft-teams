package laravelmicrosoftteams

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"go.laravel.com/config"
)

// Config configures the Laravel for Go equivalent of PHP MicrosoftTeamsServiceProvider.
// [New] applies environment settings before calling the application's configuration callbacks.
type Config struct {
	// DefaultWebhookURL is the optional destination for [DefaultRoute] (TEAMS_WEBHOOK_URL).
	DefaultWebhookURL microsoftteams.WebhookURL

	// Webhooks maps non-secret names to webhook destinations for [NamedRoute].
	Webhooks map[string]microsoftteams.WebhookURL

	// AllowedHosts limits destinations used by Service.Send and Service.SendRaw (TEAMS_ALLOWED_HOSTS).
	AllowedHosts []string

	// Timeout bounds an HTTP request (TEAMS_TIMEOUT, default [microsoftteams.DefaultTimeout]).
	Timeout time.Duration

	// ConnectTimeout bounds dialing and the default TLS handshake (TEAMS_CONNECT_TIMEOUT,
	// default [microsoftteams.DefaultConnectTimeout]).
	ConnectTimeout time.Duration

	// HTTPClient supplies the HTTP client configuration used by the generated sender.
	HTTPClient *http.Client

	// Sender replaces the generated client. A test fake is refused in production.
	Sender microsoftteams.Sender

	// QueueConnection is the default queue connection for this channel.
	QueueConnection string

	// Queue is the default queue name for this channel.
	Queue string

	envErr error
}

// SetDefaultWebhookURL validates and sets the default destination, like configuring
// the webhook used by PHP MicrosoftTeamsChannel. Invalid input prevents registration.
func (c *Config) SetDefaultWebhookURL(raw string) {
	webhook, err := microsoftteams.ParseWebhookURL(raw)
	if err != nil {
		c.envErr = errors.Join(c.envErr, fmt.Errorf("TEAMS_WEBHOOK_URL: %w", err))
		return
	}
	c.DefaultWebhookURL = webhook
}

// SetWebhook validates and stores the destination for a non-secret name such
// as "alerts". Invalid input prevents registration.
func (c *Config) SetWebhook(name, raw string) {
	if !isValidWebhookName(name) {
		c.envErr = errors.Join(c.envErr, errors.New("invalid named webhook identifier"))
		return
	}
	webhook, err := microsoftteams.ParseWebhookURL(raw)
	if err != nil {
		c.envErr = errors.Join(c.envErr, fmt.Errorf("named webhook: %w", err))
		return
	}
	if c.Webhooks == nil {
		c.Webhooks = make(map[string]microsoftteams.WebhookURL)
	}
	c.Webhooks[name] = webhook
}

func (c *Config) readFrom(env *config.Env) {
	if raw, ok := env.Lookup("TEAMS_WEBHOOK_URL"); ok && strings.TrimSpace(raw) != "" {
		c.SetDefaultWebhookURL(raw)
	}
	rawHosts, _ := env.Lookup("TEAMS_ALLOWED_HOSTS")
	if strings.TrimSpace(rawHosts) != "" {
		hosts := strings.Split(rawHosts, ",")
		for i, host := range hosts {
			hosts[i] = strings.TrimSpace(host)
		}
		if _, err := microsoftteams.ParseAllowedHosts(hosts...); err != nil {
			c.envErr = errors.Join(c.envErr, fmt.Errorf("TEAMS_ALLOWED_HOSTS: %w", err))
		} else {
			c.AllowedHosts = hosts
		}
	}
	c.readTimeout(env, "TEAMS_TIMEOUT", &c.Timeout)
	c.readTimeout(env, "TEAMS_CONNECT_TIMEOUT", &c.ConnectTimeout)
}

func (c *Config) readTimeout(env *config.Env, key string, target *time.Duration) {
	raw, _ := env.Lookup(key)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}

	var duration time.Duration
	if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if seconds > 0 && seconds <= math.MaxInt64/int64(time.Second) {
			duration = time.Duration(seconds) * time.Second
		}
	} else {
		duration, _ = time.ParseDuration(raw)
	}
	if duration <= 0 {
		c.envErr = errors.Join(c.envErr, fmt.Errorf("%s must be a positive duration such as 30s or 30", key))
		return
	}
	*target = duration
}

// String returns a configuration summary with webhook URLs redacted.
func (c Config) String() string {
	return fmt.Sprintf("laravelmicrosoftteams.Config{has_default:%t, named_webhooks:%d, timeout:%s, connect_timeout:%s}",
		!c.DefaultWebhookURL.IsZero(), len(c.Webhooks), c.Timeout, c.ConnectTimeout)
}

// GoString returns the redacted summary for Go-syntax formatting.
func (c Config) GoString() string { return c.String() }

// Format writes the redacted summary for every fmt verb.
func (c Config) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(c.String())) }

// LogValue returns the redacted summary for structured logging.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

// MarshalText encodes the redacted summary as text.
func (c Config) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

// MarshalJSON encodes the redacted summary as a JSON string.
func (c Config) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }
