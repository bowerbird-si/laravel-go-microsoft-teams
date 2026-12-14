package microsoftteams_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
)

type clientFixtureInput struct {
	URL     string         `json:"url"`
	Payload map[string]any `json:"payload"`
}

type clientFixtureResponse struct {
	Status         int    `json:"status"`
	Body           string `json:"body"`
	RetryAfter     string `json:"retry_after"`
	TransportError string `json:"transport_error"`
}

type clientFixtureRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	JSON    json.RawMessage   `json:"json"`
}

type clientFixtureExpected struct {
	Outcome struct {
		OK        bool   `json:"ok"`
		Status    int    `json:"status"`
		Body      string `json:"body"`
		Exception string `json:"exception"`
		Message   string `json:"message"`
	} `json:"outcome"`
	Requests []clientFixtureRequest `json:"requests"`
}

type conformanceTransport func(*http.Request) (*http.Response, error)

func (f conformanceTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return f(r)
}

func fixtureRequestURI(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != "webhook.example.test" || u.User != nil || u.Fragment != "" {
		t.Fatalf("invalid synthetic webhook URL %q", rawURL)
	}
	return u.RequestURI()
}

func TestConformanceClientMatchPHP(t *testing.T) {
	for _, fixture := range loadConformanceCases(t, "client.json", 10) {
		t.Run(fixture.ID, func(t *testing.T) {
			testConformanceClient(t, fixture)
		})
	}
}

