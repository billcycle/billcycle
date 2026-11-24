// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package apierr is the vocabulary of errors the API can return.
//
// Services return these; handlers do not translate them. The alternative — each
// handler mapping its service's errors onto status codes — means the same
// condition becomes a 404 in one endpoint and a 400 in another, and nobody
// notices because no single file shows both.
//
// The Code on each error is part of the API contract. Clients branch on it, so
// the string is as much an interface as the JSON field names are: add codes
// freely, never repurpose one.
package apierr

import (
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable, machine-readable identifier for a class of failure.
type Code string

// The codes. Grouped by the status they map to.
const (
	CodeBadRequest   Code = "bad_request"
	CodeValidation   Code = "validation_failed"
	CodeUnauthorized Code = "unauthorized"
	CodeForbidden    Code = "forbidden"
	CodeNotFound     Code = "not_found"
	CodeConflict     Code = "conflict"
	CodeInUse        Code = "in_use"
	CodePinned       Code = "setting_pinned"
	CodeRateLimited  Code = "rate_limited"
	CodeInternal     Code = "internal_error"
	CodeUnavailable  Code = "unavailable"

	// Signing in, each of which the sign-in pages answer in their own way.
	CodeInvalidCredentials     Code = "invalid_credentials" //nolint:gosec // an error code, not a credential
	CodeAccountLocked          Code = "account_locked"
	CodeTemporaryExpired       Code = "temporary_password_expired" //nolint:gosec // an error code, not a credential
	CodeRecentSignInRequired   Code = "recent_sign_in_required"
	CodePasswordChangeRequired Code = "password_change_required" //nolint:gosec // an error code, not a credential
	CodeResetLinkExpired       Code = "reset_link_expired"
	CodeSignInLinkExpired      Code = "sign_in_link_expired"
	CodeTwoStepRequired        Code = "two_step_required"
	CodeTwoStepCodeWrong       Code = "two_step_code_wrong"

	// Setting BillCycle up on its first start.
	CodeSetupClosed Code = "setup_closed"

	// Opening a document from the link in its email.
	CodeLinkExpired Code = "link_expired"

	// Sending a document, which numbers it.
	CodeNumberChanged Code = "number_changed"

	// Agreeing to words that have changed since they were shown.
	CodeWordsChanged Code = "words_changed"

	// Setting a subscription to charge itself while its customer's autopay
	// is off.
	CodeAutopayOff Code = "autopay_off"

	// Staff turning autopay on with a support code the customer reads back:
	// codes Settings does not allow, a customer with nothing for autopay to
	// charge, autopay already on, no address to send the code to, a wrong
	// code, and one that no longer works.
	CodeSupportCodesOff    Code = "support_codes_off"
	CodeNoAutopayMethod    Code = "no_autopay_method"
	CodeAutopayOn          Code = "autopay_on"
	CodeNoOwnerAddress     Code = "no_owner_address"
	CodeSupportCodeWrong   Code = "support_code_wrong"
	CodeSupportCodeExpired Code = "support_code_expired"

	// Staff viewing the portal as a customer sees it.
	CodeViewingOnly Code = "viewing_only"
	CodeViewExpired Code = "view_expired"

	// Something Settings › Customer portal does not let customers do for
	// themselves.
	CodeTurnedOff Code = "turned_off"

	// Paying online, through the payment provider, each of which the paying
	// pages answer in their own way.
	CodePaymentFailed         Code = "payment_failed"
	CodePaymentRequiresAction Code = "payment_requires_action"
	CodeCardDetails           Code = "card_details"

	// Taking in a payment provider's events, which the provider's own
	// dashboard shows beside each delivery, for whoever set its webhook up.
	CodeInvalidSignature Code = "invalid_signature"
	CodeTooLarge         Code = "too_large"
)

// Error is an API-level failure: something a client can be told about.
//
// Wrapped holds the underlying cause. It is never serialised — a client is told
// what went wrong in terms of its own request, and the driver error that
// produced it goes to the log, where it is useful and not a disclosure.
type Error struct {
	Code    Code
	Status  int
	Message string
	Details map[string]any
	Wrapped error
}

func (e *Error) Error() string {
	if e.Wrapped != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Wrapped)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Wrapped }

// WithDetails attaches structured detail to the error, for the cases where a
// sentence is not enough — which field failed validation, what is still
// referencing the row being deleted.
func (e *Error) WithDetails(details map[string]any) *Error {
	e.Details = details
	return e
}

