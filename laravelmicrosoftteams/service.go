package laravelmicrosoftteams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/microsoftteamstest"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

var errUnavailable = errors.New("laravelmicrosoftteams: Teams sender is unavailable")

// Service holds the application's concurrency-safe Microsoft Teams sender and
// configured destinations. It corresponds to the PHP MicrosoftTeams client
// resolved from the container.
type Service struct {
	env            config.Environment
	sender         microsoftteams.Sender
	hosts          microsoftteams.HostAllowlist
	defaultWebhook microsoftteams.WebhookURL
	webhooks       map[string]microsoftteams.WebhookURL

	mu   sync.RWMutex
	fake *microsoftteamstest.Fake
}

// From returns the Teams service installed on ctx's Laravel application.
// Like [laravel.ServicesOf], it panics if ctx has no application with [Package].
func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

// Sender returns the active sender, including an installed testing fake.
func (s *Service) Sender() (microsoftteams.Sender, error) {
	if s == nil {
		return nil, errUnavailable
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.fake != nil {
		return s.fake, nil
	}
	if s.sender == nil {
		return nil, errUnavailable
	}
	return s.sender, nil
}

// DefaultWebhookURL returns the configured default destination, if set.
func (s *Service) DefaultWebhookURL() (microsoftteams.WebhookURL, bool) {
	if s == nil {
		return microsoftteams.WebhookURL{}, false
	}
	return s.defaultWebhook, !s.defaultWebhook.IsZero()
}

// WebhookURL returns the configured destination for a [NamedRoute].
func (s *Service) WebhookURL(name string) (microsoftteams.WebhookURL, bool) {
	if s == nil {
		return microsoftteams.WebhookURL{}, false
	}
	webhook := s.webhooks[name]
	return webhook, !webhook.IsZero()
}

// Send posts a card to webhook, like PHP MicrosoftTeams::send().
func (s *Service) Send(ctx context.Context, webhook microsoftteams.WebhookURL, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	if err := card.Validate(); err != nil {
		return nil, err
	}
	sender, err := s.senderForWebhook(webhook)
	if err != nil {
		return nil, err
	}
	return sender.Send(ctx, webhook, card)
}

// SendURL validates rawURL and posts a card, like PHP MicrosoftTeams::send().
func (s *Service) SendURL(ctx context.Context, rawURL string, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	webhook, err := microsoftteams.ParseWebhookURL(rawURL)
	if err != nil {
		return nil, err
	}
	return s.Send(ctx, webhook, card)
}

// SendCard posts a card to its own destination, as in PHP MicrosoftTeamsChannel::send().
func (s *Service) SendCard(ctx context.Context, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	webhook, _ := card.WebhookURL()
	return s.Send(ctx, webhook, card)
}

// SendDefault posts a card to the application's configured default destination.
func (s *Service) SendDefault(ctx context.Context, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	webhook, _ := s.DefaultWebhookURL()
	return s.Send(ctx, webhook, card)
}

// SendNamed posts a card to the configured destination for name.
func (s *Service) SendNamed(ctx context.Context, name string, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	webhook, _ := s.WebhookURL(name)
	return s.Send(ctx, webhook, card)
}

// SendRaw posts a payload map to webhook, like PHP MicrosoftTeams::send().
func (s *Service) SendRaw(ctx context.Context, webhook microsoftteams.WebhookURL, payload map[string]any) (*microsoftteams.SendResult, error) {
	sender, err := s.senderForWebhook(webhook)
	if err != nil {
		return nil, err
	}
	return sender.SendRaw(ctx, webhook, payload)
}

func (s *Service) senderForWebhook(webhook microsoftteams.WebhookURL) (microsoftteams.Sender, error) {
	if webhook.IsZero() {
		return nil, microsoftteams.ErrMissingWebhookURL
	}
	sender, err := s.Sender()
	if err != nil {
		return nil, err
	}
	// Check the selected sender so a concurrent fake change cannot bypass the policy.
	if !isTestFake(sender) && !s.hosts.Allows(webhook) {
		return nil, microsoftteams.ErrDisallowedHost
	}
	return sender, nil
}

// InstallFake makes subsequent sends use an in-memory fake, like PHP Http::fake().
// It is available only in APP_ENV=testing. In-memory fakes bypass the host
// allowlist so tests can use synthetic domains.
func (s *Service) InstallFake() (*microsoftteamstest.Fake, error) {
	if s == nil {
		return nil, errUnavailable
	}
	if s.env != config.Testing {
		return nil, errors.New("laravelmicrosoftteams: a fake can only be installed in APP_ENV=testing")
	}
	fake := microsoftteamstest.New()
	s.mu.Lock()
	s.fake = fake
	s.mu.Unlock()
	return fake, nil
}

// RestoreFake removes the override set by [Service.InstallFake].
func (s *Service) RestoreFake() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.fake = nil
	s.mu.Unlock()
}

// IsFaked reports whether the active sender is a test fake.
func (s *Service) IsFaked() bool {
	sender, _ := s.Sender()
	return isTestFake(sender)
}

// Fake installs an in-memory sender on the test client's app. It panics if
// the app lacks [Package] or is outside APP_ENV=testing.
func Fake(client interface{ Context() context.Context }) *microsoftteamstest.Fake {
	fake, err := From(client.Context()).InstallFake()
	if err != nil {
		panic(err)
	}
	return fake
}

// String returns a service summary with webhook URLs redacted.
func (s *Service) String() string {
	if s == nil {
		return "laravelmicrosoftteams.Service(<nil>)"
	}
	return fmt.Sprintf("laravelmicrosoftteams.Service{has_default:%t, named_webhooks:%d, faked:%t}",
		!s.defaultWebhook.IsZero(), len(s.webhooks), s.IsFaked())
}

// GoString returns the redacted summary for Go-syntax formatting.
func (s *Service) GoString() string { return s.String() }

// Format writes the redacted summary for every fmt verb.
func (s *Service) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(s.String())) }

// LogValue returns the redacted summary for structured logging.
func (s *Service) LogValue() slog.Value { return slog.StringValue(s.String()) }

// MarshalText encodes the redacted summary as text.
func (s *Service) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// MarshalJSON encodes the redacted summary as a JSON string.
func (s *Service) MarshalJSON() ([]byte, error) { return json.Marshal(s.String()) }

// Send posts a card through the context's application, like PHP MicrosoftTeams::send().
func Send(ctx context.Context, webhook microsoftteams.WebhookURL, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	return From(ctx).Send(ctx, webhook, card)
}

// SendCard posts to the card's destination through the context's application.
func SendCard(ctx context.Context, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	return From(ctx).SendCard(ctx, card)
}

// SendDefault posts to the context application's default destination.
func SendDefault(ctx context.Context, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	return From(ctx).SendDefault(ctx, card)
}

// SendNamed posts to the named destination on the context's application.
func SendNamed(ctx context.Context, name string, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	return From(ctx).SendNamed(ctx, name, card)
}

// DefaultWebhookURL returns the context application's default webhook, if set.
func DefaultWebhookURL(ctx context.Context) (microsoftteams.WebhookURL, bool) {
	return From(ctx).DefaultWebhookURL()
}
