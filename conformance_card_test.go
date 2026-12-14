package microsoftteams_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
)

const phpTeamsException = "NotificationChannels\\MicrosoftTeams\\Exceptions\\CouldNotSendNotification"
const phpCardMissingURL = "Webhook url is required. Tried to send a teams notification without a webhook url."

type conformanceCase struct {
	ID           string          `json:"id"`
	Ability      string          `json:"ability"`
	Input        json.RawMessage `json:"input"`
	MockResponse json.RawMessage `json:"mock_response"`
	Expected     json.RawMessage `json:"expected"`
}

func loadConformanceCases(t *testing.T, name string, count int) []conformanceCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "conformance", name))
	if err != nil {
		t.Fatal(err)
	}
	file := decodeConformance[struct{ Cases []conformanceCase }](t, data)
	if len(file.Cases) != count {
		t.Fatalf("%s has %d cases, want %d", name, len(file.Cases), count)
	}
	seen := make(map[string]bool)
	for _, fixture := range file.Cases {
		if seen[fixture.ID] {
			t.Fatalf("duplicate fixture ID %q", fixture.ID)
		}
		seen[fixture.ID] = true
	}
	return file.Cases
}

func decodeConformance[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if !json.Valid(data) {
		t.Fatalf("invalid JSON: %s", data)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return value
}

func assertConformanceJSON(t *testing.T, actual any, expected json.RawMessage) {
	t.Helper()
	data, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeConformance[any](t, data)
	want := decodeConformance[any](t, expected)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON = %s, want %s", data, expected)
	}
}

type cardInput map[string]json.RawMessage

func cardField[T any](t *testing.T, input cardInput, key string) T {
	t.Helper()
	raw, exists := input[key]
	if !exists {
		t.Fatalf("missing input field %q", key)
	}
	delete(input, key)
	return decodeConformance[T](t, raw)
}

type fixtureFact struct {
	Title string `json:"title"`
	Value string `json:"value"`
}

func (f fixtureFact) build() microsoftteams.Fact {
	return microsoftteams.NewFact().SetTitle(f.Title).SetValue(f.Value)
}

type fixtureOpenURL struct {
	Title string  `json:"title"`
	URL   string  `json:"url"`
	Mode  *string `json:"mode"`
	Style *string `json:"style"`
}

func (a fixtureOpenURL) build() microsoftteams.ActionOpenUrl {
	action := microsoftteams.NewActionOpenUrl().SetTitle(a.Title).SetURL(a.URL)
	if a.Mode != nil {
		action = action.SetMode(*a.Mode)
	}
	if a.Style != nil {
		action = action.SetStyle(*a.Style)
	}
	return action
}

func fixtureTextBlocks(texts []string) []microsoftteams.ContentBlock {
	blocks := make([]microsoftteams.ContentBlock, 0, len(texts))
	for _, text := range texts {
		blocks = append(blocks, microsoftteams.NewTextBlock().SetText(text))
	}
	return blocks
}

func TestConformanceCardMatchPHP(t *testing.T) {
	for _, fixture := range loadConformanceCases(t, "card.json", 22) {
		t.Run(fixture.ID, func(t *testing.T) {
			testConformanceCard(t, fixture)
		})
	}
}

