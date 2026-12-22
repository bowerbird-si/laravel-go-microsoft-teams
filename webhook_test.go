package microsoftteams

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
)

const workflow = "https://example.test:8443/workflows/synthetic-path/invoke?api-version=2022-01-01&sp=%2Ftriggers%2Fmanual%2Frun&sv=1.0&sig=synthetic-signature"

func TestParseWebhookURL(t *testing.T) {
	for _, raw := range []string{
		workflow, "https://example.test/webhook/synthetic-token", "https://sub.example.test./hook",
		"https://[2001:db8::1]:443/", "https://127.0.0.1/hook", "https://example.test/p%20ath",
		"http://127.12.0.1:8080/", "http://[::1]:8080/",
	} {
		u, err := ParseWebhookURL(raw)
		if err != nil || u.IsZero() || u.ExposeURL() != raw || u.IsLoopbackHTTP() != strings.HasPrefix(raw, "http:") {
			t.Errorf("valid endpoint rejected: %v", err)
		}
	}
	for _, raw := range []string{
		"example.test/synthetic-token", "https:/example.test/synthetic-token", "https://",
		"https://user:synthetic-token@example.test/a", "https://example.test/a#",
		"https://example.test/a?sig=synthetic-token#fragment", " https://example.test/",
		"https://example.test/a b", "https://example.test/a\x7f", "https://example.test/a\u00a0",
		"https://example.test/a?sig=%00", "https://example.test/a?sig=%0a",
		"https://example.test/a?sig=%7F", "https://example.test/a?sig=%ZZ",
		"https://éxample.test/", "https://example.test:/", "https://example.test:0/",
		"https://example.test:65536/", "https://example.test:no/", "https://-example.test/",
		"https://example..test/", "https://[example.test]/", "https://2001:db8::1/",
		"https://example.test/a\\b", "https://example.test/a%5cb",
		"https://example.test/./a", "https://example.test/a/../b", "https://example.test/%2e/",
		"https://example.test/.%2E", "https://example.test/a%2f%2e%2e%2fb",
		"http://localhost/a", "http://example.test/a", "http://127.1/a", "http://127.0.0.01/",
		"http://[::ffff:127.0.0.1]/", "http://[::1%25lo]/", "https://[::1%25lo]/",
		"ftp://example.test/", "https://example.test/?x=%5C",
	} {
		u, err := ParseWebhookURL(raw)
		var invalid *WebhookURLError
		if !u.IsZero() || !errors.Is(err, ErrInvalidWebhookURL) || !errors.As(err, &invalid) {
			t.Errorf("invalid URL was not rejected: %q, %v", raw, err)
		} else if strings.Contains(err.Error(), "synthetic-token") {
			t.Errorf("validation leaked credentials: %v", err)
		}
	}
	for _, raw := range []string{"", " \r\n\t", "\u00a0"} {
		var validation *ValidationError
		_, err := ParseWebhookURL(raw)
		if !errors.Is(err, ErrMissingWebhookURL) || !errors.As(err, &validation) {
			t.Errorf("missing URL error = %v", err)
		}
	}
}

func TestWebhookURLRedaction(t *testing.T) {
	u, err := ParseWebhookURL(workflow)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ParseWebhookURL(strings.Replace(workflow, "synthetic-path", "different-path", 1))
	if err != nil {
		t.Fatal(err)
	}
	if !u.Equal(u) || u.Equal(other) || u.Equal(WebhookURL{}) || !(WebhookURL{}).Equal(WebhookURL{}) {
		t.Fatal("incorrect URL equality")
	}
	if u.Host() != "example.test" || u.Scheme() != "https" || u.SafeSummary() != "https://example.test:8443" {
		t.Fatal("incorrect safe authority")
	}
	want := "WebhookURL(https://example.test:8443/[redacted])"
	if u.String() != want || u.GoString() != want || (WebhookURL{}).String() != "WebhookURL(<empty>)" {
		t.Fatal("incorrect redacted display")
	}
	text, err := u.MarshalText()
	if err != nil || string(text) != want {
		t.Fatalf("text encoding: %s (%v)", text, err)
	}
	data, err := json.Marshal(u)
	if err != nil || string(data) != `"`+want+`"` {
		t.Fatalf("JSON encoding: %s (%v)", data, err)
	}

	card := Create().ToWebhook(u)
	for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		for _, v := range []any{u, &u, card, &card} {
			formatted := fmt.Sprintf(format, v)
			if !strings.Contains(formatted, want) || strings.Contains(formatted, "synthetic-") {
				t.Errorf("unexpected formatted value for %s", format)
			}
		}
	}
	embedded := fmt.Sprintf("%#v", struct{ secret WebhookURL }{u})
	if strings.Contains(embedded, "synthetic-") {
		t.Fatal("unexported embedded field leaked the credential")
	}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("send", "url", u, "card", card)
	if strings.Contains(logs.String(), "synthetic-") || !strings.Contains(logs.String(), want) {
		t.Fatal("structured log lost redaction")
	}
}

