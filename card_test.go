package microsoftteams

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const emptyCardJSON = `{
	"type":"message",
	"attachments":[{
		"contentType":"application/vnd.microsoft.card.adaptive",
		"contentUrl":null,
		"content":{
			"$schema":"http://adaptivecards.io/schemas/adaptive-card.json",
			"type":"AdaptiveCard",
			"version":"1.5",
			"body":[],
			"actions":[]
		}
	}]
}`

func assertJSON(t *testing.T, value any, want string) {
	t.Helper()
	got, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}

func cardContent(card AdaptiveCard) map[string]any {
	return card.ToPayload()["attachments"].([]map[string]any)[0]["content"].(map[string]any)
}

func TestAdaptiveCardBuilders(t *testing.T) {
	for _, card := range []AdaptiveCard{{}, NewAdaptiveCard(), Create()} {
		assertJSON(t, card, emptyCardJSON)
	}
	first := NewTextBlock().SetText("first")
	second := NewTextBlock().SetText("second")
	link := NewActionOpenUrl().SetURL("https://example.test")
	var nilIcon *Icon
	var nilAction *ActionOpenUrl
	base := Create().Content(first, nil, nilIcon).AddContent(second).
		Actions(link, nil, nilAction).AddAction(link.SetTitle("Open"))
	card := base.Title("Heading").FullWidth()
	got := cardContent(card)
	body := got["body"].([]map[string]any)
	if len(body) != 2 || body[1]["text"] != "second" || len(got["actions"].([]map[string]any)) != 2 {
		t.Fatalf("unexpected payload: %v", got)
	}
	assertJSON(t, body[0], `{"type":"TextBlock","wrap":true,"style":"heading","text":"Heading","weight":"bolder","size":"large"}`)
	assertJSON(t, got["msteams"], `{"width":"Full"}`)
	original := cardContent(base)
	if original["body"].([]map[string]any)[0]["text"] != "first" || original["msteams"] != nil {
		t.Fatal("builder changed its receiver")
	}
	if got := cardContent(Create().Title("first").Title("new").AddContent(second))["body"].([]map[string]any); len(got) != 2 || got[0]["text"] != "new" {
		t.Fatalf("title insertion or replacement failed: %v", got)
	}
	body[0]["text"] = "mutated"
	if cardContent(card)["body"].([]map[string]any)[0]["text"] != "Heading" {
		t.Fatal("ToPayload shares body maps")
	}
}

func TestTextBlock(t *testing.T) {
	const defaultText = `{"type":"TextBlock","text":null,"spacing":null,"separator":null,"horizontalAlignment":null,"maxLines":null,"style":null,"fontType":null,"size":null,"weight":null,"isSubtle":null,"color":null,"wrap":true}`
	assertJSON(t, TextBlock{}, defaultText)
	assertJSON(t, NewTextBlock().ToMap(), defaultText)
	base := NewTextBlock().SetText("Text")
	got := base.SetColor("Good").SetWrap(false).SetSpacing("Medium").SetSeparator(false).
		SetFontType("Monospace").SetSize("Small").SetWeight("Bolder").SetIsSubtle(false).
		SetStyle("heading").SetHorizontalAlignment("Center").SetMaximumLines(0)
	assertJSON(t, got, `{"type":"TextBlock","text":"Text","spacing":"Medium","separator":false,"horizontalAlignment":"Center","maxLines":0,"style":"heading","fontType":"Monospace","size":"Small","weight":"Bolder","isSubtle":false,"color":"Good","wrap":false}`)
	if base.ToMap()["wrap"] != true || base.ToMap()["color"] != nil || got.SetWrap(true).ToMap()["wrap"] != true {
		t.Fatal("wrap default or builder independence lost")
	}
}

