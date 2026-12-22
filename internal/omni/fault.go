package omni

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Code is the stable, machine-readable class of a failure.
type Code string

// The failure codes. A caller branches on these; Message and Hint are for reading.
const (
	CodeNotFound    Code = "not_found"
	CodeAmbiguous   Code = "ambiguous"
	CodeInvalid     Code = "invalid_argument"
	CodeTimeout     Code = "timeout"
	CodeCancelled   Code = "cancelled"
	CodeRefused     Code = "refused"
	CodePartial     Code = "partial"
	CodeUnavailable Code = "unavailable"
	CodeInternal    Code = "internal"
)

// Fault is the one failure shape: a top-level tool error and a per-item batch
// error are both a Fault. Hint is one short imperative sentence naming the next
// step. Fault is also an error, so Go callers keep errors.Is/As.
type Fault struct {
	Code    Code   `json:"code" jsonschema:"not_found, ambiguous, invalid_argument, timeout, cancelled, refused, partial (a write that may have half-applied), unavailable (OmniFocus not running or not allowed: tell the user) or internal"`
	Message string `json:"message"`
	Hint    string `json:"hint" jsonschema:"the next step, one short sentence"`

	cause error
}

func (f *Fault) Error() string { return f.Message }

// Unwrap keeps the underlying cause (a context error, a runner error) reachable.
func (f *Fault) Unwrap() error { return f.cause }

// UnmarshalJSON reads a fault a script reported: {code, message} plus an
// optional object (what was not found: task, project, tag, folder) and an
// optional hint where the script knows the reason better than the table. A
// missing hint comes from hintFor, so scripts never own the wording of a hint
// they have no special knowledge of. An unknown or missing code is internal and
// an empty message gets a default, so a caller never sees a blank fault.
func (f *Fault) UnmarshalJSON(b []byte) error {
	var w struct {
		Code    Code   `json:"code"`
		Message string `json:"message"`
		Hint    string `json:"hint"`
		Object  string `json:"object"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	if !knownCodes[w.Code] {
		w.Code = CodeInternal
	}
	if strings.TrimSpace(w.Message) == "" {
		w.Message = "OmniFocus reported a failure without a message"
	}
	if w.Hint == "" {
		w.Hint = hintFor(w.Code, w.Object)
	}
	*f = Fault{Code: w.Code, Message: w.Message, Hint: w.Hint}
	return nil
}

// knownCodes are the codes a script may report; anything else is internal.
var knownCodes = map[Code]bool{
	CodeNotFound: true, CodeAmbiguous: true, CodeInvalid: true, CodeTimeout: true, CodeCancelled: true,
	CodeRefused: true, CodePartial: true, CodeUnavailable: true, CodeInternal: true,
}

// hintFor is the one table of default hints. object names what a not_found
// refers to ("task", "parent task", "project", "tag", "folder").
func hintFor(c Code, object string) string {
	switch c {
	case CodeNotFound:
		switch strings.TrimPrefix(object, "parent ") {
		case "task":
			return "list_tasks to find the id."
		case "project":
			return "list_projects to find the id."
		case "tag":
			return "list_tags to find the id."
		case "folder":
			return "list_folders to find the id."
		}
		return "List the objects to find the id."
	case CodeAmbiguous:
		return "Pass the tag id instead of the name."
	case CodeInvalid:
		return "Fix the argument named in the message and call again."
	case CodeTimeout:
		return "Narrow the filters or set a limit; retry later."
	case CodeCancelled:
		return "Call again if the result is still needed."
	case CodeRefused:
		return "Change what blocks it (see the message), or drop it instead."
	case CodePartial:
		return "List the affected objects before retrying; part of the batch may have been applied."
	case CodeUnavailable:
		return "Make OmniFocus available, then retry."
	}
	return "Retry once; if it persists, report the message."
}

// faultf builds a Fault whose hint comes from the table; %w operands stay reachable.
func faultf(code Code, object, format string, args ...any) *Fault {
	err := fmt.Errorf(format, args...)
	return &Fault{Code: code, Message: err.Error(), Hint: hintFor(code, object), cause: errors.Unwrap(err)}
}

// InvalidArgument marks a validation failure as invalid_argument. An error that
// is just a Fault, alone or wrapped, keeps that code (an unknown or ambiguous
// tag found while validating); several causes joined are invalid_argument.
// It returns nil for nil.
func InvalidArgument(err error) error {
	if err == nil {
		return nil
	}
	if loneFault(err) != nil {
		return FaultOf(err)
	}
	return &Fault{Code: CodeInvalid, Message: err.Error(), Hint: hintFor(CodeInvalid, ""), cause: err}
}

// loneFault returns the Fault err consists of: err itself, or the only cause
// down a chain of single wraps (a join of one error counts). It is nil for no
// Fault, or for several joined causes.
func loneFault(err error) *Fault {
	for err != nil {
		switch e := err.(type) {
		case *Fault:
			return e
		case interface{ Unwrap() error }:
			err = e.Unwrap()
		case interface{ Unwrap() []error }:
			errs := e.Unwrap()
			if len(errs) != 1 {
				return nil
			}
			err = errs[0]
		default:
			return nil
		}
	}
	return nil
}

// FaultOf maps any error to its Fault, the one place that does. A Fault in the
// chain gives the code and hint, and the full error text stays the message. A
// bare context error maps to timeout or cancelled; anything else is internal.
func FaultOf(err error) *Fault {
	if err == nil {
		return nil
	}
	var f *Fault
	switch {
	case errors.As(err, &f):
		if f == err {
			return f
		}
		return &Fault{Code: f.Code, Message: err.Error(), Hint: f.Hint, cause: err}
	case errors.Is(err, context.DeadlineExceeded):
		return &Fault{Code: CodeTimeout, Message: err.Error(), Hint: hintFor(CodeTimeout, ""), cause: err}
	case errors.Is(err, context.Canceled):
		return &Fault{Code: CodeCancelled, Message: err.Error(), Hint: hintFor(CodeCancelled, ""), cause: err}
	}
	return &Fault{Code: CodeInternal, Message: err.Error(), Hint: hintFor(CodeInternal, ""), cause: err}
}