func TestSanitizers(t *testing.T) {
	u, _ := ParseWebhookURL(workflow)
	if got := RedactWebhookURL("request to "+workflow+" failed", u); got != "request to [redacted] failed" {
		t.Errorf("redacted URL = %q", got)
	}
	for _, raw := range []string{url.QueryEscape(workflow), "SYNTHETIC-SIGNATURE", "synthetic-path", "sig=synthetic-signature", "%73ynthetic-signature"} {
		if got := RedactWebhookURL(raw, u); got != Redacted {
			t.Errorf("credential survived redaction: %q", got)
		}
	}
	for _, raw := range []string{workflow, "synthetic-signature", "Unauthorized\n", "arbitrary peer message", "redirect https://example.test"} {
		if got := SanitizePeerMessage(raw, u); got != WithheldDescription {
			t.Errorf("unsafe peer message accepted: %q", got)
		}
	}
	if got := SanitizePeerMessage("TOO MANY REQUESTS", u); got != "Too Many Requests" {
		t.Errorf("safe peer message not preserved: %q", got)
	}
	overlap, _ := ParseWebhookURL("https://example.test/hook?sig=Unauthorized")
	if got := SanitizePeerMessage("Unauthorized", overlap); got != WithheldDescription {
		t.Errorf("overlapping peer message accepted: %q", got)
	}
	if got := SanitizeTransportMessage("request canceled", u); got != "request canceled" {
		t.Errorf("safe transport message not preserved: %q", got)
	}
	if got := SanitizeTransportMessage("Post "+workflow+": dial failed", u); got != withheldTransport {
		t.Errorf("unsafe transport message accepted: %q", got)
	}
}

func TestRedactWebhookURLCredentialFragments(t *testing.T) {
	u, err := ParseWebhookURL("https://example.test/a-acdf12-0123456789ab?sig=%2541BCDEF0123456_extra1")
	if err != nil {
		t.Fatal(err)
	}
	for _, partial := range []string{
		"acdF12", "23456789", "CDEF0123", "extra1",
		"%2541BCDEF0123456", "%2543%2544%2545%25460123",
		"%2525252578", "invalid%escape",
	} {
		if got := RedactWebhookURL("message "+partial+" failed", u); got != Redacted {
			t.Errorf("expected diagnostic with %q to be redacted", partial)
		}
	}
	const safe = "message+accepted"
	if got := RedactWebhookURL(safe, u); got != safe {
		t.Errorf("safe diagnostic changed: %q", got)
	}
}

func TestCanonicalTeamsPeerMessages(t *testing.T) {
	for raw, want := range map[string]string{
		"iNVaLiD pAYLoaD": "Invalid payload",
		"BAD PAYLOAD RECEIVED BY GENERIC INCOMING WEBHOOK.": "Bad payload received by generic incoming webhook.",
		"summary or text is required.":                      "Summary or Text is required.",
	} {
		if got := SanitizePeerMessage(raw, WebhookURL{}); got != want {
			t.Errorf("canonical phrase = %q, want %q", got, want)
		}
	}
}

func TestErrorFormattingRedactsMutatedFields(t *testing.T) {
	httpVal := HTTPError{StatusCode: 400, Description: workflow}
	commVal := CommunicationError{Message: workflow, cause: errors.New(workflow)}
	if !errors.Is(httpVal, ErrHTTPError) || !errors.Is(commVal, ErrCommunication) {
		t.Fatal("value-receiver error sentinel matching failed")
	}
	for _, value := range []interface {
		error
		fmt.Stringer
		fmt.GoStringer
		slog.LogValuer
	}{
		httpVal,
		&httpVal,
		commVal,
		&commVal,
	} {
		wire, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var logs bytes.Buffer
		slog.New(slog.NewJSONHandler(&logs, nil)).Error("send", "err", value)
		for _, formatted := range []string{
			value.Error(), value.String(), value.GoString(), value.LogValue().String(),
			fmt.Sprintf("%#+v", value), fmt.Sprintf("%+v", value), fmt.Sprintf("%v", value),
			fmt.Sprintf("%x", value), string(wire), logs.String(),
		} {
			if strings.Contains(formatted, "synthetic-") || strings.Contains(formatted, "example.test") {
				t.Errorf("error formatting exposed a webhook credential for %T", value)
			}
		}
	}
}