func TestIconAndFacts(t *testing.T) {
	assertJSON(t, NewIcon(), `{"type":"Icon","name":null,"spacing":null,"separator":null,"horizontalAlignment":null,"style":null,"color":null,"size":null}`)
	icon := NewIcon().SetName("Alert").SetColor("Warning").SetSpacing("Small").
		SetSeparator(true).SetSize("Large").SetStyle("Filled").SetHorizontalAlignment("Left")
	assertJSON(t, icon, `{"type":"Icon","name":"Alert","spacing":"Small","separator":true,"horizontalAlignment":"Left","style":"Filled","color":"Warning","size":"Large"}`)
	assertJSON(t, NewFact(), `{"title":null,"value":null}`)
	assertJSON(t, NewFactSet(), `{"type":"FactSet","spacing":null,"facts":[],"separator":null}`)
	fact := NewFact().SetTitle("Build").SetValue("Passed")
	input := []Fact{fact}
	base := NewFactSet().SetFacts(input...)
	input[0] = NewFact()
	set := base.AddFact(fact.SetValue("Failed")).SetSpacing("Medium").SetSeparator(false)
	assertJSON(t, set, `{"type":"FactSet","spacing":"Medium","separator":false,"facts":[{"title":"Build","value":"Passed"},{"title":"Build","value":"Failed"}]}`)
	assertJSON(t, base.ToMap(), `{"type":"FactSet","spacing":null,"separator":null,"facts":[{"title":"Build","value":"Passed"}]}`)

	card := Create().AddContent(set)
	facts := cardContent(card)["body"].([]map[string]any)[0]["facts"].([]map[string]any)
	facts[0]["value"] = "mutated"
	assertJSON(t, cardContent(card)["body"].([]map[string]any)[0], `{"type":"FactSet","spacing":"Medium","separator":false,"facts":[{"title":"Build","value":"Passed"},{"title":"Build","value":"Failed"}]}`)
}

func TestActionOpenUrl(t *testing.T) {
	assertJSON(t, NewActionOpenUrl(), `{"type":"Action.OpenUrl","title":null,"mode":null,"style":null,"url":null}`)
	action := NewActionOpenUrl().SetTitle("Open").SetMode("Primary").SetStyle("Positive").SetURL("https://example.test/path")
	assertJSON(t, action.ToMap(), `{"type":"Action.OpenUrl","title":"Open","mode":"Primary","style":"Positive","url":"https://example.test/path"}`)
	assertJSON(t, action, `{"type":"Action.OpenUrl","title":"Open","mode":"Primary","style":"Positive","url":"https://example.test/path"}`)
}

func TestCardRecipientAndJSONRoundTrip(t *testing.T) {
	const destination = "https://example.test/synthetic-path?sig=synthetic-signature"
	base := Create().Title("Heading").FullWidth().To(destination)
	webhook, ok := base.WebhookURL()
	if !ok || base.ToNotGiven() || !base.HasWebhookURL() || webhook.ExposeURL() != destination {
		t.Fatal("recipient was not set")
	}
	for _, tc := range []struct {
		card AdaptiveCard
		want error
	}{
		{base.To(""), ErrMissingWebhookURL},
		{base.ToWebhook(WebhookURL{}), ErrMissingWebhookURL},
		{base.To("http://example.test/synthetic-path"), ErrInvalidWebhookURL},
	} {
		if !tc.card.ToNotGiven() || !errors.Is(tc.card.Err(), tc.want) || !errors.Is(tc.card.Validate(), tc.want) {
			t.Fatalf("invalid recipient = %v, want %v", tc.card.Err(), tc.want)
		}
		if err := tc.card.ToWebhook(webhook).Validate(); err != nil {
			t.Fatalf("valid override did not clear error: %v", err)
		}
		if err := tc.card.To(destination).Validate(); err != nil {
			t.Fatalf("valid raw URL did not clear error: %v", err)
		}
	}
	base = base.AddContent(NewTextBlock().SetMaximumLines(3)).AddAction(NewActionOpenUrl().SetTitle("Open"))
	for _, addressed := range []AdaptiveCard{base, base.To("")} {
		if _, err := json.Marshal(addressed); !errors.Is(err, ErrInvalidCard) {
			t.Fatalf("addressed card marshal error = %v, want ErrInvalidCard", err)
		}
	}
	wire, err := base.ToJSON()
	if err != nil || strings.Contains(string(wire), "synthetic-") {
		t.Fatalf("card JSON result: %v", err)
	}
	decoded := base
	if err := json.Unmarshal(wire, &decoded); err != nil || decoded.HasWebhookURL() {
		t.Fatalf("decode: %v", err)
	}
	assertJSON(t, decoded, string(wire))
	if err := json.Unmarshal([]byte(`{"type":"message","attachments":[null]}`), &decoded); !errors.Is(err, ErrInvalidCard) {
		t.Fatalf("invalid payload error: %v", err)
	}
	assertJSON(t, decoded, string(wire))
}

func TestCardJSONPreservesLargeNumbersAndNestedPayload(t *testing.T) {
	input := strings.Replace(emptyCardJSON, `"body":[]`, `"body":[{"type":"TextBlock","properties":{"value":[9007199254740993]}}]`, 1)
	var card AdaptiveCard
	if err := json.Unmarshal([]byte(input), &card); err != nil {
		t.Fatal(err)
	}
	body := cardContent(card)["body"].([]map[string]any)
	value := body[0]["properties"].(map[string]any)["value"].([]any)
	value[0] = "changed"
	output, err := json.Marshal(card)
	if err != nil || !strings.Contains(string(output), "9007199254740993") {
		t.Fatalf("payload changed after snapshot mutation: %s (%v)", output, err)
	}
}

