// Package domain holds qits-network-access's domain model, validation,
// WireGuard config rendering, tunnel address allocation, peer registry, and
// private edge store.
package domain

import "errors"

// ErrorKind maps a domain refusal to an HTTP status code.
type ErrorKind int

const (
	KindBadRequest ErrorKind = iota + 1
	KindForbidden
	KindNotFound
	KindConflict
	KindUnavailable
)

// Error is a domain refusal turned into an HTTP status and JSON ErrorBody.
// Message never carries a WireGuard key.
type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
	// Reason tells the conflicts of a new device apart, as one of the codes below. Only the enrollment
	// for qits-idp answers it as the code; the others keep the answer they had.
	Reason string
}

func (e *Error) Error() string { return e.Message }

// WithCode returns a copy of e carrying the machine-readable code.
func (e *Error) WithCode(code string) *Error {
	return &Error{Kind: e.Kind, Code: code, Message: e.Message, Reason: e.Reason}
}

func BadRequest(msg string) *Error  { return &Error{Kind: KindBadRequest, Message: msg} }
func Forbidden(msg string) *Error   { return &Error{Kind: KindForbidden, Message: msg} }
func NotFound(msg string) *Error    { return &Error{Kind: KindNotFound, Message: msg} }
func Conflict(msg string) *Error    { return &Error{Kind: KindConflict, Message: msg} }
func Unavailable(msg string) *Error { return &Error{Kind: KindUnavailable, Message: msg} }

// AsError extracts a *Error from err, if present.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// Machine-readable conflict/unavailability error codes (qits-4229).
const (
	CodeTaken       = "taken"
	CodeNotEnrolled = "not-enrolled"
	CodeNoEdge      = "no-edge"
	CodeOtherDevice = "other-device" // the token is that of a phone, which adds no other device (qits-5348)
)

// The conflicts of an enrollment for qits-idp (qits-5479).
const (
	CodeNameTaken = "name-taken" // the owner has another active device of this name
	CodeKeyTaken  = "key-taken"  // the key is another owner's, or a node's
	CodeFull      = "full"       // no tunnel address is free
	CodeRevoked   = "revoked"    // this device was enrolled for this owner, and then taken away
)

func conflictOf(reason, msg string) *Error {
	return &Error{Kind: KindConflict, Message: msg, Reason: reason}
}