func testConformanceClient(t *testing.T, fixture conformanceCase) {
	t.Helper()
	input := decodeConformance[clientFixtureInput](t, fixture.Input)
	mock := decodeConformance[*clientFixtureResponse](t, fixture.MockResponse)
	expected := decodeConformance[clientFixtureExpected](t, fixture.Expected)

	var (
		mu       sync.Mutex
		requests []clientFixtureRequest
	)
	record := func(r *http.Request) {
		if values := r.Header.Values("Content-Type"); len(values) != 1 {
			t.Errorf("request Content-Type values = %q, want exactly one", values)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, clientFixtureRequest{
			Method:  r.Method,
			URL:     r.URL.RequestURI(),
			Headers: map[string]string{"content-type": r.Header.Get("Content-Type")},
			JSON:    body,
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if mock == nil || mock.TransportError != "" {
			t.Error("unexpected HTTP delivery")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if mock.RetryAfter != "" {
			w.Header().Set("Retry-After", mock.RetryAfter)
		}
		w.WriteHeader(mock.Status)
		if _, err := io.WriteString(w, mock.Body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	var localURL string
	if input.URL != "" {
		localURL = server.URL + fixtureRequestURI(t, input.URL)
	}
	httpClient := server.Client()
	var transportErr error
	switch fixture.ID {
	case "client:send:basic-200", "client:send:accepted-202",
		"client:error:http-400-bad-request", "client:error:http-401-unauthorized",
		"client:error:http-404-not-found", "client:error:http-429-rate-limited",
		"client:error:http-500-server-error":
		if mock == nil || mock.TransportError != "" || mock.Status < 200 || mock.Status > 599 {
			t.Fatalf("expected a mock HTTP response, got %+v", mock)
		}
	case "client:error:missing-webhook-url":
		if mock != nil || input.URL != "" {
			t.Fatal("expected an empty URL and no mock response")
		}
	case "client:error:communication-connect":
		if mock == nil || mock.TransportError != "connect" {
			t.Fatal("expected a refused connection")
		}
		transportErr = syscall.ECONNREFUSED
	case "client:error:communication-unexpected":
		if mock == nil || mock.TransportError != "unexpected" {
			t.Fatal("expected an unexpected transport failure")
		}
		transportErr = errors.New("unexpected transport failure at " + localURL)
	default:
		t.Fatalf("unhandled client case %q", fixture.ID)
	}
	if transportErr != nil {
		httpClient = &http.Client{Transport: conformanceTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != localURL {
				t.Errorf("transport target = %q, want %q", r.URL, localURL)
			}
			record(r)
			return nil, transportErr
		})}
	}

	client, err := microsoftteams.NewClient(microsoftteams.WithHTTPClient(httpClient), microsoftteams.WithAllowedHosts("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	var result *microsoftteams.SendResult
	if fixture.ID == "client:send:accepted-202" {
		payload, marshalErr := json.Marshal(input.Payload)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		card := decodeConformance[microsoftteams.AdaptiveCard](t, payload)
		result, err = client.SendURL(t.Context(), localURL, card)
	} else {
		result, err = client.SendRawURL(t.Context(), localURL, input.Payload)
	}

	checkClientFixtureOutcome(t, fixture.ID, expected, mock, result, err)
	if err != nil {
		for _, rawURL := range []string{input.URL, localURL} {
			if rawURL != "" && strings.Contains(err.Error(), rawURL) {
				t.Errorf("error leaked webhook URL: %q", err)
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != len(expected.Requests) {
		t.Fatalf("recorded %d requests, want %d", len(requests), len(expected.Requests))
	}
	for i, want := range expected.Requests {
		got := requests[i]
		wantURI := fixtureRequestURI(t, want.URL)
		if got.Method != want.Method || got.URL != wantURI || got.Headers["content-type"] != want.Headers["content-type"] {
			t.Errorf("request %d = %s %s (%s), want %s %s (%s)", i, got.Method, got.URL, got.Headers["content-type"],
				want.Method, wantURI, want.Headers["content-type"])
		}
		assertConformanceJSON(t, got.JSON, want.JSON)
	}
}

func checkClientFixtureOutcome(t *testing.T, id string, expected clientFixtureExpected, mock *clientFixtureResponse, result *microsoftteams.SendResult, err error) {
	t.Helper()
	outcome := expected.Outcome
	switch id {
	case "client:send:basic-200", "client:send:accepted-202":
		if !outcome.OK || err != nil || result == nil || result.StatusCode != outcome.Status || string(result.Body) != outcome.Body {
			t.Fatalf("send returned (%+v, %v), want status %d and body %q", result, err, outcome.Status, outcome.Body)
		}
		return
	}

	if outcome.OK || outcome.Exception != phpTeamsException || result != nil {
		t.Fatalf("unexpected failure outcome: PHP %+v, Go result %+v", outcome, result)
	}
	switch id {
	case "client:error:missing-webhook-url":
		const missing = "Microsoft Teams webhook url is missing. Please add it as param over the MicrosoftTeamsMessage::to($url) method or return it in the notifiable model by providing the method Model::routeNotificationForMicrosoftTeams()."
		if !errors.Is(err, microsoftteams.ErrMissingWebhookURL) || outcome.Message != missing {
			t.Fatalf("missing URL error = %v, PHP message %q", err, outcome.Message)
		}
	case "client:error:communication-connect", "client:error:communication-unexpected":
		var commErr *microsoftteams.CommunicationError
		if !errors.As(err, &commErr) || !errors.Is(err, microsoftteams.ErrCommunication) {
			t.Fatalf("error = %v, want CommunicationError matching ErrCommunication", err)
		}
		phpMessage, goMessage := "Connection refused", "connection refused"
		if id == "client:error:communication-unexpected" {
			phpMessage, goMessage = "Unexpected transport failure", "HTTP transport error"
		}
		if commErr.Message != goMessage || outcome.Message != "The communication with Microsoft Teams failed. `"+phpMessage+"`" {
			t.Errorf("communication error = %q, want diagnostic %q for PHP outcome %q", commErr.Message, goMessage, outcome.Message)
		}
	default:
		var httpErr *microsoftteams.HTTPError
		if !errors.As(err, &httpErr) || !errors.Is(err, microsoftteams.ErrHTTPError) {
			t.Fatalf("error = %v, want HTTPError matching ErrHTTPError", err)
		}
		phpMessage := fmt.Sprintf("Microsoft Teams responded with an error `%d - HTTP request returned status code %d:\n%s\n`",
			mock.Status, mock.Status, mock.Body)
		if httpErr.StatusCode != mock.Status || outcome.Message != phpMessage {
			t.Errorf("HTTP error status = %d, want %d from PHP outcome %q", httpErr.StatusCode, mock.Status, outcome.Message)
		}
		description := mock.Body
		if id == "client:error:http-401-unauthorized" {
			description = microsoftteams.WithheldDescription
		}
		safeMessage := fmt.Sprintf("Microsoft Teams responded with an error `%d - %s`", mock.Status, description)
		if httpErr.Description != description || err.Error() != safeMessage {
			t.Errorf("unsafe or unexpected diagnostic %q, want %q", err, safeMessage)
		}
		if mock.RetryAfter == "" {
			if httpErr.HasRetryAfter || httpErr.RetryAfter != 0 {
				t.Errorf("unexpected Retry-After: %v", httpErr.RetryAfter)
			}
		} else {
			seconds, parseErr := strconv.Atoi(mock.RetryAfter)
			if parseErr != nil || !httpErr.HasRetryAfter || httpErr.RetryAfter != time.Duration(seconds)*time.Second {
				t.Errorf("Retry-After = %v, want %s seconds", httpErr.RetryAfter, mock.RetryAfter)
			}
		}
	}
}