type embeddedTextBlock struct {
	TextBlock
	values map[string][]string
}

func (b embeddedTextBlock) ToMap() map[string]any {
	return map[string]any{"type": "TextBlock", "values": b.values}
}

func TestCardSnapshotsTypedElementData(t *testing.T) {
	block := embeddedTextBlock{values: map[string][]string{"text": {"original"}}}
	card := Create().Content(block)
	block.values["text"][0] = "changed"
	body := cardContent(card)["body"].([]map[string]any)
	assertJSON(t, body[0], `{"type":"TextBlock","values":{"text":["original"]}}`)
	body[0]["values"].(map[string]any)["text"].([]any)[0] = "changed again"
	assertJSON(t, cardContent(card)["body"], `[{"type":"TextBlock","values":{"text":["original"]}}]`)
}

func TestCardJSONDecodeLimits(t *testing.T) {
	// The message, attachments array, attachment, card content, body array
	// and body object account for six enclosing levels.
	nestedCard := func(depth int) string {
		value := strings.Repeat("[", depth-6) + `"escaped quote: \" and backslash: \\ with brackets []{}"` + strings.Repeat("]", depth-6)
		return strings.Replace(emptyCardJSON, `"body":[]`, `"body":[{"value":`+value+`}]`, 1)
	}
	largest := emptyCardJSON + strings.Repeat(" ", MaxCardJSONBytes-len(emptyCardJSON))
	var card AdaptiveCard
	for _, raw := range []string{largest, nestedCard(maxCardJSONDepth)} {
		if err := card.UnmarshalJSON([]byte(raw)); err != nil {
			t.Fatalf("valid boundary payload rejected: %v", err)
		}
	}
	original, err := card.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		largest + " ",
		nestedCard(maxCardJSONDepth + 1),
		strings.Replace(emptyCardJSON, `"body":[]`, `"body":[null]`, 1),
		strings.Replace(emptyCardJSON, `"actions":[]`, `"actions":[null]`, 1),
	} {
		if err := card.UnmarshalJSON([]byte(raw)); !errors.Is(err, ErrInvalidCard) {
			t.Fatalf("invalid payload error = %v, want ErrInvalidCard", err)
		}
	}
	assertJSON(t, card, string(original))
}

type nestedValueBlock struct {
	TextBlock
	value any
}

func (b nestedValueBlock) ToMap() map[string]any {
	return map[string]any{"type": "TextBlock", "value": b.value}
}

func TestCardJSONMarshalLimits(t *testing.T) {
	base := Create().AddContent(NewTextBlock().SetText(""))
	baseWire, err := base.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	exactTextLen := MaxCardJSONBytes - len(baseWire)
	exactCard := Create().AddContent(NewTextBlock().SetText(strings.Repeat("a", exactTextLen)))
	exactWire, err := json.Marshal(exactCard)
	if err != nil || len(exactWire) != MaxCardJSONBytes {
		t.Fatalf("exact-size card marshal: len=%d err=%v", len(exactWire), err)
	}
	var roundTrip AdaptiveCard
	if err := json.Unmarshal(exactWire, &roundTrip); err != nil {
		t.Fatalf("exact-size card unmarshal failed: %v", err)
	}

	oversized := Create().AddContent(NewTextBlock().SetText(strings.Repeat("a", exactTextLen+1)))
	var validationErr *ValidationError
	if _, err := json.Marshal(oversized); !errors.Is(err, ErrInvalidCard) || !errors.As(err, &validationErr) {
		t.Fatalf("oversized card marshal error = %v, want ValidationError wrapping ErrInvalidCard", err)
	}

	// The message, attachments array, attachment, card content, body array,
	// and body object account for six enclosing levels.
	makeNested := func(depth int) AdaptiveCard {
		var value any = "leaf"
		for range depth - 6 {
			value = []any{value}
		}
		return Create().Content(nestedValueBlock{value: value})
	}
	if wire, err := json.Marshal(makeNested(maxCardJSONDepth)); err != nil {
		t.Fatalf("max-depth card marshal failed: %v", err)
	} else if err := json.Unmarshal(wire, &roundTrip); err != nil {
		t.Fatalf("max-depth card unmarshal failed: %v", err)
	}
	validationErr = nil
	if _, err := json.Marshal(makeNested(maxCardJSONDepth + 1)); !errors.Is(err, ErrInvalidCard) || !errors.As(err, &validationErr) {
		t.Fatalf("too-deep card marshal error = %v, want ValidationError wrapping ErrInvalidCard", err)
	}
}
