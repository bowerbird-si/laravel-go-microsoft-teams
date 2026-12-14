package laravelmicrosoftteams

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Package installs the Microsoft Teams service and notification channel, like
// PHP MicrosoftTeamsServiceProvider. Each registration builds fresh app state.
type Package struct {
	configure []func(cfg *Config)
}

// New creates a Laravel package that reads TEAMS_* settings and applies configure.
//
//	laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
//		cfg.Queue = "notifications"
//	})
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register installs [Service] and [Channel], like PHP
// MicrosoftTeamsServiceProvider::register().
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laravelmicrosoftteams: package is nil")
	}

	cfg := Config{
		Webhooks:       make(map[string]microsoftteams.WebhookURL),
		Timeout:        microsoftteams.DefaultTimeout,
		ConnectTimeout: microsoftteams.DefaultConnectTimeout,
	}
	cfg.readFrom(app.Env())
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg)
		}
	}

	env := app.Config().App.Env
	sender, err := buildSender(cfg, env)
	if err != nil {
		return fmt.Errorf("laravelmicrosoftteams: %w", err)
	}

	ch := Channel
	if cfg.QueueConnection != "" {
		ch = ch.OnConnection(cfg.QueueConnection)
	}
	if cfg.Queue != "" {
		ch = ch.OnQueue(cfg.Queue)
	}
	svc := &Service{
		env:            env,
		sender:         sender,
		defaultWebhook: cfg.DefaultWebhookURL,
		webhooks:       maps.Clone(cfg.Webhooks),
	}
	app.Services(svc)
	app.NotificationChannels(ch)
	return nil
}

func buildSender(cfg Config, env config.Environment) (microsoftteams.Sender, error) {
	switch {
	case cfg.envErr != nil:
		return nil, cfg.envErr
	case cfg.Timeout <= 0:
		return nil, errors.New("TEAMS_TIMEOUT must be above zero")
	case cfg.ConnectTimeout <= 0:
		return nil, errors.New("TEAMS_CONNECT_TIMEOUT must be above zero")
	case env == config.Production && isTestFake(cfg.Sender):
		return nil, errors.New("a Microsoft Teams testing fake cannot be installed in production")
	}

	opts := []microsoftteams.ClientOption{
		microsoftteams.WithTimeout(cfg.Timeout),
		microsoftteams.WithConnectTimeout(cfg.ConnectTimeout),
	}
	if cfg.HTTPClient != nil {
		opts = append(opts, microsoftteams.WithHTTPClient(cfg.HTTPClient))
	}
	if len(cfg.AllowedHosts) > 0 {
		opts = append(opts, microsoftteams.WithAllowedHosts(cfg.AllowedHosts...))
	}

	// Run the core's allowlist validation even with a custom sender.
	if cfg.Sender == nil || len(cfg.AllowedHosts) > 0 {
		client, err := microsoftteams.NewClient(opts...)
		if err != nil {
			return nil, fmt.Errorf("TEAMS_ALLOWED_HOSTS: %w", err)
		}
		if cfg.Sender == nil {
			return client, nil
		}
	}
	return cfg.Sender, nil
}

func isTestFake(sender microsoftteams.Sender) bool {
	marker, ok := sender.(interface{ IsMicrosoftTeamsTestFake() bool })
	return ok && marker.IsMicrosoftTeamsTestFake()
}
