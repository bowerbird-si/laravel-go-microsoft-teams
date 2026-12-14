package microsoftteams

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
)

const (
	cardContentType = "application/vnd.microsoft.card.adaptive"
	cardSchema      = "http://adaptivecards.io/schemas/adaptive-card.json"
	cardVersion     = "1.5"
)

// AdaptiveCard is the immutable Go equivalent of PHP MicrosoftTeamsAdaptiveCard.
// Its zero value is an empty Adaptive Card 1.5 message.
type AdaptiveCard struct {
	webhookURL WebhookURL
	err        error
	fullWidth  bool
	body       []map[string]any
	actions    []map[string]any
}

// NewAdaptiveCard constructs the default payload, like PHP MicrosoftTeamsAdaptiveCard::__construct().
func NewAdaptiveCard() AdaptiveCard { return AdaptiveCard{} }

// Create constructs the default payload, like PHP MicrosoftTeamsAdaptiveCard::create().
func Create() AdaptiveCard { return NewAdaptiveCard() }

// Title sets or replaces body[0], like PHP MicrosoftTeamsAdaptiveCard::title().
func (c AdaptiveCard) Title(title string) AdaptiveCard {
	heading := map[string]any{
		"type": "TextBlock", "wrap": true, "style": "heading",
		"text": title, "weight": "bolder", "size": "large",
	}
	if len(c.body) == 0 {
		c.body = []map[string]any{heading}
	} else {
		c.body = slices.Clone(c.body)
		c.body[0] = heading
	}
	return c
}

// FullWidth sets the Teams width to Full, like PHP MicrosoftTeamsAdaptiveCard::fullWidth().
func (c AdaptiveCard) FullWidth() AdaptiveCard {
	c.fullWidth = true
	return c
}

// To sets the webhook destination, like PHP MicrosoftTeamsAdaptiveCard::to().
// Invalid input clears the destination and stores the validation error.
func (c AdaptiveCard) To(rawURL string) AdaptiveCard {
	c.webhookURL, c.err = ParseWebhookURL(rawURL)
	return c
}

// ToWebhook sets a parsed destination, like PHP MicrosoftTeamsAdaptiveCard::to().
func (c AdaptiveCard) ToWebhook(u WebhookURL) AdaptiveCard {
	c.webhookURL, c.err = u, nil
	if u.IsZero() {
		c.err = &ValidationError{cause: ErrMissingWebhookURL}
	}
	return c
}

// WebhookURL returns the destination and whether it is set, like PHP
// MicrosoftTeamsAdaptiveCard::getWebhookUrl().
func (c AdaptiveCard) WebhookURL() (WebhookURL, bool) { return c.webhookURL, c.HasWebhookURL() }

// ToNotGiven reports a missing destination, like PHP MicrosoftTeamsAdaptiveCard::toNotGiven().
func (c AdaptiveCard) ToNotGiven() bool { return !c.HasWebhookURL() }

// HasWebhookURL reports whether a destination was supplied through PHP's to() equivalent.
func (c AdaptiveCard) HasWebhookURL() bool { return !c.webhookURL.IsZero() }

// Content appends non-nil blocks, like PHP MicrosoftTeamsAdaptiveCard::content().
func (c AdaptiveCard) Content(blocks ...ContentBlock) AdaptiveCard {
	c.body = slices.Clone(c.body)
	for _, block := range blocks {
		if !isNilBuilder(block) {
			c.body = append(c.body, cloneCardObject(block.ToMap()))
		}
	}
	return c
}

// AddContent appends one block, like PHP MicrosoftTeamsAdaptiveCard::content().
func (c AdaptiveCard) AddContent(block ContentBlock) AdaptiveCard { return c.Content(block) }

// Actions appends non-nil actions, like PHP MicrosoftTeamsAdaptiveCard::actions().
func (c AdaptiveCard) Actions(actions ...Action) AdaptiveCard {
	c.actions = slices.Clone(c.actions)
	for _, action := range actions {
		if !isNilBuilder(action) {
			c.actions = append(c.actions, cloneCardObject(action.ToMap()))
		}
	}
	return c
}

// AddAction appends one action, like PHP MicrosoftTeamsAdaptiveCard::actions().
func (c AdaptiveCard) AddAction(action Action) AdaptiveCard { return c.Actions(action) }

