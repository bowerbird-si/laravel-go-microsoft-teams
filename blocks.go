package microsoftteams

import (
	"encoding/json"
	"slices"
)

// ContentBlock is an Adaptive Card body element, corresponding to PHP ContentBlocks.
type ContentBlock interface {
	contentBlock()
	// ToMap returns a defensive copy of the PHP toArray() payload.
	ToMap() map[string]any
}

// Action is an Adaptive Card action, corresponding to PHP Actions.
type Action interface {
	action()
	// ToMap returns a defensive copy of the PHP toArray() payload.
	ToMap() map[string]any
}

// property converts an unset field to a JSON null without exposing its pointer.
func property[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}

// TextBlock is the immutable equivalent of PHP TextBlock.
type TextBlock struct {
	text                *string
	spacing             *string
	separator           *bool
	horizontalAlignment *string
	maxLines            *int
	style               *string
	fontType            *string
	size                *string
	weight              *string
	isSubtle            *bool
	color               *string
	noWrap              bool
}

// NewTextBlock constructs an empty TextBlock, like PHP TextBlock::create().
func NewTextBlock() TextBlock { return TextBlock{} }

func (TextBlock) contentBlock() {}

// SetText sets the text property, like PHP TextBlock::setText().
func (b TextBlock) SetText(value string) TextBlock {
	b.text = &value
	return b
}

// SetSpacing sets the spacing property, like PHP TextBlock::setSpacing().
func (b TextBlock) SetSpacing(value string) TextBlock {
	b.spacing = &value
	return b
}

// SetSeparator sets the separator property, like PHP TextBlock::setSeparator().
func (b TextBlock) SetSeparator(value bool) TextBlock {
	b.separator = &value
	return b
}

// SetHorizontalAlignment sets the horizontalAlignment property, like PHP TextBlock::setHorizontalAlignment().
func (b TextBlock) SetHorizontalAlignment(value string) TextBlock {
	b.horizontalAlignment = &value
	return b
}

// SetMaximumLines sets the maxLines property, like PHP TextBlock::setMaximumLines().
func (b TextBlock) SetMaximumLines(value int) TextBlock {
	b.maxLines = &value
	return b
}

// SetStyle sets the style property, like PHP TextBlock::setStyle().
func (b TextBlock) SetStyle(value string) TextBlock {
	b.style = &value
	return b
}

// SetFontType sets the fontType property, like PHP TextBlock::setFontType().
func (b TextBlock) SetFontType(value string) TextBlock {
	b.fontType = &value
	return b
}

// SetSize sets the size property, like PHP TextBlock::setSize().
func (b TextBlock) SetSize(value string) TextBlock {
	b.size = &value
	return b
}

// SetWeight sets the weight property, like PHP TextBlock::setWeight().
func (b TextBlock) SetWeight(value string) TextBlock {
	b.weight = &value
	return b
}

// SetIsSubtle sets the isSubtle property, like PHP TextBlock::setIsSubtle().
func (b TextBlock) SetIsSubtle(value bool) TextBlock {
	b.isSubtle = &value
	return b
}

// SetColor sets the color property, like PHP TextBlock::setColor().
func (b TextBlock) SetColor(value string) TextBlock {
	b.color = &value
	return b
}

// SetWrap sets the wrap property, like PHP TextBlock::setWrap().
func (b TextBlock) SetWrap(value bool) TextBlock {
	b.noWrap = !value
	return b
}

// ToMap returns the properties from PHP TextBlock::toArray().
func (b TextBlock) ToMap() map[string]any {
	return map[string]any{
		"type":                "TextBlock",
		"text":                property(b.text),
		"spacing":             property(b.spacing),
		"separator":           property(b.separator),
		"horizontalAlignment": property(b.horizontalAlignment),
		"maxLines":            property(b.maxLines),
		"style":               property(b.style),
		"fontType":            property(b.fontType),
		"size":                property(b.size),
		"weight":              property(b.weight),
		"isSubtle":            property(b.isSubtle),
		"color":               property(b.color),
		"wrap":                !b.noWrap,
	}
}

// MarshalJSON encodes the properties from PHP TextBlock::toArray().
func (b TextBlock) MarshalJSON() ([]byte, error) { return json.Marshal(b.ToMap()) }

// Icon is the immutable equivalent of PHP Icon.
type Icon struct {
	name                *string
	spacing             *string
	separator           *bool
	horizontalAlignment *string
	style               *string
	color               *string
	size                *string
}

// NewIcon constructs an empty Icon, like PHP Icon::create().
func NewIcon() Icon { return Icon{} }

func (Icon) contentBlock() {}

// SetName sets the name property, like PHP Icon::setName().
func (b Icon) SetName(value string) Icon {
	b.name = &value
	return b
}

// SetSpacing sets the spacing property, like PHP Icon::setSpacing().
func (b Icon) SetSpacing(value string) Icon {
	b.spacing = &value
	return b
}

// SetSeparator sets the separator property, like PHP Icon::setSeparator().
func (b Icon) SetSeparator(value bool) Icon {
	b.separator = &value
	return b
}

// SetHorizontalAlignment sets the horizontalAlignment property, like PHP Icon::setHorizontalAlignment().
func (b Icon) SetHorizontalAlignment(value string) Icon {
	b.horizontalAlignment = &value
	return b
}

