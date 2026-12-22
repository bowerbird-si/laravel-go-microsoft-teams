package microsoftteamstest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
)

// Record is a snapshot of a call to the Go equivalent of PHP MicrosoftTeams::send().
type Record struct {
	// WebhookURL is the validated destination.
	WebhookURL microsoftteams.WebhookURL
	// Card is the original card snapshot for Send, or nil for SendRaw.
	Card *microsoftteams.AdaptiveCard
	// Payload contains a copy of the wire payload.
	Payload map[string]any
}

// Fake records sends without network I/O, similar to PHP Http::fake().
// Its zero value returns HTTP 200 and is ready to use.
type Fake struct {
	mu     sync.Mutex
	sent   []Record
	status int
	body   []byte
	err    error
}

var _ microsoftteams.Sender = (*Fake)(nil)

// New constructs an empty recording fake, similar to PHP Http::fake().
func New() *Fake { return &Fake{} }

// IsMicrosoftTeamsTestFake identifies the sender as a test fake.
func (*Fake) IsMicrosoftTeamsTestFake() bool { return true }

// Send records an Adaptive Card and returns the scripted result.
func (f *Fake) Send(ctx context.Context, webhookURL microsoftteams.WebhookURL, card microsoftteams.AdaptiveCard) (*microsoftteams.SendResult, error) {
	if err := card.Validate(); err != nil {
		return nil, err
	}
	return f.record(ctx, Record{WebhookURL: webhookURL, Card: &card, Payload: card.ToPayload()})
}

// SendRaw records a snapshot of the raw wire payload and returns the scripted result.
// Payloads that cannot round-trip through JSON are copied as Go values.
func (f *Fake) SendRaw(ctx context.Context, webhookURL microsoftteams.WebhookURL, payload map[string]any) (*microsoftteams.SendResult, error) {
	return f.record(ctx, Record{WebhookURL: webhookURL, Payload: payload})
}

func (f *Fake) record(ctx context.Context, record Record) (*microsoftteams.SendResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if record.WebhookURL.IsZero() {
		return nil, microsoftteams.ErrMissingWebhookURL
	}
	if record.Payload == nil {
		return nil, microsoftteams.ErrInvalidCard
	}
	if record.Card == nil {
		record.Payload = snapshotRawPayload(record.Payload)
	} else {
		record.Payload = clonePayload(record.Payload)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, record)
	if f.err != nil {
		return nil, f.err
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	return &microsoftteams.SendResult{StatusCode: status, Body: bytes.Clone(f.body)}, nil
}

// RespondWith scripts the response returned by subsequent sends, like a PHP
// Http::fake() response. It clears any scripted failure.
func (f *Fake) RespondWith(status int, body []byte) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body, f.err = status, bytes.Clone(body), nil
	return f
}

// FailWith scripts an error returned by subsequent sends.
func (f *Fake) FailWith(err error) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
	return f
}

// Sent returns defensive copies of all recorded sends in order.
func (f *Fake) Sent() []Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	records := make([]Record, len(f.sent))
	for i, record := range f.sent {
		if record.Card != nil {
			card := *record.Card
			record.Card = &card
		}
		record.Payload = clonePayload(record.Payload)
		records[i] = record
	}
	return records
}

// Count returns the number of recorded sends.
func (f *Fake) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

// AssertSent requires a send matching all supplied predicates, like PHP Http::assertSent().
func (f *Fake) AssertSent(t testing.TB, predicates ...func(Record) bool) {
	t.Helper()
	records := f.Sent()
	for _, record := range records {
		if matches(record, predicates) {
			return
		}
	}
	t.Fatalf("microsoftteamstest: no matching send (%d recorded)", len(records))
}

func matches(record Record, predicates []func(Record) bool) bool {
	for _, predicate := range predicates {
		if predicate != nil && !predicate(record) {
			return false
		}
	}
	return true
}

// AssertSentCount requires exactly count recorded sends, like PHP Http::assertSentCount().
func (f *Fake) AssertSentCount(t testing.TB, count int) {
	t.Helper()
	if got := f.Count(); got != count {
		t.Fatalf("microsoftteamstest: got %d sends, want %d", got, count)
	}
}

// AssertNothingSent requires no recorded sends, like PHP Http::assertNothingSent().
func (f *Fake) AssertNothingSent(t testing.TB) {
	t.Helper()
	f.AssertSentCount(t, 0)
}

// Reset clears recorded sends and scripted responses and failures.
func (f *Fake) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.status, f.body, f.err = nil, 0, nil, nil
}

// String summarizes the fake without showing its records or response.
func (f *Fake) String() string {
	if f == nil {
		return "microsoftteamstest.Fake(<nil>)"
	}
	return fmt.Sprintf("microsoftteamstest.Fake{sent:%d}", f.Count())
}

// GoString summarizes the fake for Go-syntax formatting.
func (f *Fake) GoString() string { return f.String() }

// Format writes the safe fake summary for every fmt verb.
func (f *Fake) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte(f.String())) }

// LogValue returns the safe fake summary for structured logging.
func (f *Fake) LogValue() slog.Value { return slog.StringValue(f.String()) }

func snapshotRawPayload(payload map[string]any) map[string]any {
	if data, err := json.Marshal(payload); err == nil {
		var snapshot map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if decoder.Decode(&snapshot) == nil && snapshot != nil {
			return snapshot
		}
	}
	return clonePayload(payload)
}

type reference struct {
	typ    reflect.Type
	ptr    uintptr
	length int
}

func clonePayload(payload map[string]any) map[string]any {
	return cloneValue(reflect.ValueOf(payload), make(map[reference]reflect.Value)).Interface().(map[string]any)
}

// Use reflection to preserve concrete Go types in raw JSON payloads and to
// avoid sharing mutable maps, slices or pointers across recorded snapshots.
func cloneValue(value reflect.Value, seen map[reference]reflect.Value) reflect.Value {
	typ := value.Type()
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		out := reflect.New(typ).Elem()
		out.Set(cloneValue(value.Elem(), seen))
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		key := reference{typ: typ, ptr: value.Pointer()}
		if prior, ok := seen[key]; ok {
			return prior
		}
		out := reflect.MakeMapWithSize(typ, value.Len())
		seen[key] = out
		iter := value.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), cloneValue(iter.Value(), seen))
		}
		return out
	case reflect.Slice:
		if value.IsNil() {
			return value
		}
		key := reference{typ: typ, ptr: value.Pointer(), length: value.Len()}
		if prior, ok := seen[key]; ok {
			return prior
		}
		out := reflect.MakeSlice(typ, value.Len(), value.Len())
		seen[key] = out
		cloneElements(out, value, seen)
		return out
	case reflect.Array:
		out := reflect.New(typ).Elem()
		cloneElements(out, value, seen)
		return out
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		key := reference{typ: typ, ptr: value.Pointer()}
		if prior, ok := seen[key]; ok {
			return prior
		}
		out := reflect.New(typ.Elem()).Convert(typ)
		seen[key] = out
		out.Elem().Set(cloneValue(value.Elem(), seen))
		return out
	case reflect.Struct:
		out := reflect.New(typ).Elem()
		out.Set(value)
		for i := range value.NumField() {
			if out.Field(i).CanSet() {
				out.Field(i).Set(cloneValue(value.Field(i), seen))
			}
		}
		return out
	default:
		return value
	}
}

func cloneElements(out, value reflect.Value, seen map[reference]reflect.Value) {
	for i := range value.Len() {
		out.Index(i).Set(cloneValue(value.Index(i), seen))
	}
}
