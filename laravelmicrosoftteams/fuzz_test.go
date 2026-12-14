package laravelmicrosoftteams_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
)

func FuzzRouteUnmarshalJSON(f *testing.F) {
	for _, seed := range []string{
		"null", `{"kind":"named","name":"alerts"}`, `{"kind":"default"}`,
		`{"kind":"from_card"}`, `{"kind":"url","webhook":"` + secretURL + `"}`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		var route laravelmicrosoftteams.Route
		if err := route.UnmarshalJSON([]byte(raw)); err != nil {
			if !route.IsZero() {
				t.Fatal("failed decode changed the route")
			}
			return
		}
		if _, ok := route.WebhookURL(); ok {
			t.Fatal("JSON created an explicit webhook route")
		}
		data, err := json.Marshal(route)
		if err != nil {
			t.Fatal(err)
		}
		var roundTrip laravelmicrosoftteams.Route
		if err := json.Unmarshal(data, &roundTrip); err != nil || roundTrip != route {
			t.Fatalf("round-trip failed: %v", err)
		}
	})
}

func FuzzWebhookRoute(f *testing.F) {
	for _, seed := range []string{"", " ", secretURL, secretURL + "#fragment", "http://127.0.0.1/hook"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		route := laravelmicrosoftteams.WebhookRoute(raw)
		if strings.TrimSpace(raw) == "" {
			if !route.IsZero() {
				t.Fatal("blank input must produce a zero route")
			}
			return
		}
		if route.IsZero() {
			t.Fatal("a non-blank input must produce a route")
		}
		parsed, err := microsoftteams.ParseWebhookURL(raw)
		webhook, ok := route.WebhookURL()
		if (err == nil) != ok || !webhook.Equal(parsed) {
			t.Fatal("route did not preserve the URL parser result")
		}
		if data, err := json.Marshal(route); err == nil || len(data) != 0 {
			t.Fatal("webhook route was serialized into JSON")
		}
	})
}