// SetStyle sets the style property, like PHP Icon::setStyle().
func (b Icon) SetStyle(value string) Icon {
	b.style = &value
	return b
}

// SetColor sets the color property, like PHP Icon::setColor().
func (b Icon) SetColor(value string) Icon {
	b.color = &value
	return b
}

// SetSize sets the size property, like PHP Icon::setSize().
func (b Icon) SetSize(value string) Icon {
	b.size = &value
	return b
}

// ToMap returns the properties from PHP Icon::toArray().
func (b Icon) ToMap() map[string]any {
	return map[string]any{
		"type":                "Icon",
		"name":                property(b.name),
		"spacing":             property(b.spacing),
		"separator":           property(b.separator),
		"horizontalAlignment": property(b.horizontalAlignment),
		"style":               property(b.style),
		"color":               property(b.color),
		"size":                property(b.size),
	}
}

// MarshalJSON encodes the properties from PHP Icon::toArray().
func (b Icon) MarshalJSON() ([]byte, error) { return json.Marshal(b.ToMap()) }

// Fact is the immutable equivalent of PHP Fact.
type Fact struct {
	title *string
	value *string
}

// NewFact constructs an empty Fact, like PHP Fact::create().
func NewFact() Fact { return Fact{} }

// SetTitle sets the title property, like PHP Fact::setTitle().
func (b Fact) SetTitle(value string) Fact {
	b.title = &value
	return b
}

// SetValue sets the value property, like PHP Fact::setValue().
func (b Fact) SetValue(value string) Fact {
	b.value = &value
	return b
}

// ToMap returns the properties from PHP Fact::toArray().
func (b Fact) ToMap() map[string]any {
	return map[string]any{
		"title": property(b.title),
		"value": property(b.value),
	}
}

// MarshalJSON encodes the properties from PHP Fact::toArray().
func (b Fact) MarshalJSON() ([]byte, error) { return json.Marshal(b.ToMap()) }

// FactSet is the immutable equivalent of PHP FactSet.
type FactSet struct {
	spacing   *string
	facts     []Fact
	separator *bool
}

// NewFactSet constructs an empty FactSet, like PHP FactSet::create().
func NewFactSet() FactSet { return FactSet{} }

func (FactSet) contentBlock() {}

// SetSpacing sets the spacing property, like PHP FactSet::setSpacing().
func (b FactSet) SetSpacing(value string) FactSet {
	b.spacing = &value
	return b
}

// SetFacts sets the facts property, like PHP FactSet::setFacts().
func (b FactSet) SetFacts(facts ...Fact) FactSet {
	b.facts = slices.Clone(facts)
	return b
}

// AddFact appends one fact to the list set by PHP FactSet::setFacts().
func (b FactSet) AddFact(fact Fact) FactSet {
	b.facts = append(slices.Clone(b.facts), fact)
	return b
}

// SetSeparator sets the separator property, like PHP FactSet::setSeparator().
func (b FactSet) SetSeparator(value bool) FactSet {
	b.separator = &value
	return b
}

// ToMap returns the properties from PHP FactSet::toArray().
func (b FactSet) ToMap() map[string]any {
	facts := make([]map[string]any, len(b.facts))
	for i, fact := range b.facts {
		facts[i] = fact.ToMap()
	}
	return map[string]any{
		"type":      "FactSet",
		"spacing":   property(b.spacing),
		"facts":     facts,
		"separator": property(b.separator),
	}
}

// MarshalJSON encodes the properties from PHP FactSet::toArray().
func (b FactSet) MarshalJSON() ([]byte, error) { return json.Marshal(b.ToMap()) }

// ActionOpenUrl is the immutable equivalent of PHP ActionOpenUrl.
type ActionOpenUrl struct {
	title *string
	mode  *string
	style *string
	url   *string
}

// NewActionOpenUrl constructs an empty ActionOpenUrl, like PHP ActionOpenUrl::create().
func NewActionOpenUrl() ActionOpenUrl { return ActionOpenUrl{} }

func (ActionOpenUrl) action() {}

// SetTitle sets the title property, like PHP ActionOpenUrl::setTitle().
func (b ActionOpenUrl) SetTitle(value string) ActionOpenUrl {
	b.title = &value
	return b
}

// SetMode sets the mode property, like PHP ActionOpenUrl::setMode().
func (b ActionOpenUrl) SetMode(value string) ActionOpenUrl {
	b.mode = &value
	return b
}

// SetStyle sets the style property, like PHP ActionOpenUrl::setStyle().
func (b ActionOpenUrl) SetStyle(value string) ActionOpenUrl {
	b.style = &value
	return b
}

// SetURL sets the url property, like PHP ActionOpenUrl::setUrl().
func (b ActionOpenUrl) SetURL(value string) ActionOpenUrl {
	b.url = &value
	return b
}

// ToMap returns the properties from PHP ActionOpenUrl::toArray().
func (b ActionOpenUrl) ToMap() map[string]any {
	return map[string]any{
		"type":  "Action.OpenUrl",
		"title": property(b.title),
		"mode":  property(b.mode),
		"style": property(b.style),
		"url":   property(b.url),
	}
}

// MarshalJSON encodes the properties from PHP ActionOpenUrl::toArray().
func (b ActionOpenUrl) MarshalJSON() ([]byte, error) { return json.Marshal(b.ToMap()) }
