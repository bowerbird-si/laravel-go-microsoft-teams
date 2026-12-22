package laravelmicrosoftteams_test

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/microsoftteamstest"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
)

const webhookSecret = "synthetic-webhook-path"
const querySecret = "synthetic-query-value"
const secretURL = "https://webhook.example.test/" + webhookSecret + "?sig=" + querySecret

type recipient struct {
	route laravelmicrosoftteams.Route
}

func (r recipient) MicrosoftTeamsRoute() laravelmicrosoftteams.Route { return r.route }

type message struct {
	card *microsoftteams.AdaptiveCard
}

func (m message) Messages(_ context.Context, _ any) (notification.Messages, error) {
	if m.card != nil {
		return notification.Messages{Channels: []any{*m.card}}, nil
	}
	return notification.Messages{}, nil
}

func newApp(env map[string]string, pkg laravel.Package) (*laravel.App, error) {
	settings := map[string]string{
		"APP_ENV":          "testing",
		"APP_KEY":          "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"QUEUE_CONNECTION": "sync",
	}
	maps.Copy(settings, env)
	return laravel.New(laravel.Options{
		Env:      config.NewEnv(settings),
		Packages: []laravel.Package{pkg},
	})
}

func appContext(t *testing.T, env map[string]string, pkg laravel.Package) context.Context {
	t.Helper()
	app, err := newApp(env, pkg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app.Context(t.Context())
}

func parsedWebhook(t *testing.T, raw string) microsoftteams.WebhookURL {
	t.Helper()
	u, err := microsoftteams.ParseWebhookURL(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestChannelDelivery(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type        string
			Attachments []json.RawMessage
		}
		err := json.NewDecoder(r.Body).Decode(&payload)
		if r.Method != http.MethodPost || err != nil || payload.Type != "message" || len(payload.Attachments) != 1 {
			t.Errorf("unexpected webhook request: method=%s type=%s attachments=%d err=%v",
				r.Method, payload.Type, len(payload.Attachments), err)
		}
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	ctx := appContext(t, map[string]string{
		"TEAMS_WEBHOOK_URL":   server.URL + "/default",
		"TEAMS_ALLOWED_HOSTS": " 127.0.0.1 ",
	}, laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
		cfg.SetWebhook("alerts", server.URL+"/named")
		cfg.SetWebhook("b", server.URL+"/b")
		cfg.HTTPClient = server.Client()
		cfg.QueueConnection = "sync"
		cfg.Queue = "notifications"
	}))
	raw := laravelmicrosoftteams.WebhookRoute(server.URL + "/raw")
	typed := laravelmicrosoftteams.Webhook(parsedWebhook(t, server.URL+"/typed"))
	named := laravelmicrosoftteams.NamedRoute("alerts")
	def := laravelmicrosoftteams.DefaultRoute()
	invalid := laravelmicrosoftteams.WebhookRoute("http://non-loopback.test/" + webhookSecret)
	fromCard := microsoftteams.Create().Title("Alert").To(server.URL + "/card")
	card := microsoftteams.Create().Title("Alert")
	badCard := card.To("http://non-loopback.test/" + webhookSecret)

	for _, tt := range []struct {
		name      string
		to        any
		card      *microsoftteams.AdaptiveCard
		queue     bool
		wantPath  string
		wantError error
	}{
		{name: "raw route", to: recipient{raw}, card: &card, wantPath: "/raw"},
		{name: "validated route", to: recipient{typed}, card: &card, wantPath: "/typed"},
		{name: "named route", to: recipient{named}, card: &card, wantPath: "/named"},
		{name: "default route", to: recipient{def}, card: &card, wantPath: "/default"},
		{name: "card without route interface", to: struct{}{}, card: &fromCard, wantPath: "/card"},
		{name: "card with zero route", to: recipient{}, card: &fromCard, wantPath: "/card"},
		{name: "card wins over route", to: recipient{raw}, card: &fromCard, wantPath: "/card"},
		{name: "card wins over invalid route", to: recipient{invalid}, card: &fromCard, wantPath: "/card"},
		{name: "invalid card wins over route", to: recipient{raw}, card: &badCard, wantError: microsoftteams.ErrInvalidWebhookURL},
		{name: "invalid route", to: recipient{invalid}, card: &card, wantError: microsoftteams.ErrInvalidWebhookURL},
		{name: "missing destinations", to: recipient{}, card: &card, wantError: microsoftteams.ErrMissingWebhookURL},
		{name: "unknown name", to: recipient{laravelmicrosoftteams.NamedRoute("unconfigured")}, card: &card, wantError: microsoftteams.ErrMissingWebhookURL},
		{name: "no Teams message", to: recipient{raw}},
		{name: "on demand from card", to: notification.Routes{laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.FromCard()}, card: &fromCard, wantPath: "/card"},
		{name: "on demand named", to: notification.Routes{laravelmicrosoftteams.ChannelName: named}, card: &card, wantPath: "/named"},
		{name: "queued named", to: recipient{named}, card: &card, queue: true, wantPath: "/named"},
		{name: "queued default", to: recipient{def}, card: &card, queue: true, wantPath: "/default"},
		{name: "allowlist", to: recipient{raw}, card: ptr(card.To(secretURL)), wantError: microsoftteams.ErrDisallowedHost},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mu.Lock()
			requests = nil
			mu.Unlock()

			send := notification.Send[any]
			if tt.queue {
				send = notification.Queue[any]
			}
			err := send(ctx, message{card: tt.card}, tt.to)
			if !errors.Is(err, tt.wantError) {
				t.Fatalf("delivery error = %v, want %v", err, tt.wantError)
			}
			var want []string
			if tt.wantPath != "" {
				want = []string{tt.wantPath}
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(requests, want) {
				t.Errorf("requests = %v, want %v", requests, want)
			}
		})
	}

	t.Run("card destination wins synchronously and rejects queuing", func(t *testing.T) {
		mu.Lock()
		requests = nil
		mu.Unlock()

		addressed := card.To(server.URL + "/a?sig=" + querySecret)
		to := recipient{laravelmicrosoftteams.NamedRoute("b")}
		msg := message{card: &addressed}
		if err := notification.Send(ctx, msg, any(to)); err != nil {
			t.Fatal(err)
		}
		if data, err := json.Marshal(addressed); len(data) != 0 || !errors.Is(err, microsoftteams.ErrInvalidCard) {
			t.Fatalf("card JSON did not reject explicit destination: %v", err)
		}
		err := notification.Queue(ctx, msg, any(to))
		if err == nil || !strings.Contains(err.Error(), "explicit webhook destinations") {
			t.Fatalf("notification.Queue error = %v", err)
		}
		assertRedacted(t, err.Error())
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(requests, []string{"/a"}) {
			t.Errorf("requests = %v, want only synchronous delivery to /a", requests)
		}
	})

	t.Run("queued raw route rejected", func(t *testing.T) {
		mu.Lock()
		requests = nil
		mu.Unlock()
		url := server.URL + "/" + webhookSecret + "?sig=" + querySecret
		err := notification.Queue(ctx, message{card: &card}, any(recipient{laravelmicrosoftteams.WebhookRoute(url)}))
		if err == nil || !strings.Contains(err.Error(), "use NamedRoute or DefaultRoute") {
			t.Fatalf("notification.Queue error = %v", err)
		}
		assertRedacted(t, err.Error())
		mu.Lock()
		defer mu.Unlock()
		if len(requests) != 0 {
			t.Errorf("unexpected requests: %v", requests)
		}
	})
}

