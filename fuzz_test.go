package microsoftteams

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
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
	f.Add("before ", " after")
	f.Add("Post ", "")
	f.Fuzz(func(t *testing.T, prefix, suffix string) {
		got := RedactWebhookURL(prefix+workflow+suffix, webhook)
		if strings.Contains(got, "synthetic-path") || strings.Contains(got, "synthetic-signature") {
			t.Fatal("credential was not redacted")
		}
	})
}

func FuzzAdaptiveCardJSONRoundTrip(f *testing.F) {
	f.Add([]byte(emptyCardJSON))
	f.Add([]byte(`{"type":"message"}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		var card AdaptiveCard
		if err := json.Unmarshal(raw, &card); err != nil {
			return
		}
		if card.HasWebhookURL() {
			t.Fatal("wire payload restored a secret destination")
		}
		wire, err := json.Marshal(card)
		if err != nil {
			t.Fatal(err)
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