func isNilBuilder(value any) bool {
	v := reflect.ValueOf(value)
	return !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil()
}

// Err returns any error from setting the destination with To or ToWebhook.
func (c AdaptiveCard) Err() error { return c.err }

// Validate checks the card's destination override. Cards with no override can
// be sent to a destination supplied by the caller.
func (c AdaptiveCard) Validate() error { return c.Err() }

// ToPayload returns a defensive copy of the wire payload, like PHP
// MicrosoftTeamsAdaptiveCard::toArray().
func (c AdaptiveCard) ToPayload() map[string]any {
	content := map[string]any{
		"$schema": cardSchema,
		"type":    "AdaptiveCard",
		"version": cardVersion,
		"body":    cloneCardObjects(c.body),
		"actions": cloneCardObjects(c.actions),
	}
	if c.fullWidth {
		content["msteams"] = map[string]any{"width": "Full"}
	}
	return map[string]any{
		"type": "message",
		"attachments": []map[string]any{{
			"contentType": cardContentType,
			"contentUrl":  nil,
			"content":     content,
		}},
	}
}

// MarshalJSON encodes only the wire payload from PHP MicrosoftTeamsAdaptiveCard::toArray().
func (c AdaptiveCard) MarshalJSON() ([]byte, error) { return json.Marshal(c.ToPayload()) }

// UnmarshalJSON restores the wire payload from PHP MicrosoftTeamsAdaptiveCard::toArray().
// A successful decode clears any previous delivery destination.
func (c *AdaptiveCard) UnmarshalJSON(data []byte) error {
	var payload struct {
		Type        string `json:"type"`
		Attachments []struct {
			ContentType string `json:"contentType"`
			ContentURL  any    `json:"contentUrl"`
			Content     struct {
				Schema  string           `json:"$schema"`
				Type    string           `json:"type"`
				Version string           `json:"version"`
				Body    []map[string]any `json:"body"`
				Actions []map[string]any `json:"actions"`
				Teams   *struct {
					Width string `json:"width"`
				} `json:"msteams"`
			} `json:"content"`
		} `json:"attachments"`
	}
	if !json.Valid(data) {
		return &ValidationError{cause: ErrInvalidCard}
	}
	reader := json.NewDecoder(bytes.NewReader(data))
	reader.UseNumber()
	reader.DisallowUnknownFields()
	if err := reader.Decode(&payload); err != nil || payload.Type != "message" || len(payload.Attachments) != 1 {
		return &ValidationError{cause: ErrInvalidCard}
	}
	attachment := payload.Attachments[0]
	content := attachment.Content
	if attachment.ContentType != cardContentType || attachment.ContentURL != nil ||
		content.Schema != cardSchema || content.Type != "AdaptiveCard" || content.Version != cardVersion ||
		content.Body == nil || content.Actions == nil || content.Teams != nil && content.Teams.Width != "Full" {
		return &ValidationError{cause: ErrInvalidCard}
	}
	*c = AdaptiveCard{
		fullWidth: content.Teams != nil,
		body:      content.Body,
		actions:   content.Actions,
	}
	return nil
}

// String summarizes the card with a redacted destination.
func (c AdaptiveCard) String() string { return "AdaptiveCard(" + c.webhookURL.String() + ")" }

// GoString summarizes the card for Go-syntax formatting.
func (c AdaptiveCard) GoString() string { return c.String() }

// Format writes the safe card summary for every fmt verb.
func (c AdaptiveCard) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(c.String())) }

// LogValue returns the safe card summary for structured logging.
func (c AdaptiveCard) LogValue() slog.Value { return slog.StringValue(c.String()) }

func cloneCardObjects(objects []map[string]any) []map[string]any {
	cloned := make([]map[string]any, len(objects))
	for i, object := range objects {
		cloned[i] = cloneCardObject(object)
	}
	return cloned
}

func cloneCardObject(object map[string]any) map[string]any {
	if object == nil {
		return nil
	}
	cloned := make(map[string]any, len(object))
	for key, value := range object {
		cloned[key] = cloneCardValue(value)
	}
	return cloned
}

func cloneCardValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return cloneCardObject(v)
	case []any:
		cloned := make([]any, len(v))
		for i, item := range v {
			cloned[i] = cloneCardValue(item)
		}
		return cloned
	case []map[string]any:
		return cloneCardObjects(v)
	default:
		return v
	}
}