func TestChannelQueueDefaults(t *testing.T) {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":          "local",
			"APP_KEY":          "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"QUEUE_CONNECTION": "sync",
		}),
		Packages: []laravel.Package{laravelmicrosoftteams.New(func(c *laravelmicrosoftteams.Config) {
			c.QueueConnection = "teams"
			c.Queue = "teams-alerts"
		})},
		QueueConnections: map[string]queue.Connection{"teams": {Driver: queue.SyncDriver}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	ctx := app.Context(t.Context())
	recorder := &queuetest.Fake{}
	if !queue.From(ctx).Fake(recorder) {
		t.Fatal("queue recorder was already installed")
	}
	card := microsoftteams.Create()
	to := recipient{laravelmicrosoftteams.NamedRoute("alerts")}
	if err := notification.Queue(ctx, message{card: &card}, any(to)); err != nil {
		t.Fatal(err)
	}
	jobs := recorder.Pushed[any]()
	if len(jobs) != 1 {
		t.Fatalf("queued %d jobs, want 1", len(jobs))
	}
	if jobs[0].Connection != "teams" || jobs[0].Queue != "teams-alerts" {
		t.Errorf("job connection = %q, queue = %q", jobs[0].Connection, jobs[0].Queue)
	}
}

func ptr[T any](v T) *T { return &v }

