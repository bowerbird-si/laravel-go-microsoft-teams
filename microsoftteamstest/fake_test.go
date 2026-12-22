package microsoftteamstest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/microsoftteamstest"
)

func endpoint(t *testing.T) microsoftteams.WebhookURL {
	t.Helper()
	target, err := microsoftteams.ParseWebhookURL("https://example.test/synthetic-path?sig=synthetic-signature")
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func TestFakeRecordsCardAndScriptedResults(t *testing.T) {
	fake := microsoftteamstest.New()
	if !fake.IsMicrosoftTeamsTestFake() {
		t.Fatal("missing fake marker")
	}
	fake.AssertNothingSent(t)
	target := endpoint(t)
	response := []byte("queued")
	fake.RespondWith(202, response)
	response[0] = 'x'
	card := microsoftteams.Create().Title("Heading").ToWebhook(target)
	result, err := fake.Send(context.Background(), target, card)
	if err != nil || result.StatusCode != 202 || string(result.Body) != "queued" {
		t.Fatalf("scripted response: %v, %v", result, err)
	}
	result.Body[0] = 'X'
	fake.AssertSentCount(t, 1)
	fake.AssertSent(t, func(r microsoftteamstest.Record) bool {
		return r.Card != nil && r.WebhookURL.Equal(target) && r.Payload["type"] == "message"
	})
	record := fake.Sent()[0]
	*record.Card = microsoftteams.Create()
	record.Payload["type"] = "changed"
	if newRecord := fake.Sent()[0]; newRecord.Card.ToNotGiven() || newRecord.Payload["type"] != "message" {
		t.Fatal("record shared mutable state")
	}
	if result, err = fake.Send(context.Background(), target, card); err != nil || string(result.Body) != "queued" {
		t.Fatal("result shared mutable state")
	}
	scripted := errors.New("scripted error")
	fake.FailWith(scripted)
	if result, err = fake.Send(context.Background(), target, card); result != nil || !errors.Is(err, scripted) {
		t.Fatalf("scripted error: %v, %v", result, err)
	}
	for _, output := range []string{fmt.Sprintf("%#v", fake), fmt.Sprintf("%+v", fake.Sent()[0])} {
		if strings.Contains(output, "synthetic-") {
			t.Fatal("credential leaked in fake diagnostics")
		}
	}
	fake.Reset()
	fake.AssertNothingSent(t)
	if result, err = fake.Send(context.Background(), target, card); err != nil || result.StatusCode != 200 {
		t.Fatal("reset did not clear scripted result")
	}
}

type privatePayload struct{ values []string }

func (p *privatePayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"values": p.values})
}

func TestFakeClonesNestedRawPayload(t *testing.T) {
	var fake microsoftteamstest.Fake
	target := endpoint(t)
	nested := &privatePayload{values: []string{"original"}}
	collection := []any{map[string]*privatePayload{"nested": nested}}
	payload := map[string]any{"collection": collection}
	if _, err := fake.SendRaw(context.Background(), target, payload); err != nil {
		t.Fatal(err)
	}
	nested.values[0] = "changed"
	for range 2 {
		record := fake.Sent()[0]
		values := record.Payload["collection"].([]any)[0].(map[string]any)["nested"].(map[string]any)["values"].([]any)
		if record.Card != nil || values[0] != "original" {
			t.Fatalf("incorrect raw snapshot: %v", record)
		}
		values[0] = "changed again"
	}
}

func TestFakeConcurrentSends(t *testing.T) {
	var fake microsoftteamstest.Fake
	target := endpoint(t)
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			if _, err := fake.SendRaw(context.Background(), target, map[string]any{"type": "message"}); err != nil {
				t.Error(err)
			}
			_ = fake.Sent()
		})
	}
	wg.Wait()
	fake.AssertSentCount(t, 30)
}

func TestFakePreservesLargeIntegerIDsInRawPayload(t *testing.T) {
	const largeID int64 = 9007199254740993 // 2^53 + 1; float64 rounds to 9007199254740992
	fake := microsoftteamstest.New()
	target := endpoint(t)
	payload := map[string]any{
		"type":   "message",
		"id":     largeID,
		"nested": map[string]any{"ids": []any{largeID}},
	}
	if _, err := fake.SendRaw(context.Background(), target, payload); err != nil {
		t.Fatal(err)
	}
	record := fake.Sent()[0]
	top, ok := record.Payload["id"].(json.Number)
	if !ok || top.String() != "9007199254740993" {
		t.Fatalf("top-level id = %#v (%T), want json.Number(9007199254740993)", record.Payload["id"], record.Payload["id"])
	}
	nestedIDs := record.Payload["nested"].(map[string]any)["ids"].([]any)
	nested, ok := nestedIDs[0].(json.Number)
	if !ok || nested.String() != "9007199254740993" {
		t.Fatalf("nested id = %#v (%T), want json.Number(9007199254740993)", nestedIDs[0], nestedIDs[0])
	}
}