func testConformanceCard(t *testing.T, fixture conformanceCase) {
	t.Helper()
	input := decodeConformance[cardInput](t, fixture.Input)
	card := microsoftteams.Create()
	result := make(map[string]any)
	hasPayload := true

	switch fixture.ID {
	case "card:create:default":
		if op := cardField[string](t, input, "op"); op != "create" {
			t.Fatalf("unexpected operation %q", op)
		}
		result["to_not_given"] = card.ToNotGiven()
	case "card:title:basic":
		card = card.Title(cardField[string](t, input, "title"))
	case "card:title:overwrite":
		for _, title := range cardField[[]string](t, input, "titles") {
			card = card.Title(title)
		}
	case "card:title:after-content-overwrites-index-zero":
		card = card.Content(fixtureTextBlocks(cardField[[]string](t, input, "content_first"))...).
			Title(cardField[string](t, input, "title_after"))
	case "card:full-width":
		if cardField[bool](t, input, "full_width") {
			card = card.FullWidth()
		}
	case "card:to:valid":
		hasPayload = false
		card = card.To(cardField[string](t, input, "webhook_url"))
		webhook, ok := card.WebhookURL()
		result["ok"] = ok
		result["webhook_url"] = webhook.ExposeURL()
		result["to_not_given"] = card.ToNotGiven()
	case "card:to:not-given-default":
		hasPayload = false
		webhook := cardField[*string](t, input, "webhook_url")
		if cardField[bool](t, input, "call_to") || webhook != nil {
			t.Fatal("expected null webhook URL and no call to to()")
		}
		result["to_not_given"] = card.ToNotGiven()
	case "card:to:empty-throws", "card:to:null-throws":
		rawURL := ""
		if fixture.ID == "card:to:null-throws" {
			webhook := cardField[*string](t, input, "webhook_url")
			if !cardField[bool](t, input, "call_to") || webhook != nil {
				t.Fatal("expected an explicit call to to() with null")
			}
			// Go takes a string, so PHP null maps to the empty destination.
		} else {
			rawURL = cardField[string](t, input, "webhook_url")
		}
		card = card.To(rawURL)
		var validationErr *microsoftteams.ValidationError
		if err := card.Err(); !errors.As(err, &validationErr) || !errors.Is(err, microsoftteams.ErrMissingWebhookURL) {
			t.Fatalf("card error = %v, want ValidationError wrapping ErrMissingWebhookURL", err)
		}
		// Compare PHP's error category and message with the corresponding Go sentinel.
		result["ok"] = false
		result["exception"] = phpTeamsException
		result["message"] = phpCardMissingURL
		hasPayload = false
	case "card:content:text-block-empty-defaults":
		if block := cardField[string](t, input, "block"); block != "TextBlock" {
			t.Fatalf("unexpected block %q", block)
		}
		cardField[struct{}](t, input, "options")
		block := microsoftteams.NewTextBlock()
		result["block"] = block.ToMap()
		card = card.Content(block)
	case "card:content:text-blocks-defaults":
		card = card.Content(fixtureTextBlocks(cardField[[]string](t, input, "texts"))...)
	case "card:content:text-block-all-options":
		block := microsoftteams.NewTextBlock().
			SetText(cardField[string](t, input, "text")).
			SetColor(cardField[string](t, input, "color")).
			SetWrap(cardField[bool](t, input, "wrap")).
			SetSpacing(cardField[string](t, input, "spacing")).
			SetSeparator(cardField[bool](t, input, "separator")).
			SetFontType(cardField[string](t, input, "fontType")).
			SetSize(cardField[string](t, input, "size")).
			SetWeight(cardField[string](t, input, "weight")).
			SetIsSubtle(cardField[bool](t, input, "isSubtle")).
			SetStyle(cardField[string](t, input, "style")).
			SetHorizontalAlignment(cardField[string](t, input, "horizontalAlignment")).
			SetMaximumLines(cardField[int](t, input, "maxLines"))
		result["block"] = block.ToMap()
		card = card.Content(block)
	case "card:content:icon-minimal", "card:content:icon-all-options":
		name := cardField[string](t, input, "name")
		block := microsoftteams.NewIcon().SetName(name)
		if fixture.ID == "card:content:icon-minimal" {
			card = card.Content(block, microsoftteams.NewIcon().SetName(name))
		} else {
			block = block.SetColor(cardField[string](t, input, "color")).
				SetSpacing(cardField[string](t, input, "spacing")).
				SetSeparator(cardField[bool](t, input, "separator")).
				SetSize(cardField[string](t, input, "size")).
				SetStyle(cardField[string](t, input, "style")).
				SetHorizontalAlignment(cardField[string](t, input, "horizontalAlignment"))
			card = card.Content(block)
		}
		result["block"] = block.ToMap()
	case "card:content:fact-minimal":
		hasPayload = false
		fact := microsoftteams.NewFact().
			SetTitle(cardField[string](t, input, "title")).
			SetValue(cardField[string](t, input, "value"))
		result["fact"] = fact.ToMap()
		result["empty_fact"] = microsoftteams.NewFact().ToMap()
	case "card:content:fact-set-empty", "card:content:fact-set-all-options":
		facts := cardField[[]fixtureFact](t, input, "facts")
		set := microsoftteams.NewFactSet()
		if fixture.ID == "card:content:fact-set-empty" {
			if facts == nil || len(facts) != 0 {
				t.Fatal("expected an empty facts array")
			}
		} else {
			built := make([]microsoftteams.Fact, 0, len(facts))
			for _, fact := range facts {
				built = append(built, fact.build())
			}
			set = set.SetFacts(built...).
				SetSpacing(cardField[string](t, input, "spacing")).
				SetSeparator(cardField[bool](t, input, "separator"))
		}
		result["block"] = set.ToMap()
		card = card.Content(set)
	case "card:content:append-multiple-calls":
		for _, batch := range cardField[[][]string](t, input, "batches") {
			card = card.Content(fixtureTextBlocks(batch)...)
		}
	case "card:actions:open-url-minimal", "card:actions:open-url-all-options":
		action := microsoftteams.NewActionOpenUrl().
			SetTitle(cardField[string](t, input, "title")).
			SetURL(cardField[string](t, input, "url"))
		if fixture.ID == "card:actions:open-url-minimal" {
			result["empty_action"] = microsoftteams.NewActionOpenUrl().ToMap()
		} else {
			action = action.SetMode(cardField[string](t, input, "mode")).
				SetStyle(cardField[string](t, input, "style"))
		}
		result["action"] = action.ToMap()
		card = card.Actions(action)
	case "card:actions:append-multiple-calls":
		for _, batch := range cardField[[][]fixtureOpenURL](t, input, "batches") {
			actions := make([]microsoftteams.Action, 0, len(batch))
			for _, action := range batch {
				actions = append(actions, action.build())
			}
			card = card.Actions(actions...)
		}
	case "card:full:combined-card":
		if scenario := cardField[string](t, input, "scenario"); scenario != "combined" {
			t.Fatalf("unexpected scenario %q", scenario)
		}
		// This fixture names a scenario whose builder arguments live in the PHP generator.
		card = card.Title("Subscription Created").FullWidth().
			Content(
				microsoftteams.NewTextBlock().SetText("You received a **new subscription**.").
					SetSpacing("ExtraLarge").SetSeparator(true).SetHorizontalAlignment("Center").
					SetStyle("Heading").SetFontType("Monospace").SetSize("ExtraLarge").SetWeight("Bolder"),
				microsoftteams.NewIcon().SetName("Alert").SetStyle("Filled").SetColor("Accent"),
				microsoftteams.NewFactSet().SetSpacing("ExtraLarge").SetSeparator(true).SetFacts(
					microsoftteams.NewFact().SetTitle("Plan").SetValue("Starter"),
					microsoftteams.NewFact().SetTitle("Created").SetValue("Today"),
				),
			).
			Actions(microsoftteams.NewActionOpenUrl().SetTitle("View Account").
				SetMode("Primary").SetStyle("Positive").SetURL("https://example.test/accounts/100"))
	default:
		t.Fatalf("unhandled card case %q", fixture.ID)
	}

	for field := range input {
		t.Errorf("unhandled input field %q", field)
	}
	if _, failed := result["exception"]; !failed && card.Err() != nil {
		t.Fatalf("unexpected card error: %v", card.Err())
	}
	if hasPayload {
		expected := decodeConformance[map[string]json.RawMessage](t, fixture.Expected)
		assertConformanceJSON(t, card.ToPayload(), expected["payload"])
		result["payload"] = card.ToPayload()
	}
	assertConformanceJSON(t, result, fixture.Expected)
}