func TestRouteJSON(t *testing.T) {
	for _, route := range []laravelmicrosoftteams.Route{
		laravelmicrosoftteams.NamedRoute("alerts"),
		laravelmicrosoftteams.DefaultRoute(),
		laravelmicrosoftteams.FromCard(),
		{},
	} {
		t.Run(route.String(), func(t *testing.T) {
			data, err := json.Marshal(route)
			if err != nil {
				t.Fatal(err)
			}
			var got laravelmicrosoftteams.Route
			if err := jsonv2.Unmarshal(data, &got); err != nil || got != route {
				t.Fatalf("decode = %v, %v, want %v", got, err, route)
			}
		})
	}

	valid := parsedWebhook(t, secretURL)
	route := laravelmicrosoftteams.Webhook(valid)
	if got, ok := route.WebhookURL(); !ok || !got.Equal(valid) {
		t.Errorf("explicit destination = %v, %t", got, ok)
	}
	if name, ok := laravelmicrosoftteams.NamedRoute("alerts").Name(); !ok || name != "alerts" {
		t.Errorf("named destination = %q, %t", name, ok)
	}
	for _, route := range []laravelmicrosoftteams.Route{
		laravelmicrosoftteams.WebhookRoute(" "),
		laravelmicrosoftteams.Webhook(microsoftteams.WebhookURL{}),
		laravelmicrosoftteams.NamedRoute(" "),
	} {
		if !route.IsZero() {
			t.Errorf("expected zero route, got %v", route)
		}
	}
	for _, input := range []string{
		`{"kind":"` + querySecret + `"}`,
		`{"kind":"named","name":" "}`,
		`{"kind":"default","webhook":"` + secretURL + `"}`,
		`{"kind":"named","kind":"default","name":"alerts"}`,
		`{"kind":"from_card","name":"alerts"}`,
	} {
		got := laravelmicrosoftteams.DefaultRoute()
		err := json.Unmarshal([]byte(input), &got)
		if err == nil || got != laravelmicrosoftteams.DefaultRoute() {
			t.Fatalf("invalid JSON changed the route: %v, %v", got, err)
		}
		assertRedacted(t, err.Error())
	}
}

func TestNamedRouteRejectsInvalidIdentifiers(t *testing.T) {
	const urlName = "https://webhook.example.test/secret?sig=abc"
	for _, name := range []string{
		urlName, secretURL, "x..y", "x/y", "x?sig=abc", "x y", " x ", "x\n", "á", strings.Repeat("x", 65),
	} {
		route := laravelmicrosoftteams.NamedRoute(name)
		if stored, ok := route.Name(); ok || stored != "" || route.IsZero() {
			t.Fatal("invalid named route retained an identifier")
		}
		if data, err := json.Marshal(route); err == nil || len(data) != 0 || strings.Contains(err.Error(), name) {
			t.Fatal("invalid named route could be serialized or exposed")
		}
		raw, err := json.Marshal(map[string]string{"kind": "named", "name": name})
		if err != nil {
			t.Fatal(err)
		}
		if err := route.UnmarshalJSON(raw); err == nil || strings.Contains(err.Error(), name) {
			t.Fatal("invalid name was accepted or exposed by the decoder")
		}
	}
	raw := []byte(`{"kind":"named","name":"alerts"}` + strings.Repeat(" ", 1024))
	var route laravelmicrosoftteams.Route
	if err := route.UnmarshalJSON(raw); err == nil {
		t.Fatal("oversized queued route accepted")
	}
}

