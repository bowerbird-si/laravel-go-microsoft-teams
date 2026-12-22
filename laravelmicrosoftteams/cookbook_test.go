package laravelmicrosoftteams_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
)

type releaseAlert struct {
	Version string
	Commit  string
	URL     string
}

func (a releaseAlert) Messages(_ context.Context, _ any) (notification.Messages, error) {
	card := microsoftteams.Create().
		FullWidth().
		Title("Deployment "+a.Version+" complete").
		Content(
			microsoftteams.NewIcon().
				SetName("CheckmarkCircle").
				SetColor("Good").
				SetSize("Medium"),
			microsoftteams.NewTextBlock().
				SetText("Release **"+a.Version+"** is serving production traffic.").
				SetWrap(true),
			microsoftteams.NewFactSet().
				SetSeparator(true).
				SetFacts(
					microsoftteams.NewFact().SetTitle("Version").SetValue(a.Version),
					microsoftteams.NewFact().SetTitle("Commit").SetValue(a.Commit),
				),
		).
		Actions(
			microsoftteams.NewActionOpenUrl().
				SetMode("Primary").
				SetStyle("Positive").
				SetTitle("View Release").
				SetURL(a.URL),
		)

	return notification.Messages{
		Channels: []any{card},
	}, nil
}

type teamDestination struct {
	ChannelKey string
}

func (t teamDestination) MicrosoftTeamsRoute() laravelmicrosoftteams.Route {
	return laravelmicrosoftteams.NamedRoute(t.ChannelKey)
}

type orderPlaced struct {
	OrderID string
}

func (o orderPlaced) Messages(_ context.Context, _ teamDestination) (notification.Messages, error) {
	card := microsoftteams.Create().
		Title("Order " + o.OrderID).
		Content(microsoftteams.NewTextBlock().SetText("New order received."))
	return notification.Messages{Channels: []any{card}}, nil
}

type incidentNotice struct {
	WebhookURL string
	Summary    string
}

func (n incidentNotice) Messages(_ context.Context, _ any) (notification.Messages, error) {
	card := microsoftteams.Create().
		To(n.WebhookURL).
		Title("Incident opened").
		Content(microsoftteams.NewTextBlock().SetText(n.Summary))
	return notification.Messages{Channels: []any{card}}, nil
}

func TestCookbookRecipes(t *testing.T) {
	t.Run("deployment alert card", func(t *testing.T) {
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
			}
			if err := json.Unmarshal(raw, &gotBody); err != nil {
				t.Errorf("unmarshal body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		app, err := laravel.New(laravel.Options{
			Env: config.NewEnv(map[string]string{
				"APP_ENV":           "testing",
				"TEAMS_WEBHOOK_URL": srv.URL + "/workflows/default",
			}),
			Packages: []laravel.Package{laravelmicrosoftteams.New()},
		})
		if err != nil {
			t.Fatalf("laravel.New: %v", err)
		}
		defer app.Close()

		ctx := app.Context(context.Background())
		err = notification.Send(ctx, releaseAlert{
			Version: "v1.4.0",
			Commit:  "abc1234",
			URL:     "https://example.com/releases/v1.4.0",
		}, any(notification.Routes{
			laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.DefaultRoute(),
		}))
		if err != nil {
			t.Fatalf("notification.Send: %v", err)
		}
		if gotBody["type"] != "message" {
			t.Fatalf("unexpected payload type: %v", gotBody["type"])
		}
	})

	t.Run("named webhooks for multiple channels", func(t *testing.T) {
		var gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.WriteHeader(http.StatusAccepted)
		}))
		defer srv.Close()

		app, err := laravel.New(laravel.Options{
			Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}),
			Packages: []laravel.Package{
				laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
					cfg.SetWebhook("sales", srv.URL+"/workflows/sales")
					cfg.SetWebhook("ops", srv.URL+"/workflows/ops")
				}),
			},
		})
		if err != nil {
			t.Fatalf("laravel.New: %v", err)
		}
		defer app.Close()

		ctx := app.Context(context.Background())
		if err := notification.Send(ctx, orderPlaced{OrderID: "ORD-1042"}, teamDestination{ChannelKey: "sales"}); err != nil {
			t.Fatalf("notification.Send: %v", err)
		}
		if gotPath != "/workflows/sales" {
			t.Fatalf("got path %q, want /workflows/sales", gotPath)
		}
	})

	t.Run("on-demand card.To with FromCard", func(t *testing.T) {
		var gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		app, err := laravel.New(laravel.Options{
			Env:      config.NewEnv(map[string]string{"APP_ENV": "testing"}),
			Packages: []laravel.Package{laravelmicrosoftteams.New()},
		})
		if err != nil {
			t.Fatalf("laravel.New: %v", err)
		}
		defer app.Close()

		ctx := app.Context(context.Background())
		err = notification.Send(ctx, incidentNotice{
			WebhookURL: srv.URL + "/workflows/incident",
			Summary:    "Queue depth exceeded threshold.",
		}, any(notification.Routes{
			laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.FromCard(),
		}))
		if err != nil {
			t.Fatalf("notification.Send: %v", err)
		}
		if gotPath != "/workflows/incident" {
			t.Fatalf("got path %q, want /workflows/incident", gotPath)
		}
	})

	t.Run("restrict outbound webhooks to default Teams hosts", func(t *testing.T) {
		client, err := microsoftteams.NewClient(
			microsoftteams.WithDefaultTeamsHosts(),
			microsoftteams.WithTimeout(15*time.Second),
		)
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}

		_, err = client.SendURL(t.Context(), "https://untrusted.example.test/hook", microsoftteams.Create().Title("Test"))
		if !errors.Is(err, microsoftteams.ErrDisallowedHost) {
			t.Fatalf("got err %v, want ErrDisallowedHost", err)
		}
	})
}
