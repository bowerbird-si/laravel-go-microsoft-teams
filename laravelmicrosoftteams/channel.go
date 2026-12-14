package laravelmicrosoftteams

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"go.laravel.com/notification"
)

// ChannelName matches the name registered by PHP MicrosoftTeamsServiceProvider.
const ChannelName = "microsoftTeams"

// Notifiable supplies the recipient's fallback destination, like PHP
// routeNotificationFor('microsoftTeams', $notification).
type Notifiable interface {
	MicrosoftTeamsRoute() Route
}

type routeKind uint8

const (
	routeZero routeKind = iota
	routeURL
	routeNamed
	routeDefault
	routeFromCard
	routeInvalid
)

// Route is a comparable destination for [Channel]. Use [NamedRoute] or
// [DefaultRoute] for queued delivery so workers resolve the URL from app config.
type Route struct {
	kind    routeKind
	webhook microsoftteams.WebhookURL
	name    string
}

// WebhookRoute validates a URL for synchronous delivery. A blank string returns
// the zero route. Invalid input is discarded and delivery reports an invalid URL.
func WebhookRoute(rawURL string) Route {
	if strings.TrimSpace(rawURL) == "" {
		return Route{}
	}
	webhook, err := microsoftteams.ParseWebhookURL(rawURL)
	if err != nil {
		return Route{kind: routeInvalid}
	}
	return Webhook(webhook)
}

// Webhook routes synchronous delivery to a validated URL. A zero URL returns
// the zero route.
func Webhook(u microsoftteams.WebhookURL) Route {
	if u.IsZero() {
		return Route{}
	}
	return Route{kind: routeURL, webhook: u}
}

// NamedRoute resolves a non-secret name such as "alerts" from [Config.Webhooks].
// A blank name returns the zero route. Other names must be 1–64 ASCII letters,
// digits, dots, underscores or hyphens, with no consecutive dots.
func NamedRoute(name string) Route {
	if strings.TrimSpace(name) == "" {
		return Route{}
	}
	if !isValidWebhookName(name) {
		return Route{kind: routeInvalid}
	}
	return Route{kind: routeNamed, name: name}
}

func isValidWebhookName(name string) bool {
	if len(name) == 0 || len(name) > 64 || strings.Contains(name, "..") {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// DefaultRoute resolves the destination from [Config.DefaultWebhookURL].
func DefaultRoute() Route { return Route{kind: routeDefault} }

// FromCard uses the destination set by AdaptiveCard.To, as in PHP
// MicrosoftTeamsChannel::send(). For on-demand synchronous delivery, pass
// notification.Routes{laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.FromCard()}.
func FromCard() Route { return Route{kind: routeFromCard} }

// IsZero reports whether the route is unset.
func (r Route) IsZero() bool { return r.kind == routeZero }

// WebhookURL returns the validated destination carried by an explicit URL route.
func (r Route) WebhookURL() (microsoftteams.WebhookURL, bool) {
	return r.webhook, r.kind == routeURL
}

// Name returns the configured destination name carried by a named route.
func (r Route) Name() (string, bool) { return r.name, r.kind == routeNamed }

// String describes the route with webhook URLs redacted.
func (r Route) String() string {
	switch r.kind {
	case routeURL:
		return "microsoftTeams:<redacted>"
	case routeInvalid:
		return "microsoftTeams:<invalid>"
	case routeNamed:
		return "microsoftTeams:<named>"
	case routeDefault:
		return "microsoftTeams:<default>"
	case routeFromCard:
		return "microsoftTeams:<from-card>"
	default:
		return "microsoftTeams:<unset>"
	}
}

// GoString returns the redacted summary for Go-syntax formatting.
func (r Route) GoString() string { return r.String() }

// Format writes the redacted route summary for every fmt verb.
func (r Route) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(r.String())) }

// LogValue returns the redacted summary for structured logging.
func (r Route) LogValue() slog.Value { return slog.StringValue(r.String()) }

// MarshalText encodes the redacted summary as text.
func (r Route) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

type storedRoute struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// MarshalJSON encodes routes for Laravel queues. Explicit and invalid webhook
// URL routes are refused. Queue with [NamedRoute] or [DefaultRoute] instead.
func (r Route) MarshalJSON() ([]byte, error) {
	switch r.kind {
	case routeZero:
		return []byte("null"), nil
	case routeNamed:
		return json.Marshal(storedRoute{Kind: "named", Name: r.name})
	case routeDefault:
		return json.Marshal(storedRoute{Kind: "default"})
	case routeFromCard:
		return json.Marshal(storedRoute{Kind: "from_card"})
	default:
		return nil, errors.New("laravelmicrosoftteams: explicit webhook URL and invalid routes cannot be JSON-serialized into queue payloads; use NamedRoute or DefaultRoute")
	}
}

// UnmarshalJSON restores a route from Laravel queue JSON.
func (r *Route) UnmarshalJSON(data []byte) error {
	if len(data) > 1024 {
		return errors.New("laravelmicrosoftteams: queued route JSON exceeds size limit")
	}
	var stored *storedRoute
	if err := json.Unmarshal(data, &stored, json.RejectUnknownMembers(true)); err != nil {
		return errors.New("laravelmicrosoftteams: invalid queued route JSON")
	}
	if stored == nil {
		*r = Route{}
		return nil
	}
	switch stored.Kind {
	case "named":
		if isValidWebhookName(stored.Name) {
			*r = NamedRoute(stored.Name)
			return nil
		}
	case "default":
		if stored.Name == "" {
			*r = DefaultRoute()
			return nil
		}
	case "from_card":
		if stored.Name == "" {
			*r = FromCard()
			return nil
		}
	}
	return errors.New("laravelmicrosoftteams: invalid queued route kind or name")
}

// Channel delivers Microsoft Teams Adaptive Cards, like PHP MicrosoftTeamsChannel.
var Channel = notification.NewChannel[any, Route, microsoftteams.AdaptiveCard](ChannelName, routeForMicrosoftTeams, sendToMicrosoftTeams)

func routeForMicrosoftTeams(notifiable any) Route {
	if n, ok := notifiable.(Notifiable); ok {
		if route := n.MicrosoftTeamsRoute(); !route.IsZero() {
			return route
		}
	}
	return FromCard()
}

func sendToMicrosoftTeams(ctx context.Context, route Route, card microsoftteams.AdaptiveCard) error {
	if err := card.Validate(); err != nil {
		return err
	}
	svc := From(ctx)
	if svc == nil {
		return errUnavailable
	}

	webhook, explicit := card.WebhookURL()
	if !explicit {
		switch route.kind {
		case routeURL:
			webhook = route.webhook
		case routeNamed:
			webhook, _ = svc.WebhookURL(route.name)
		case routeDefault:
			webhook, _ = svc.DefaultWebhookURL()
		case routeInvalid:
			return microsoftteams.ErrInvalidWebhookURL
		}
	}
	if webhook.IsZero() {
		return microsoftteams.ErrMissingWebhookURL
	}
	_, err := svc.Send(ctx, webhook, card)
	return err
}