func TestConfigEnvironment(t *testing.T) {
	ctx := appContext(t, map[string]string{
		"TEAMS_WEBHOOK_URL":     secretURL,
		"TEAMS_TIMEOUT":         "35",
		"TEAMS_CONNECT_TIMEOUT": "1.5s",
		"TEAMS_ALLOWED_HOSTS":   " *.example.test, 127.0.0.1 ",
	}, laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
		if cfg.Timeout != 35*time.Second || cfg.ConnectTimeout != 1500*time.Millisecond {
			t.Errorf("timeouts = %v, %v", cfg.Timeout, cfg.ConnectTimeout)
		}
		if !slices.Equal(cfg.AllowedHosts, []string{"*.example.test", "127.0.0.1"}) {
			t.Errorf("allowed hosts = %v", cfg.AllowedHosts)
		}
	}))
	u, ok := laravelmicrosoftteams.DefaultWebhookURL(ctx)
	if !ok || !u.Equal(parsedWebhook(t, secretURL)) {
		t.Errorf("default webhook = %v, %t", u, ok)
	}
}

func TestRegistrationRejectsInvalidConfig(t *testing.T) {
	for _, tt := range []struct {
		name      string
		env       map[string]string
		configure func(*laravelmicrosoftteams.Config)
		want      string
	}{
		{name: "invalid URL", env: map[string]string{"TEAMS_WEBHOOK_URL": secretURL + "#fragment"}, want: "TEAMS_WEBHOOK_URL"},
		{name: "invalid timeout", env: map[string]string{"TEAMS_TIMEOUT": querySecret}, want: "TEAMS_TIMEOUT"},
		{name: "overflowing timeout", env: map[string]string{"TEAMS_TIMEOUT": "9223372036854775807"}, want: "TEAMS_TIMEOUT"},
		{name: "negative duration", env: map[string]string{"TEAMS_CONNECT_TIMEOUT": "-1s"}, want: "TEAMS_CONNECT_TIMEOUT"},
		{name: "timeout override", configure: func(c *laravelmicrosoftteams.Config) { c.Timeout = 0 }, want: "TEAMS_TIMEOUT"},
		{name: "connect timeout override", configure: func(c *laravelmicrosoftteams.Config) { c.ConnectTimeout = -time.Second }, want: "TEAMS_CONNECT_TIMEOUT"},
		{name: "blank-comma hosts", env: map[string]string{"TEAMS_ALLOWED_HOSTS": ", ,"}, want: "TEAMS_ALLOWED_HOSTS"},
		{name: "trailing comma host", env: map[string]string{"TEAMS_ALLOWED_HOSTS": "webhook.office.com,"}, want: "TEAMS_ALLOWED_HOSTS"},
		{name: "URL-shaped name", configure: func(c *laravelmicrosoftteams.Config) { c.SetWebhook(secretURL, secretURL) }, want: "invalid named webhook identifier"},
		{name: "URL-shaped map key", configure: func(c *laravelmicrosoftteams.Config) {
			c.Webhooks[secretURL] = parsedWebhook(t, secretURL)
		}, want: "invalid named webhook identifier"},
		{name: "invalid host", env: map[string]string{"TEAMS_ALLOWED_HOSTS": secretURL}, want: "TEAMS_ALLOWED_HOSTS"},
		{name: "invalid host with custom sender", env: map[string]string{"TEAMS_ALLOWED_HOSTS": secretURL}, configure: func(c *laravelmicrosoftteams.Config) {
			c.Sender = microsoftteamstest.New()
		}, want: "TEAMS_ALLOWED_HOSTS"},
		{name: "invalid default setter", configure: func(c *laravelmicrosoftteams.Config) { c.SetDefaultWebhookURL(secretURL + "#fragment") }, want: "TEAMS_WEBHOOK_URL"},
		{name: "missing name", configure: func(c *laravelmicrosoftteams.Config) { c.SetWebhook(" ", secretURL) }, want: "invalid named webhook identifier"},
		{name: "invalid named URL", configure: func(c *laravelmicrosoftteams.Config) { c.SetWebhook("alerts", secretURL+"#fragment") }, want: "named webhook"},
		{name: "configured fake in production", env: map[string]string{"APP_ENV": "production"}, configure: func(c *laravelmicrosoftteams.Config) {
			c.Sender = microsoftteamstest.New()
		}, want: "fake cannot be installed in production"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newApp(tt.env, laravelmicrosoftteams.New(tt.configure))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("registration error = %v, want %q", err, tt.want)
			}
			assertRedacted(t, err.Error())
		})
	}
	var pkg *laravelmicrosoftteams.Package
	if err := pkg.Register(nil); err == nil {
		t.Fatal("nil package registered successfully")
	}
}

