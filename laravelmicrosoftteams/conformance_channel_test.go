package laravelmicrosoftteams_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
	"go.laravel.com/notification"
)

type channelFixtureRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	JSON    json.RawMessage   `json:"json"`
}

type channelFixtureCase struct {
	ID      string `json:"id"`
	Ability string `json:"ability"`
	Input   struct {
		NotifiableRoute *string         `json:"notifiable_route"`
		CardTo          *string         `json:"card_to"`
		Title           *string         `json:"title"`
		Text            *string         `json:"text"`
		Card            json.RawMessage `json:"card"`
	} `json:"input"`
	Expected struct {
		Outcome struct {
			OK        bool            `json:"ok"`
			Status    int             `json:"status"`
			Body      string          `json:"body"`
			Exception string          `json:"exception"`
			Message   string          `json:"message"`
			Result    json.RawMessage `json:"result"`
		} `json:"outcome"`
		Requests []channelFixtureRequest `json:"requests"`
	} `json:"expected"`
}

func TestConformanceChannelMatchPHP(t *testing.T) {
	data, err := os.ReadFile("../testdata/conformance/channel.json")
	if err != nil {
		t.Fatal(err)
	}
	fixtures := decodeChannelFixture[struct{ Cases []channelFixtureCase }](t, data)
	if len(fixtures.Cases) != 5 {
		t.Fatalf("channel.json has %d cases, want 5", len(fixtures.Cases))
	}

	seen := make(map[string]bool)
	for _, fixture := range fixtures.Cases {
		if seen[fixture.ID] {
			t.Fatalf("duplicate fixture ID %q", fixture.ID)
		}
		seen[fixture.ID] = true
		t.Run(fixture.ID, func(t *testing.T) {
			testConformanceChannel(t, fixture)
		})
	}
}

func testConformanceChannel(t *testing.T, fixture channelFixtureCase) {
	t.Helper()
	outcome := fixture.Expected.Outcome
	var (
		mu       sync.Mutex
		requests []channelFixtureRequest
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if values := r.Header.Values("Content-Type"); len(values) != 1 {
			t.Errorf("request Content-Type values = %q, want exactly one", values)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		mu.Lock()
		requests = append(requests, channelFixtureRequest{
			Method:  r.Method,
			URL:     r.URL.RequestURI(),
			Headers: map[string]string{"content-type": r.Header.Get("Content-Type")},
			JSON:    body,
		})
		mu.Unlock()

		if outcome.Status == 0 {
			t.Error("unexpected HTTP delivery")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(outcome.Status)
		if _, err := io.WriteString(w, outcome.Body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	ctx := appContext(t, nil, laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
		cfg.HTTPClient = server.Client()
		cfg.AllowedHosts = []string{"127.0.0.1"}
	}))
	if service := laravelmicrosoftteams.From(ctx); service == nil {
		t.Fatal("Microsoft Teams service was not registered")
	}

	var to recipient
	if fixture.Input.NotifiableRoute != nil {
		to.route = laravelmicrosoftteams.WebhookRoute(server.URL + channelFixtureURI(t, *fixture.Input.NotifiableRoute))
	}
	var note message
	var wantErr error
	switch fixture.ID {
	case "channel:send:from-notifiable-route", "channel:send:from-card-to",
		"channel:send:card-to-precedence", "channel:error:missing-route-and-card-to":
		if fixture.Input.Title == nil || fixture.Input.Text == nil || len(fixture.Input.Card) != 0 {
			t.Fatal("expected title and text for an Adaptive Card")
		}
		card := microsoftteams.Create().Title(*fixture.Input.Title).
			Content(microsoftteams.NewTextBlock().SetText(*fixture.Input.Text))
		if fixture.Input.CardTo != nil {
			card = card.To(server.URL + channelFixtureURI(t, *fixture.Input.CardTo))
		}
		note.card = &card
		if fixture.ID == "channel:error:missing-route-and-card-to" {
			wantErr = microsoftteams.ErrMissingWebhookURL
			if outcome.Exception != "NotificationChannels\\MicrosoftTeams\\Exceptions\\CouldNotSendNotification" ||
				outcome.Message != "Webhook url is required. Tried to send a teams notification without a webhook url." {
				t.Fatalf("unexpected PHP missing-route outcome: %+v", outcome)
			}
		}
	case "channel:skip:non-card-return":
		if string(fixture.Input.Card) != "null" || fixture.Input.NotifiableRoute == nil ||
			fixture.Input.Title != nil || fixture.Input.Text != nil || fixture.Input.CardTo != nil ||
			string(outcome.Result) != "null" || len(fixture.Expected.Requests) != 0 {
			t.Fatal("expected a null card, a recipient route and no delivery")
		}
		// A notification skips the typed Teams channel by omitting its Adaptive Card.
	default:
		t.Fatalf("unhandled channel case %q", fixture.ID)
	}

	err := notification.Send[any](ctx, note, to)
	if !errors.Is(err, wantErr) || (err == nil) != outcome.OK {
		t.Fatalf("send error = %v, want %v (PHP success = %t)", err, wantErr, outcome.OK)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != len(fixture.Expected.Requests) {
		t.Fatalf("recorded %d requests, want %d", len(requests), len(fixture.Expected.Requests))
	}
	for i, want := range fixture.Expected.Requests {
		got := requests[i]
		wantURI := channelFixtureURI(t, want.URL)
		if got.Method != want.Method || got.URL != wantURI || !reflect.DeepEqual(got.Headers, want.Headers) {
			t.Errorf("request %d = %s %s %v, want %s %s %v", i, got.Method, got.URL, got.Headers, want.Method, wantURI, want.Headers)
		}
		if !reflect.DeepEqual(decodeChannelFixture[any](t, got.JSON), decodeChannelFixture[any](t, want.JSON)) {
			t.Errorf("request JSON = %s, want %s", got.JSON, want.JSON)
		}
	}
}

func decodeChannelFixture[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if !json.Valid(data) {
		t.Fatalf("invalid JSON: %s", data)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func channelFixtureURI(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != "webhook.example.test" || u.User != nil || u.Fragment != "" {
		t.Fatalf("invalid synthetic webhook URL %q", rawURL)
	}
	return u.RequestURI()
}
