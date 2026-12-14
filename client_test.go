package microsoftteams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, opts ...ClientOption) *Client {
	t.Helper()
	c, err := NewClient(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientSend(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://example.test:9876")
	for _, status := range []int{200, 202} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Accept") != "application/json" {
					t.Error("incorrect request method or headers")
				}
				if r.URL.Path != "/synthetic-path" || r.URL.RawQuery != "sp=%2Ftriggers%2Fmanual%2Frun&sig=synthetic-signature" {
					t.Error("webhook path or query changed")
				}
				var card AdaptiveCard
				if err := json.NewDecoder(r.Body).Decode(&card); err != nil {
					t.Errorf("decode card: %v", err)
				} else if cardContent(card)["body"].([]map[string]any)[0]["text"] != "Build complete" {
					t.Error("incorrect card title")
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "accepted")
			}))
			defer server.Close()
			raw := server.URL + "/synthetic-path?sp=%2Ftriggers%2Fmanual%2Frun&sig=synthetic-signature"
			target, err := ParseWebhookURL(raw)
			if err != nil {
				t.Fatal(err)
			}
			client := newTestClient(t, WithAllowedHosts(target.Host()))
			card := Create().Title("Build complete")
			ctx := context.Background()
			for name, send := range map[string]func() (*SendResult, error){
				"Send":       func() (*SendResult, error) { return client.Send(ctx, target, card) },
				"SendURL":    func() (*SendResult, error) { return client.SendURL(ctx, raw, card) },
				"SendCard":   func() (*SendResult, error) { return client.SendCard(ctx, card.To(raw)) },
				"SendRaw":    func() (*SendResult, error) { return client.SendRaw(ctx, target, card.ToPayload()) },
				"SendRawURL": func() (*SendResult, error) { return client.SendRawURL(ctx, raw, card.ToPayload()) },
			} {
				res, err := send()
				if err != nil || res.StatusCode != status || string(res.Body) != "accepted" {
					t.Errorf("%s: got %v, %v", name, res, err)
				}
			}
		})
	}
}

func TestClientHTTPErrors(t *testing.T) {
	for _, tc := range []struct {
		status      int
		peerBody    string
		retry       string
		delay       time.Duration
		hasDelay    bool
		description string
	}{
		{429, `{"error":{"message":"Too Many Requests"}}`, "120", 2 * time.Minute, true, "Too Many Requests"},
		{400, "Bad Request", "-1", 0, false, "Bad Request"},
		{401, "Unauthorized", "", 0, false, WithheldDescription},
		{500, "https://example.test/synthetic-path?sig=synthetic-signature", "999999999999999999999", 24 * time.Hour, true, WithheldDescription},
		{503, strings.Repeat("x", MaxResponseBytes+1), "0", 0, true, WithheldDescription},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", tc.retry)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.peerBody)
			}))
			defer server.Close()
			client := newTestClient(t)
			res, err := client.SendURL(context.Background(), server.URL+"/synthetic-path?sig=Unauthorized", Create())
			var httpErr *HTTPError
			if res != nil || !errors.Is(err, ErrHTTPError) || !errors.As(err, &httpErr) {
				t.Fatalf("got %v, %v, want HTTPError", res, err)
			}
			if httpErr.StatusCode != tc.status || httpErr.Description != tc.description ||
				httpErr.RetryAfter != tc.delay || httpErr.HasRetryAfter != tc.hasDelay {
				t.Fatalf("unexpected HTTP error: %#v", httpErr)
			}
			want := fmt.Sprintf("Microsoft Teams responded with an error `%d - %s`", tc.status, tc.description)
			if err.Error() != want {
				t.Errorf("error string = %q, want %q", err.Error(), want)
			}
		})
	}
	now := time.Now().UTC().Truncate(time.Second)
	if delay, ok := retryAfter(now.Add(2*time.Hour).Format(http.TimeFormat), now); !ok || delay != 2*time.Hour {
		t.Fatalf("Retry-After date = %v, %v", delay, ok)
	}
}

func TestClientRejectsRedirects(t *testing.T) {
	var followed atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		followed.Add(1)
	}))
	defer destination.Close()
	var redirectCalls atomic.Int32
	custom := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		redirectCalls.Add(1)
		return nil
	}}
	client := newTestClient(t, WithHTTPClient(custom))
	for _, location := range []string{destination.URL + "/synthetic-destination", "%ZZ", ""} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", location)
			w.WriteHeader(http.StatusTemporaryRedirect)
		}))
		res, err := client.SendURL(context.Background(), server.URL+"/hook?sig=synthetic-signature", Create())
		server.Close()
		var communication *CommunicationError
		if res != nil || !errors.Is(err, ErrCommunication) || !errors.As(err, &communication) ||
			communication.Message != "unexpected redirect rejected" {
			t.Fatalf("unexpected redirect result: %v, %v", res, err)
		}
	}
	if followed.Load() != 0 || redirectCalls.Load() != 0 {
		t.Fatal("redirect was followed or passed to the custom redirect policy")
	}
	if err := custom.CheckRedirect(nil, nil); err != nil || redirectCalls.Load() != 1 {
		t.Fatal("constructor changed caller's redirect policy")
	}
}