func TestServiceEnforcesAllowlistForCustomSender(t *testing.T) {
	recorder := microsoftteamstest.New()
	// Embed only the Sender methods to represent a custom sender without the fake marker.
	custom := struct{ microsoftteams.Sender }{recorder}
	ctx := appContext(t, nil, laravelmicrosoftteams.New(func(c *laravelmicrosoftteams.Config) {
		c.Sender = custom
		c.AllowedHosts = []string{"webhook.office.com"}
	}))
	svc := laravelmicrosoftteams.From(ctx)
	outside := parsedWebhook(t, secretURL)
	inside := parsedWebhook(t, "https://tenant.webhook.office.com/test")
	card := microsoftteams.Create()
	for _, send := range []func(microsoftteams.WebhookURL) error{
		func(u microsoftteams.WebhookURL) error { _, err := svc.Send(ctx, u, card); return err },
		func(u microsoftteams.WebhookURL) error { _, err := svc.SendRaw(ctx, u, card.ToPayload()); return err },
	} {
		if err := send(outside); !errors.Is(err, microsoftteams.ErrDisallowedHost) {
			t.Fatalf("custom sender rejected host with %v, want ErrDisallowedHost", err)
		}
		if err := send(inside); err != nil {
			t.Fatal(err)
		}
		fake, err := svc.InstallFake()
		if err != nil {
			t.Fatal(err)
		}
		if err := send(outside); err != nil {
			t.Fatalf("test fake did not accept synthetic host: %v", err)
		}
		fake.AssertSentCount(t, 1)
		svc.RestoreFake()
	}
	recorder.AssertSentCount(t, 2)
}

type testClient struct{ ctx context.Context }

func (c testClient) Context() context.Context { return c.ctx }

func TestServiceSendsAndRestoresFake(t *testing.T) {
	ctx := appContext(t, nil, laravelmicrosoftteams.New(func(c *laravelmicrosoftteams.Config) {
		if c.Timeout != microsoftteams.DefaultTimeout || c.ConnectTimeout != microsoftteams.DefaultConnectTimeout {
			t.Errorf("unexpected default timeouts: %v, %v", c.Timeout, c.ConnectTimeout)
		}
		c.SetDefaultWebhookURL(secretURL)
		c.SetWebhook("alerts", secretURL)
	}))
	svc := laravelmicrosoftteams.From(ctx)
	original, err := svc.Sender()
	if _, ok := original.(*microsoftteams.Client); err != nil || !ok || svc.IsFaked() {
		t.Fatalf("initial sender = %T, err = %v, faked = %t", original, err, svc.IsFaked())
	}
	fake, err := svc.InstallFake()
	if err != nil || !svc.IsFaked() {
		t.Fatalf("install fake: %v", err)
	}

	card := microsoftteams.Create().To(secretURL)
	u := parsedWebhook(t, secretURL)
	for _, send := range []func() (*microsoftteams.SendResult, error){
		func() (*microsoftteams.SendResult, error) { return laravelmicrosoftteams.Send(ctx, u, card) },
		func() (*microsoftteams.SendResult, error) { return laravelmicrosoftteams.SendCard(ctx, card) },
		func() (*microsoftteams.SendResult, error) { return laravelmicrosoftteams.SendDefault(ctx, card) },
		func() (*microsoftteams.SendResult, error) {
			return laravelmicrosoftteams.SendNamed(ctx, "alerts", card)
		},
		func() (*microsoftteams.SendResult, error) { return svc.SendURL(ctx, secretURL, card) },
		func() (*microsoftteams.SendResult, error) { return svc.SendRaw(ctx, u, card.ToPayload()) },
	} {
		result, err := send()
		if err != nil || result.StatusCode != http.StatusOK {
			t.Fatalf("send: result = %v, err = %v", result, err)
		}
	}
	fake.AssertSentCount(t, 6)
	for _, delivery := range fake.Sent() {
		if !delivery.WebhookURL.Equal(u) {
			t.Errorf("unexpected webhook: %v", delivery.WebhookURL)
		}
	}

	if other := laravelmicrosoftteams.Fake(testClient{ctx}); other == fake || !svc.IsFaked() {
		t.Fatal("Fake did not install a fresh fake")
	}
	svc.RestoreFake()
	if got, err := svc.Sender(); err != nil || got != original || svc.IsFaked() {
		t.Fatalf("restored sender = %T, err = %v, faked = %t", got, err, svc.IsFaked())
	}
}

