# Adaptive Cards

Build immutable Microsoft Teams Adaptive Card 1.5 payloads using `AdaptiveCard`, `TextBlock`, `Icon`, `Fact`, `FactSet`, and `ActionOpenUrl` by matching decoded PHP v2.2.2 wire JSON structure.

## Card envelope

`microsoftteams.NewAdaptiveCard()` and `microsoftteams.Create()` return an empty Adaptive Card 1.5 message value. Every builder method returns a modified copy without mutating the receiver, so you can reuse a base card across goroutines.

```go
card := microsoftteams.Create().
	FullWidth().
	Title("Subscription Created").
	Content(
		microsoftteams.NewTextBlock().
			SetText("You received a **new subscription**.").
			SetFontType("Monospace").
			SetWeight("Bolder").
			SetSize("ExtraLarge").
			SetSpacing("ExtraLarge").
			SetStyle("Heading").
			SetHorizontalAlignment("Center").
			SetSeparator(true),
		microsoftteams.NewFactSet().
			SetSpacing("ExtraLarge").
			SetSeparator(true).
			SetFacts(
				microsoftteams.NewFact().SetTitle("Plan").SetValue("Pro"),
				microsoftteams.NewFact().SetTitle("Status").SetValue("Active"),
			),
	).
	Actions(
		microsoftteams.NewActionOpenUrl().
			SetMode("Primary").
			SetStyle("Positive").
			SetTitle("Open Dashboard").
			SetURL("https://example.com/dashboard"),
	)
```

## `Title` placement rule

`AdaptiveCard.Title(text)` writes a six-field heading `TextBlock` (`type`, `wrap: true`, `style: "heading"`, `text`, `weight: "bolder"`, `size: "large"`) directly to `body[0]`.

- Calling `Title` on an empty card inserts it at `body[0]`.
- Calling `Title` twice replaces the previous title.
- Calling `Title` after `Content` overwrites `body[0]`, matching `laravel-notification-channels/microsoft-teams` 2.2.2. Call `Title` before `Content` when you want a heading above your blocks.

## `FullWidth` and `To`

- `card.FullWidth()` sets `attachments[0].content.msteams.width` to `"Full"`. Without `FullWidth()`, the `msteams` key is omitted.
- `card.To(rawURL)` validates `rawURL` with `ParseWebhookURL` and attaches it to the card. If `rawURL` is empty or invalid, `card.Err()` and `card.Validate()` return the validation error and clear any previous destination.
- `card.ToWebhook(u)` attaches a pre-validated `WebhookURL`.
- `card.WebhookURL()`, `card.HasWebhookURL()`, and `card.ToNotGiven()` inspect the destination without mutating the card.

`AdaptiveCard.MarshalJSON()` returns an error wrapping `ErrInvalidCard` when the card has an explicit destination or a destination validation error. Use `ToPayload()` or `ToJSON()` for wire data. Both `AdaptiveCard.MarshalJSON()` and `AdaptiveCard.UnmarshalJSON()` enforce `MaxCardJSONBytes` (1 MiB) and 32 nested objects or arrays, and decoding requires each body and action entry to be an object.

## Content blocks

All unset optional fields on content blocks and actions serialize as JSON `null`, matching PHP's `toArray()` output.

### `TextBlock`

`NewTextBlock()` sets `wrap` to `true` by default (including on a zero-value `TextBlock{}`).

| Method | JSON key | Notes |
| --- | --- | --- |
| `SetText(string)` | `text` | Supports Teams markdown |
| `SetColor(string)` | `color` | `Default`, `Dark`, `Light`, `Accent`, `Good`, `Warning`, `Attention` |
| `SetWrap(bool)` | `wrap` | Defaults to `true` |
| `SetSpacing(string)` | `spacing` | `None`, `Small`, `Default`, `Medium`, `Large`, `ExtraLarge`, `Padding` |
| `SetSeparator(bool)` | `separator` | Adds a divider line above the block |
| `SetFontType(string)` | `fontType` | `Default`, `Monospace` |
| `SetSize(string)` | `size` | `Small`, `Default`, `Medium`, `Large`, `ExtraLarge` |
| `SetWeight(string)` | `weight` | `Lighter`, `Default`, `Bolder` |
| `SetIsSubtle(bool)` | `isSubtle` | Renders subdued text |
| `SetStyle(string)` | `style` | `Default`, `ColumnHeader`, `Heading` |
| `SetHorizontalAlignment(string)` | `horizontalAlignment` | `Left`, `Center`, `Right` |
| `SetMaximumLines(int)` | `maxLines` | Line cap for truncation |

### `Icon`

`NewIcon()` supports `SetName`, `SetColor`, `SetSpacing`, `SetSeparator`, `SetSize`, `SetStyle`, and `SetHorizontalAlignment`.

### `Fact` and `FactSet`

- `NewFact()` supports `SetTitle` and `SetValue`.
- `NewFactSet()` supports `SetFacts(...Fact)`, `AddFact(Fact)`, `SetSpacing`, and `SetSeparator`. Its `facts` key always serializes as a JSON array (`[]` when empty).

## Actions

`NewActionOpenUrl()` builds an `Action.OpenUrl` button with `SetTitle`, `SetMode` (`Primary`, `Secondary`), `SetStyle` (`Default`, `Positive`, `Destructive`), and `SetURL`.

Calling `Content(...)` or `Actions(...)` multiple times appends items in order.