// Wrap attaches the underlying cause, for the log.
func (e *Error) Wrap(err error) *Error {
	e.Wrapped = err
	return e
}

// As returns err as an *Error, and whether it was one.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// BadRequest is a request the server could not act on: malformed JSON, a path
// parameter that is not a number.
func BadRequest(format string, args ...any) *Error {
	return &Error{Code: CodeBadRequest, Status: http.StatusBadRequest, Message: fmt.Sprintf(format, args...)}
}

// Validation is a well-formed request whose contents are not acceptable.
//
// Distinct from BadRequest because the client can act on it differently: a
// validation failure names a field the user can correct, a bad request means
// the client itself is wrong.
func Validation(format string, args ...any) *Error {
	return &Error{Code: CodeValidation, Status: http.StatusUnprocessableEntity, Message: fmt.Sprintf(format, args...)}
}

// Unauthorized means the caller is not authenticated.
func Unauthorized(format string, args ...any) *Error {
	return &Error{Code: CodeUnauthorized, Status: http.StatusUnauthorized, Message: fmt.Sprintf(format, args...)}
}

// Forbidden means the caller is authenticated but not permitted.
func Forbidden(format string, args ...any) *Error {
	return &Error{Code: CodeForbidden, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// NotFound means the addressed resource does not exist.
func NotFound(format string, args ...any) *Error {
	return &Error{Code: CodeNotFound, Status: http.StatusNotFound, Message: fmt.Sprintf(format, args...)}
}

// Conflict means the request collides with existing state — a duplicate name,
// a concurrent modification.
func Conflict(format string, args ...any) *Error {
	return &Error{Code: CodeConflict, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// InUse means the resource cannot be removed because something references it.
//
// Separate from Conflict despite sharing a status: it is the single most common
// failed delete in a system built on inheritance, and a client that can
// recognise it can offer to show what is still pointing at the row.
func InUse(format string, args ...any) *Error {
	return &Error{Code: CodeInUse, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// Pinned means the request would change a setting the server's environment
// decides, which can only be changed there.
//
// Separate from Conflict so that a settings page can say where the setting is
// changed instead, rather than show a collision nobody can resolve from it.
func Pinned(format string, args ...any) *Error {
	return &Error{Code: CodePinned, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// InvalidSignature is a request that does not carry the signature of whom
// it says it is from: a payment provider's event whose signature does not
// check out with the secret this server has for the provider.
//
// Separate from BadRequest so that whoever sets the provider's webhook up
// can tell a secret that does not match from an event that did not parse.
func InvalidSignature(format string, args ...any) *Error {
	return &Error{Code: CodeInvalidSignature, Status: http.StatusBadRequest, Message: fmt.Sprintf(format, args...)}
}

// TooLarge is a request whose body is larger than the endpoint takes.
func TooLarge(format string, args ...any) *Error {
	return &Error{Code: CodeTooLarge, Status: http.StatusRequestEntityTooLarge, Message: fmt.Sprintf(format, args...)}
}

// RateLimited means the caller should slow down.
func RateLimited(format string, args ...any) *Error {
	return &Error{Code: CodeRateLimited, Status: http.StatusTooManyRequests, Message: fmt.Sprintf(format, args...)}
}

// Internal is an unexpected failure.
//
// The message is deliberately fixed and uninformative. Everything worth knowing
// about a 500 belongs in the log, correlated by request ID; putting it in the
// response only tells an unauthenticated caller about the internals.
func Internal(err error) *Error {
	return &Error{
		Code:    CodeInternal,
		Status:  http.StatusInternalServerError,
		Message: "internal error",
		Wrapped: err,
	}
}

// Unavailable means a dependency the request needed is down.
func Unavailable(format string, args ...any) *Error {
	return &Error{Code: CodeUnavailable, Status: http.StatusServiceUnavailable, Message: fmt.Sprintf(format, args...)}
}

// InvalidCredentials is a username and password that do not go together. It
// never says which of the two is wrong: that would tell a guesser which
// usernames exist.
func InvalidCredentials(format string, args ...any) *Error {
	return &Error{Code: CodeInvalidCredentials, Status: http.StatusUnauthorized, Message: fmt.Sprintf(format, args...)}
}

// AccountLocked is an account that takes no password for now, after too many
// wrong ones. Its details say until when, for the page to say so.
func AccountLocked(format string, args ...any) *Error {
	return &Error{Code: CodeAccountLocked, Status: http.StatusLocked, Message: fmt.Sprintf(format, args...)}
}

// TemporaryExpired is a temporary password typed right, but after it stopped
// working: too late, or a second time. Separate from InvalidCredentials, as
// the page then says who can set a new one rather than "try again".
func TemporaryExpired(format string, args ...any) *Error {
	return &Error{Code: CodeTemporaryExpired, Status: http.StatusUnauthorized, Message: fmt.Sprintf(format, args...)}
}

// RecentSignInRequired is a change that needs the password typed lately, in a
// session that has not. The interface asks for it and sends the change again.
func RecentSignInRequired(format string, args ...any) *Error {
	return &Error{Code: CodeRecentSignInRequired, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// PasswordChangeRequired is a session opened with a temporary password, which
// may do nothing until its own password is chosen.
func PasswordChangeRequired(format string, args ...any) *Error {
	return &Error{Code: CodePasswordChangeRequired, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// TwoStepRequired is a session opened with the password alone while
// two-step sign-in is on, which may do nothing until it takes that step:
// type the code from its authenticator app, or set two-step up. Its details
// say which (needs: code or set_up), for the interface to open that page.
func TwoStepRequired(format string, args ...any) *Error {
	return &Error{Code: CodeTwoStepRequired, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// TwoStepCodeWrong is a code from an authenticator app, or a backup code,
// that is not right, typed after the password. It counts towards the
// account's lock, as a wrong password does, and its details say the lock
// (tries and minutes), for the page to say. It ends no session: the code can
// be typed again.
func TwoStepCodeWrong(format string, args ...any) *Error {
	return &Error{Code: CodeTwoStepCodeWrong, Status: http.StatusUnauthorized, Message: fmt.Sprintf(format, args...)}
}

// ResetLinkExpired is a link to choose a new password that no longer works:
// used, too late, or sent before the password last changed. Every way gets
// the one answer, as the page offers to send another whichever it was.
func ResetLinkExpired(format string, args ...any) *Error {
	return &Error{Code: CodeResetLinkExpired, Status: http.StatusGone, Message: fmt.Sprintf(format, args...)}
}

// SignInLinkExpired is a link to sign in to the portal that no longer works:
// used, too late, or never one at all. Its details carry the address it was
// sent to when that is known, for the page to send a new one to in one
// click.
func SignInLinkExpired(format string, args ...any) *Error {
	return &Error{Code: CodeSignInLinkExpired, Status: http.StatusGone, Message: fmt.Sprintf(format, args...)}
}

// SetupClosed is the setup page asked to make the first Admin after its
// window has closed (staff.SetupWindow). The page then says how to open it
// again, rather than showing the refusal on a form nobody can send.
func SetupClosed(format string, args ...any) *Error {
	return &Error{Code: CodeSetupClosed, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// LinkExpired is a link to a document that has run out, or been revoked. The
// page says which document it opened and offers a fresh link to the address
// it was sent to, which its details carry, masked.
func LinkExpired(format string, args ...any) *Error {
	return &Error{Code: CodeLinkExpired, Status: http.StatusGone, Message: fmt.Sprintf(format, args...)}
}

// NumberChanged is a document sent with an email written for a number that is
// no longer the one sending gives: another document took it, or the count was
// raised past it or started again with the year, since the email was
// written. Nothing is sent, and its details carry the number sending gives
// now, so that the send window can write it in and have the email checked
// before it goes.
func NumberChanged(format string, args ...any) *Error {
	return &Error{Code: CodeNumberChanged, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// WordsChanged is an agreement to words that are no longer those the business
// asks agreement to: its Settings, or the card fee, changed while the page
// that showed them was open. Nothing is agreed, and its details carry the
// words as they are now, so that the page can show them and ask again.
func WordsChanged(format string, args ...any) *Error {
	return &Error{Code: CodeWordsChanged, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// AutopayOff is a subscription set to charge itself, or a draft invoice to
// be charged by autopay once sent, while its customer's autopay is off: only
// the customer's agreement turns autopay on, and until it does, each invoice
// is emailed for them to pay. The editor, which offered the switch while
// autopay was on, reads the customer again and shows it off. Its details
// name the field: charge_itself, or the invoice's autopay.
func AutopayOff(format string, args ...any) *Error {
	return &Error{Code: CodeAutopayOff, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// SupportCodesOff is a support code asked for while Settings › Autopay &
// retries does not let staff turn autopay on with one. The page hides the
// way to ask for one then; this answers a page opened before the change.
func SupportCodesOff(format string, args ...any) *Error {
	return &Error{Code: CodeSupportCodesOff, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// NoAutopayMethod is a support code asked for a customer who has saved no
// card or bank account autopay may charge: only the customer saves one, in
// the portal, so there is nothing for the code to turn autopay on with.
func NoAutopayMethod(format string, args ...any) *Error {
	return &Error{Code: CodeNoAutopayMethod, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// AutopayOn is a support code asked for, or entered, for a customer whose
// autopay is on already, as the customer or another member of staff turned
// it on meanwhile.
func AutopayOn(format string, args ...any) *Error {
	return &Error{Code: CodeAutopayOn, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// NoOwnerAddress is a support code asked for a customer with no email
// address: the code goes only to the account owner's address, never to one
// typed by staff, so without one there is nowhere to send it.
func NoOwnerAddress(format string, args ...any) *Error {
	return &Error{Code: CodeNoOwnerAddress, Status: http.StatusConflict, Message: fmt.Sprintf(format, args...)}
}

// SupportCodeWrong is a support code entered that is not the one sent. It
// can be tried again: its details say how many tries are left (tries_left).
func SupportCodeWrong(format string, args ...any) *Error {
	return &Error{Code: CodeSupportCodeWrong, Status: http.StatusUnprocessableEntity, Message: fmt.Sprintf(format, args...)}
}

// SupportCodeExpired is a support code entered when none works: it ran out
// of time or of tries, a newer one ended it, or none was sent. Only a new
// code turns autopay on then, and the page offers to send one.
func SupportCodeExpired(format string, args ...any) *Error {
	return &Error{Code: CodeSupportCodeExpired, Status: http.StatusGone, Message: fmt.Sprintf(format, args...)}
}

// ViewingOnly is a change asked for by staff viewing the portal as a
// customer sees it, which may change nothing: the portal's pages turn their
// controls off while staff look, and this is the answer to one that did not.
func ViewingOnly(format string, args ...any) *Error {
	return &Error{Code: CodeViewingOnly, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// ViewExpired is a view of the portal that was started in admin, at an
// address of its own, and can no longer be opened: it was opened already, or
// was not opened in time.
func ViewExpired(format string, args ...any) *Error {
	return &Error{Code: CodeViewExpired, Status: http.StatusGone, Message: fmt.Sprintf(format, args...)}
}

// TurnedOff is something a customer asked for in the portal that Settings ›
// Customer portal does not let customers do for themselves, though staff can
// do it for them: the portal's pages leave it out, and this is the answer to
// a page opened before it was turned off. Its details name the setting.
func TurnedOff(format string, args ...any) *Error {
	return &Error{Code: CodeTurnedOff, Status: http.StatusForbidden, Message: fmt.Sprintf(format, args...)}
}

// PaymentFailed is a payment the payment provider did not take: the bank
// declined the card, or the payment was called off. Nothing was charged. Its
// message is the bank's answer, and its details carry the provider's code
// for it, for the page to say it plainly, and the try's reference.
func PaymentFailed(format string, args ...any) *Error {
	return &Error{Code: CodePaymentFailed, Status: http.StatusPaymentRequired, Message: fmt.Sprintf(format, args...)}
}

// PaymentRequiresAction is a payment the customer's bank wants them to
// approve before it goes through. Its details carry what the browser opens
// the bank's approval with, which goes to that browser alone, and the try's
// reference, which the page names when it asks again after the approval.
func PaymentRequiresAction(format string, args ...any) *Error {
	return &Error{Code: CodePaymentRequiresAction, Status: http.StatusPaymentRequired, Message: fmt.Sprintf(format, args...)}
}

// CardDetails is a card that the payment provider's field gave but that
// cannot be used as given: its token unknown, used already or too old.
// Nothing was charged, and the card is typed in again.
func CardDetails(format string, args ...any) *Error {
	return &Error{Code: CodeCardDetails, Status: http.StatusUnprocessableEntity, Message: fmt.Sprintf(format, args...)}
}