func TestServiceRegistrationIsIsolated(t *testing.T) {
	first := parsedWebhook(t, secretURL)
	second := parsedWebhook(t, "https://webhook.example.test/other")
	webhooks := map[string]microsoftteams.WebhookURL{"alerts": first}
	pkg := laravelmicrosoftteams.New(func(c *laravelmicrosoftteams.Config) { c.Webhooks = webhooks })
	left := laravelmicrosoftteams.From(appContext(t, nil, pkg))
	webhooks["alerts"] = second
	right := laravelmicrosoftteams.From(appContext(t, nil, pkg))
	if got, ok := left.WebhookURL("alerts"); !ok || !got.Equal(first) {
		t.Errorf("first app's destination changed: %v, %t", got, ok)
	}
	if got, ok := right.WebhookURL("alerts"); !ok || !got.Equal(second) {
		t.Errorf("second app's destination = %v, %t", got, ok)
	}
	if _, err := left.InstallFake(); err != nil || right.IsFaked() {
		t.Fatalf("fake install affected another app: %v, faked = %t", err, right.IsFaked())
	}

	production := appContext(t, map[string]string{"APP_ENV": "production"}, laravelmicrosoftteams.New())
	if _, err := laravelmicrosoftteams.From(production).InstallFake(); err == nil {
		t.Fatal("runtime fake installation succeeded in production")
	}
	if err := notification.Send(production, message{card: ptr(microsoftteams.Create())}, any(recipient{laravelmicrosoftteams.DefaultRoute()})); !errors.Is(err, microsoftteams.ErrMissingWebhookURL) {
		t.Fatalf("unset default route returned %v", err)
	}
}

func TestRedaction(t *testing.T) {
	var cfg laravelmicrosoftteams.Config
	cfg.SetDefaultWebhookURL(secretURL)
	cfg.SetWebhook("alerts", "https://webhook.example.test/another-private-path")
	ctx := appContext(t, nil, laravelmicrosoftteams.New(func(c *laravelmicrosoftteams.Config) {
		c.DefaultWebhookURL, c.Webhooks = cfg.DefaultWebhookURL, cfg.Webhooks
	}))

	for _, tt := range []struct {
		value        encoding.TextMarshaler
		rejectedJSON bool
	}{
		{value: cfg},
		{value: laravelmicrosoftteams.From(ctx)},
		{value: laravelmicrosoftteams.WebhookRoute(secretURL), rejectedJSON: true},
		{value: laravelmicrosoftteams.WebhookRoute(secretURL + "#fragment"), rejectedJSON: true},
	} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
			assertRedacted(t, fmt.Sprintf(verb, tt.value))
		}
		var logs bytes.Buffer
		slog.New(slog.NewJSONHandler(&logs, nil)).Info("redaction", "value", tt.value)
		assertRedacted(t, logs.String())

		data, err := tt.value.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		assertRedacted(t, string(data))

		for _, marshal := range []func(any) ([]byte, error){
			json.Marshal,
			func(v any) ([]byte, error) { return jsonv2.Marshal(v) },
		} {
			data, err := marshal(tt.value)
			if tt.rejectedJSON {
				if err == nil || !strings.Contains(err.Error(), "use NamedRoute or DefaultRoute") || len(data) != 0 {
					t.Fatalf("URL route serialization: data=%q, err=%v", data, err)
				}
				assertRedacted(t, err.Error())
			} else if err != nil {
				t.Fatal(err)
			}
			assertRedacted(t, string(data))
		}
	}
}

func assertRedacted(t *testing.T, output string) {
	t.Helper()
	for _, secret := range []string{webhookSecret, querySecret, "another-private-path"} {
		if strings.Contains(output, secret) {
			t.Fatal("output contains a webhook credential")
		}
	}
}