func TestClientResponseLimit(t *testing.T) {
	for _, size := range []int{MaxResponseBytes, MaxResponseBytes + 1} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("a", size))
		}))
		result, err := newTestClient(t).SendURL(context.Background(), server.URL, Create())
		server.Close()
		if size == MaxResponseBytes {
			if err != nil || len(result.Body) != size {
				t.Fatalf("maximal reply failed: %v", err)
			}
		} else if result != nil || !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("oversized reply error = %v", err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestClientValidationAndHostOptions(t *testing.T) {
	custom := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 202, Body: http.NoBody}, nil
	})}
	for _, tc := range []struct {
		target string
		option ClientOption
		want   error
	}{
		{"https://example.test/synthetic-path", WithAllowedHosts("example.test"), nil},
		{"https://teams.Example.Test./synthetic-path", WithAllowedHosts("*.example.test"), nil},
		{"https://example.test/synthetic-path", WithAllowedHosts("*.example.test"), ErrDisallowedHost},
		{"https://evil-example.test/synthetic-path", WithAllowedHosts("example.test"), ErrDisallowedHost},
		{"https://example.test.example.com/synthetic-path", WithAllowedHosts("example.test"), ErrDisallowedHost},
		{"http://127.1.2.3/synthetic-path", WithAllowedHosts("example.test"), ErrDisallowedHost},
		{"http://127.1.2.3/synthetic-path", WithAllowedHosts(), nil},
		{"http://[::1]/synthetic-path", WithAllowedHosts("::1"), nil},
	} {
		c := newTestClient(t, WithHTTPClient(custom), tc.option)
		if _, err := c.SendURL(context.Background(), tc.target, Create()); !errors.Is(err, tc.want) {
			t.Errorf("host rule gave %v, want %v", err, tc.want)
		}
	}
	defaults := newTestClient(t, WithDefaultTeamsHosts())
	if len(defaults.state.hosts) != 6 || defaults.state.allows("example.test") {
		t.Fatal("unexpected default Teams host list")
	}
	for _, opt := range []ClientOption{
		WithAllowedHosts(""), WithAllowedHosts("https://example.test"), WithAllowedHosts("example.test:80"),
		WithAllowedHosts("*"), WithAllowedHosts("*..example.test"), WithAllowedHosts("example.test.."),
		WithAllowedHosts("*.127.0.0.1"), WithTimeout(0), WithConnectTimeout(-1),
	} {
		if _, err := NewClient(opt); err == nil {
			t.Error("invalid option accepted")
		}
	}
	c := newTestClient(t, WithHTTPClient(custom))
	ctx := context.Background()
	if _, err := c.SendCard(ctx, Create()); !errors.Is(err, ErrMissingWebhookURL) {
		t.Errorf("unset card destination: %v", err)
	}
	if _, err := c.SendURL(ctx, workflow, Create().To("http://example.test")); !errors.Is(err, ErrInvalidWebhookURL) {
		t.Errorf("invalid card destination: %v", err)
	}
	if _, err := c.SendRawURL(ctx, workflow, nil); !errors.Is(err, ErrInvalidCard) {
		t.Errorf("nil raw payload: %v", err)
	}
	if _, err := c.SendRawURL(ctx, workflow, map[string]any{"invalid": make(chan int)}); !errors.Is(err, ErrInvalidCard) {
		t.Errorf("invalid raw payload: %v", err)
	}
}

func TestClientTimeoutCancellationAndTransportRedaction(t *testing.T) {
	client := newTestClient(t, WithTimeout(20*time.Millisecond), WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, fmt.Errorf("URL %s: %w", req.URL, req.Context().Err())
		}),
	}))
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx   context.Context
		cause error
	}{
		{context.Background(), context.DeadlineExceeded},
		{canceled, context.Canceled},
	} {
		_, err := client.SendURL(tc.ctx, workflow, Create())
		var communication *CommunicationError
		if !errors.Is(err, ErrCommunication) || !errors.Is(err, tc.cause) || !errors.As(err, &communication) {
			t.Fatalf("transport error = %v, want %v and ErrCommunication", err, tc.cause)
		}
		for _, formatted := range []string{err.Error(), fmt.Sprintf("%#v", err), fmt.Sprint(errors.Unwrap(err))} {
			if strings.Contains(formatted, "synthetic-") || strings.Contains(formatted, "https://") {
				t.Fatal("transport error leaked request URL")
			}
		}
	}
	other := newTestClient(t, WithHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New(req.URL.String())
	})}))
	_, err := other.SendURL(context.Background(), workflow, Create())
	if !errors.Is(err, ErrCommunication) || strings.Contains(err.Error(), "synthetic-") || errors.Unwrap(err) != nil {
		t.Fatalf("unexpected transport error: %v", err)
	}
}
