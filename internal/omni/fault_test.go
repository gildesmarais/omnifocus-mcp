package omni

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// errText is a result's failure message, empty when it succeeded.
func errText(f *Fault) string {
	if f == nil {
		return ""
	}
	return f.Message
}

// Every code has one mapping and a hint that names the next step.
func TestFaultOfMapsEveryCode(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		code     Code
		hintHas  string
		messageH string
	}{
		{"not found, project", faultf(CodeNotFound, "project", "project %q: not found", "x"), CodeNotFound, "list_projects", `project "x"`},
		{"not found, task", faultf(CodeNotFound, "task", "task: not found"), CodeNotFound, "list_tasks", ""},
		{"not found, tag", faultf(CodeNotFound, "tag", "tag: not found"), CodeNotFound, "list_tags", ""},
		{"not found, folder", faultf(CodeNotFound, "folder", "folder: not found"), CodeNotFound, "list_folders", ""},
		{"ambiguous", faultf(CodeAmbiguous, "tag", "tags: %q is ambiguous", "a"), CodeAmbiguous, "tag id", ""},
		{"invalid", InvalidArgument(errors.New("due: bad date")), CodeInvalid, "Fix the argument", "due: bad date"},
		{"refused", faultf(CodeRefused, "tag", "tag still has tasks"), CodeRefused, "drop it instead", ""},
		{"timeout", context.DeadlineExceeded, CodeTimeout, "retry later", ""},
		{"cancelled", fmt.Errorf("x: %w", context.Canceled), CodeCancelled, "Call again", "x:"},
		{"not running", fmt.Errorf("tasks: %w", ErrNotRunning), CodeUnavailable, "Open OmniFocus, then retry", "tasks: OmniFocus is not running"},
		{"not authorized", ErrNotAuthorized, CodeUnavailable, "Allow Automation for OmniFocus in System Settings → Privacy & Security, then retry", ""},
		{"internal", errors.New("boom"), CodeInternal, "report the message", "boom"},
	}
	for _, c := range cases {
		f := FaultOf(c.err)
		if f.Code != c.code || !strings.Contains(f.Hint, c.hintHas) || !strings.Contains(f.Message, c.messageH) || f.Hint == "" {
			t.Errorf("%s: got %+v, want %s with hint containing %q and message containing %q", c.name, f, c.code, c.hintHas, c.messageH)
		}
	}
	if FaultOf(nil) != nil {
		t.Error("nil error has no fault")
	}
}

// A Fault inside a joined validation error keeps its code and the full text.
func TestInvalidArgumentKeepsFaultCode(t *testing.T) {
	err := InvalidArgument(errors.Join(errors.New("a: bad"), faultf(CodeAmbiguous, "tag", "tags: %q is ambiguous", "x")))
	f := FaultOf(err)
	if f.Code != CodeAmbiguous || !strings.Contains(f.Message, "a: bad") || !strings.Contains(f.Message, "ambiguous") {
		t.Fatalf("got %+v", f)
	}
}

// A script's fault decodes with the table's hint unless it brings its own.
func TestFaultDecodesScriptFault(t *testing.T) {
	var f Fault
	if err := f.UnmarshalJSON([]byte(`{"code":"not_found","message":"tag not found","object":"tag"}`)); err != nil || f.Code != CodeNotFound || !strings.Contains(f.Hint, "list_tags") {
		t.Fatalf("%+v %v", f, err)
	}
	if err := f.UnmarshalJSON([]byte(`{"code":"refused","message":"m","hint":"Drop it first."}`)); err != nil || f.Hint != "Drop it first." {
		t.Fatalf("%+v %v", f, err)
	}
	if err := f.UnmarshalJSON([]byte(`{"message":"m"}`)); err != nil || f.Code != CodeInternal || f.Hint == "" {
		t.Fatalf("a script error without a code is internal: %+v %v", f, err)
	}
}
