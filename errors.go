package microsoftteams

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrMissingWebhookURL matches PHP CouldNotSendNotification::microsoftTeamsWebhookUrlMissing().
	ErrMissingWebhookURL = errors.New("microsoftteams: missing webhook URL")
	// ErrInvalidWebhookURL indicates an invalid or unsafe webhook URL.
	ErrInvalidWebhookURL = errors.New("microsoftteams: invalid webhook URL")
	// ErrDisallowedHost indicates a webhook host outside the client's allowlist.
	ErrDisallowedHost = errors.New("microsoftteams: disallowed webhook host")
	// ErrInvalidCard indicates a malformed Adaptive Card or raw payload.
	ErrInvalidCard = errors.New("microsoftteams: invalid card payload")
	// ErrHTTPError matches PHP CouldNotSendNotification::microsoftTeamsRespondedWithAnError().
	ErrHTTPError = errors.New("microsoftteams: HTTP error")
	// ErrCommunication matches PHP CouldNotSendNotification::couldNotCommunicateWithMicrosoftTeams().
	ErrCommunication = errors.New("microsoftteams: communication error")
	// ErrResponseTooLarge indicates a successful reply larger than [MaxResponseBytes].
	ErrResponseTooLarge = errors.New("microsoftteams: response exceeded size limit")
)

// ValidationError reports invalid input before sending a request.
type ValidationError struct {
	cause error
}

// Error returns a fixed validation diagnostic.
func (e *ValidationError) Error() string { return e.cause.Error() }

// Unwrap returns the underlying validation sentinel.
func (e *ValidationError) Unwrap() error { return e.cause }

// WebhookURLError reports a rejected webhook URL without retaining the input.
type WebhookURLError struct {
	reason string
}

// Error returns a fixed reason for rejecting the URL.
func (e *WebhookURLError) Error() string {
	if e.reason == "" {
		return ErrInvalidWebhookURL.Error()
	}
	return ErrInvalidWebhookURL.Error() + ": " + e.reason
}

// Unwrap returns [ErrInvalidWebhookURL].
func (*WebhookURLError) Unwrap() error { return ErrInvalidWebhookURL }

// HTTPError corresponds to PHP CouldNotSendNotification::microsoftTeamsRespondedWithAnError().
type HTTPError struct {
	// StatusCode is the HTTP status returned by Teams.
	StatusCode int
	// Description is the sanitized peer message.
	Description string
	// RetryAfter is the bounded delay from the Retry-After header.
	RetryAfter time.Duration
	// HasRetryAfter indicates that RetryAfter came from a valid header.
	HasRetryAfter bool
}

// Error formats the status and safe description using the PHP error message.
func (e *HTTPError) Error() string {
	description := SanitizePeerMessage(e.Description, WebhookURL{})
	return fmt.Sprintf("Microsoft Teams responded with an error `%d - %s`", e.StatusCode, description)
}

// Unwrap returns [ErrHTTPError].
func (*HTTPError) Unwrap() error { return ErrHTTPError }

// CommunicationError corresponds to PHP CouldNotSendNotification::couldNotCommunicateWithMicrosoftTeams().
type CommunicationError struct {
	// Message is the sanitized transport diagnostic.
	Message string
	cause   error
}

// Error formats the safe communication diagnostic.
func (e *CommunicationError) Error() string {
	return fmt.Sprintf("The communication with Microsoft Teams failed. `%s`", SanitizeTransportMessage(e.Message, WebhookURL{}))
}

// Unwrap returns a context cancellation or deadline sentinel when available.
func (e *CommunicationError) Unwrap() error { return e.cause }

// Is reports whether target is [ErrCommunication].
func (*CommunicationError) Is(target error) bool { return target == ErrCommunication }
