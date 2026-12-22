package microsoftteams

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func FuzzParseWebhookURL(f *testing.F) {
	for _, seed := range []string{workflow, "", "http://[::1]:8080/a", "https://example.test/%2e%2e/a", "https://example.test:65536/p"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := ParseWebhookURL(raw)
		if err != nil {
			if !u.IsZero() || !errors.Is(err, ErrInvalidWebhookURL) && !errors.Is(err, ErrMissingWebhookURL) {
				t.Fatal("unexpected URL parsing result")
			}
			return
		}
		if u.IsZero() || u.ExposeURL() != raw || !u.Equal(u) {
			t.Fatal("URL did not round-trip")
		}
		if u.Scheme() == "https" {
			return
		}
		ip, err := netip.ParseAddr(u.Host())
		if u.Scheme() != "http" || err != nil || !ip.IsLoopback() || ip.Is4In6() || ip.Zone() != "" {
			t.Fatal("unsafe cleartext destination accepted")
		}
	})
}

func FuzzRedactWebhookURL(f *testing.F) {
	webhook, _ := ParseWebhookURL(workflow)
	inputs := []string{
		workflow, url.QueryEscape(workflow), "synthetic-path", "ic-signa",
		"%2573%2569%2567%256e%2561%2574%2575%2572%2565",
	}
	for i := range inputs {
		f.Add("before ", " after", uint8(i))
	}
	f.Fuzz(func(t *testing.T, prefix, suffix string, index uint8) {
		raw := prefix + inputs[int(index)%len(inputs)] + suffix
		got := RedactWebhookURL(raw, webhook)
		if got != Redacted && (strings.Contains(got, workflow) || webhook.overlaps(got, false)) {
			t.Fatal("credential was not redacted")
		}
		if int(index)%len(inputs) != 0 && got != Redacted {
			t.Fatal("encoded or partial credential did not fail closed")
		}
	})
}

func FuzzAdaptiveCardJSONRoundTrip(f *testing.F) {
	f.Add([]byte(emptyCardJSON))
	f.Add([]byte(`{"type":"message"}`))
	f.Add([]byte(strings.Replace(emptyCardJSON, `"body":[]`, `"body":[null]`, 1)))
	f.Add([]byte(strings.Replace(emptyCardJSON, `"body":[]`, `"body":[{"data":`+
		strings.Repeat("[", maxCardJSONDepth)+`0`+strings.Repeat("]", maxCardJSONDepth)+`}]`, 1)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		var card AdaptiveCard
		if err := card.UnmarshalJSON(raw); err != nil {
			return
		}
		if len(raw) > MaxCardJSONBytes {
			t.Fatal("oversized card accepted")
		}
		if card.HasWebhookURL() {
			t.Fatal("wire payload restored a secret destination")
		}
		wire, err := json.Marshal(card)
		if err != nil {
			if errors.Is(err, ErrInvalidCard) {
				// JSON re-encoding can expand characters through escaping past MaxCardJSONBytes.
				if expanded, toErr := card.ToJSON(); toErr == nil && len(expanded) > MaxCardJSONBytes {
					return
				}
			}
			t.Fatal(err)
		}
		if len(wire) > MaxCardJSONBytes {
			t.Fatal("oversized card marshaled")
		}
		var again AdaptiveCard
		if err := json.Unmarshal(wire, &again); err != nil {
			t.Fatal(err)
		}
		reencoded, err := json.Marshal(again)
		if err != nil || !bytes.Equal(wire, reencoded) {
			t.Fatal("serialized payload is unstable")
		}
	})
}

func FuzzSanitizePeerMessage(f *testing.F) {
	for _, seed := range []string{"Bad Request", "Unauthorized", "arbitrary", workflow} {
		f.Add(seed)
	}
	webhook, _ := ParseWebhookURL(workflow)
	f.Fuzz(func(t *testing.T, raw string) {
		got := SanitizePeerMessage(raw, webhook)
		if got != WithheldDescription && (!strings.EqualFold(raw, got) || hasControl(got) || webhook.overlaps(got, true)) {
			t.Fatal("unexpected unsafe peer description")
		}
		if got := SanitizePeerMessage(raw+" synthetic-signature", webhook); got != WithheldDescription {
			t.Fatal("reflected signature was accepted")
		}
	})
}

func FuzzPeerMessage(f *testing.F) {
	webhook, _ := ParseWebhookURL(workflow)
	for _, seed := range []string{
		"Bad Request", workflow, `{"message":"synthetic-path"}`,
		`{"error":{"message":"synthetic-signature"}}`, string([]byte{0xff, 0}),
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		got := SanitizePeerMessage(peerMessage(body), webhook)
		if strings.Contains(got, "synthetic-path") || strings.Contains(got, "synthetic-signature") ||
			got != WithheldDescription && webhook.overlaps(got, true) {
			t.Fatal("peer body exposed webhook material")
		}
	})
}

func FuzzRetryAfter(f *testing.F) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	for _, seed := range []string{"", "-1", "0", "120", "9999999999999999999", now.Format(http.TimeFormat)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		delay, ok := retryAfter(raw, now)
		if delay < 0 || delay > 24*time.Hour || !ok && delay != 0 {
			t.Fatalf("invalid Retry-After result: %v, %t", delay, ok)
		}
	})
}
