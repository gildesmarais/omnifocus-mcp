// Package omni runs Omni Automation scripts inside OmniFocus through osascript.
package omni

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

//go:embed js/*.js
var scripts embed.FS

// prelude is prepended to every script; see js/prelude.js.
var prelude = mustRead("js/prelude.js")

func mustRead(name string) string {
	b, err := scripts.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// DefaultTimeout bounds one read call; DefaultWriteTimeout bounds one write
// call. Writes get longer because a killed osascript does not stop OmniFocus
// from finishing the batch.
const (
	DefaultTimeout      = 30 * time.Second
	DefaultWriteTimeout = 120 * time.Second
)

// Environment variables that override the timeouts; values are Go duration
// strings such as "45s" (see ConfigFromEnv).
const (
	EnvTimeout      = "OMNIFOCUS_MCP_TIMEOUT"
	EnvWriteTimeout = "OMNIFOCUS_MCP_WRITE_TIMEOUT"
)

// script identifies one embedded js/<name>.js and owns whether it mutates OmniFocus.
type script struct {
	name  string
	write bool
}

var (
	scriptListPerspectives = script{name: "list_perspectives"}
	scriptTasks            = script{name: "tasks"}
	scriptProjects         = script{name: "projects"}
	scriptTags             = script{name: "tags"}
	scriptFolders          = script{name: "folders"}
	scriptAddTasks         = script{name: "add_tasks", write: true}
	scriptEditTasks        = script{name: "edit_tasks", write: true}
	scriptAddStructure     = script{name: "add_structure", write: true}
	scriptEditStructure    = script{name: "edit_structure", write: true}
	scriptDrop             = script{name: "drop", write: true}
	scriptDelete           = script{name: "delete", write: true}
)

// body returns the embedded source of the script.
func (s script) body() (string, error) {
	b, err := scripts.ReadFile("js/" + s.name + ".js")
	if err != nil {
		return "", fmt.Errorf("unknown script %q: %w", s.name, err)
	}
	return string(b), nil
}

// Runner executes a complete Omni Automation source in OmniFocus and returns
// what the script returned. It is the only seam: tests fake it, osascript implements it.
type Runner interface {
	Run(ctx context.Context, source string) (string, error)
}

var (
	// ErrNotRunning means OmniFocus is not running (or not reachable).
	ErrNotRunning = &Fault{Code: CodeUnavailable, Message: "OmniFocus is not running", Hint: "Open OmniFocus, then retry."}
	// ErrNotAuthorized means macOS Automation permission for OmniFocus is missing.
	ErrNotAuthorized = &Fault{Code: CodeUnavailable, Message: "not authorized to control OmniFocus", Hint: "Allow Automation for OmniFocus in System Settings → Privacy & Security, then retry."}
)

// Bridge calls named embedded scripts with JSON arguments and decodes JSON results.
type Bridge struct {
	Runner       Runner
	Timeout      time.Duration // reads; zero means DefaultTimeout
	WriteTimeout time.Duration // writes; zero means DefaultWriteTimeout

	// OmniFocus is single-threaded: concurrent osascript calls queue inside
	// it and burn each other's timeout. slot admits one run at a time.
	slotOnce sync.Once
	slot     chan struct{}
}

// ConfigFromEnv returns the bridge timeouts set in the environment; unset
// variables yield zero (the default). An invalid or non-positive value is an
// error, never a silent fallback.
func ConfigFromEnv(getenv func(string) string) (read, write time.Duration, err error) {
	if read, err = durationEnv(getenv, EnvTimeout); err != nil {
		return 0, 0, err
	}
	if write, err = durationEnv(getenv, EnvWriteTimeout); err != nil {
		return 0, 0, err
	}
	return read, write, nil
}

func durationEnv(getenv func(string) string, key string) (time.Duration, error) {
	v := getenv(key)
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s=%q: want a positive Go duration such as 45s or 2m", key, v)
	}
	return d, nil
}

// acquire waits for the single run slot or the caller's ctx, whichever ends first.
func (b *Bridge) acquire(ctx context.Context) error {
	b.slotOnce.Do(func() { b.slot = make(chan struct{}, 1) })
	select {
	case b.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Bridge) release() { <-b.slot }

func (b *Bridge) timeoutFor(s script) time.Duration {
	t, def := b.Timeout, DefaultTimeout
	if s.write {
		t, def = b.WriteTimeout, DefaultWriteTimeout
	}
	if t == 0 {
		return def
	}
	return t
}

// New returns a Bridge backed by /usr/bin/osascript.
func New() *Bridge { return &Bridge{Runner: OsascriptRunner{}} }

// call runs the script's js file with args and decodes the JSON result into out.
// The file must be a function expression taking one argument (args).
func (b *Bridge) call(ctx context.Context, s script, args, out any) error {
	body, err := s.body()
	if err != nil {
		return err
	}
	src, err := compose(body, args)
	if err != nil {
		return err
	}
	// The per-call timeout covers script execution only: waiting for the
	// slot is bounded by the caller's ctx, so a queued call does not lose
	// its own budget to the call ahead of it.
	if err := b.acquire(ctx); err != nil {
		return waitFault(s, err)
	}
	defer b.release()
	timeout := b.timeoutFor(s)
	parent := ctx
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	res, err := b.Runner.Run(ctx, src)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return endedFault(s, timeout, parent.Err() == nil, cerr, err)
		}
		return fmt.Errorf("%s: %w", s.name, err)
	}
	if err := json.Unmarshal([]byte(res), out); err != nil {
		return fmt.Errorf("%s: decode result: %w", s.name, err)
	}
	return nil
}

// waitFault is the failure of a call whose ctx ended before it got the slot:
// nothing ran, so it is never partial.
func waitFault(s script, err error) *Fault {
	code := CodeCancelled
	if errors.Is(err, context.DeadlineExceeded) {
		code = CodeTimeout
	}
	return faultf(code, "", "%s: gave up waiting for an earlier OmniFocus call: %w", s.name, err)
}

// endedFault owns the failure of a call whose context ended while the script
// ran. A write that had started may have half-applied whatever ended it, so it
// is partial and the message names timeout or cancel; one that never started
// (the Runner says so with notStarted) is plain timeout or cancelled. A read is timeout when this bridge's
// per-call timeout fired (ownTimeout), cancelled when the caller's context
// ended, since the bridge's budget was then not the cause.
func endedFault(s script, timeout time.Duration, ownTimeout bool, cerr, runErr error) *Fault {
	if !errors.Is(runErr, cerr) {
		runErr = fmt.Errorf("%w: %w", cerr, runErr)
	}
	started := !errors.As(runErr, new(*notStarted))
	what, code := "cancelled by the caller", CodeCancelled
	if ownTimeout {
		what, code = "timed out after "+timeout.String(), CodeTimeout
	}
	if s.write && started {
		what += "; the batch may have partially applied"
		code = CodePartial
	}
	return &Fault{Code: code, Message: s.name + ": " + what, Hint: hintFor(code, ""), cause: runErr}
}

// compose builds the Omni Automation source. Arguments travel as a JSON string
// literal that the script parses; user values are never spliced into code.
func compose(body string, args any) (string, error) {
	if args == nil {
		args = struct{}{}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return "", fmt.Errorf("encode args: %w", err)
	}
	lit, err := json.Marshal(string(raw)) // JSON string literal is a valid JS string literal
	if err != nil {
		return "", err
	}
	return prelude + "\nJSON.stringify((" + body + ")(JSON.parse(" + string(lit) + ")))", nil
}

// killWaitDelay bounds how long Run waits for I/O to drain after osascript is killed.
const killWaitDelay = 2 * time.Second

// OsascriptRunner is the real Runner.
type OsascriptRunner struct{}

// jxaWrapper reads the composed script from stdin, so user data never
// appears in argv (ps) and large batches do not hit ARG_MAX.
const jxaWrapper = `ObjC.import('Foundation');
function run() {
  var data = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile;
  var src = $.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding).js;
  return Application('OmniFocus').evaluateJavascript(src);
}`

// osascriptCmd builds the command; the source travels on stdin only.
func osascriptCmd(ctx context.Context, source string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", jxaWrapper)
	cmd.Stdin = strings.NewReader(source)
	// After the kill on ctx end, do not wait forever on pipes a child still
	// holds: Run would keep the bridge's single slot past the timeout.
	cmd.WaitDelay = killWaitDelay
	return cmd
}

// Run implements Runner.
func (OsascriptRunner) Run(ctx context.Context, source string) (string, error) {
	cmd := osascriptCmd(ctx, source)
	var stdout bytes.Buffer
	stderr := &headWriter{limit: maxStderr}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return "", &notStarted{fmt.Errorf("osascript: %w", err)}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("osascript: %w", ctx.Err())
		}
		return "", classify(stderr.String(), err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// notStarted marks a Runner failure from before the script began to run, so a
// write that failed with it cannot have applied anything.
type notStarted struct{ err error }

func (e *notStarted) Error() string { return e.err.Error() }
func (e *notStarted) Unwrap() error { return e.err }

// maxStderr bounds the stderr kept from one osascript run; the head holds the
// error, and a runaway script must not grow memory or the scan in scriptFault.
const maxStderr = 64 << 10

// headWriter keeps the first limit bytes written and notes that the rest was dropped.
type headWriter struct {
	buf   bytes.Buffer
	limit int
	cut   bool
}

func (w *headWriter) Write(p []byte) (int, error) {
	room := max(w.limit-w.buf.Len(), 0)
	if room >= len(p) {
		w.buf.Write(p)
		return len(p), nil
	}
	w.buf.Write(p[:room])
	w.cut = true
	return len(p), nil
}

func (w *headWriter) String() string {
	if w.cut {
		return w.buf.String() + " [stderr truncated]"
	}
	return w.buf.String()
}

// classify maps osascript stderr to actionable errors. A script reports its
// own failures through the prelude's fail(): a JSON fault as the error text. A
// fault found there wins, since its message may contain anything (a project
// named "-600"); the permission and not-running texts are tried only without one.
func classify(stderr string, cause error) error {
	if f := scriptFault(stderr); f != nil {
		return f
	}
	switch {
	case strings.Contains(stderr, "-1743") || strings.Contains(stderr, "Not authorized"):
		return ErrNotAuthorized
	case strings.Contains(stderr, "-600") || strings.Contains(stderr, "isn't running"):
		return ErrNotRunning
	}
	return fmt.Errorf("osascript: %w: %s", cause, strings.TrimSpace(stderr))
}

// faultStart is how fail() in the prelude begins a fault: code first.
const faultStart = `{"code":`

// maxFaultAttempts bounds how many candidate starts scriptFault decodes, so
// stderr full of look-alikes costs a fixed amount.
const maxFaultAttempts = 8

// scriptFault finds the fault a script threw at the top level in osascript's
// stderr, e.g. `execution error: Error: Error: {"code":"not_found",...}
// undefined:79:61 (3)`. The text around the JSON varies with the OmniFocus
// version (repeated "Error: " prefixes, a trailing position and code), so it
// decodes at the first `{"code":` that holds a fault with a code and a message
// and ignores the rest.
func scriptFault(stderr string) *Fault {
	rest := stderr
	for range maxFaultAttempts {
		i := strings.Index(rest, faultStart)
		if i < 0 {
			return nil
		}
		rest = rest[i:]
		var raw json.RawMessage
		var probe struct{ Code, Message string }
		if json.NewDecoder(strings.NewReader(rest)).Decode(&raw) == nil && json.Unmarshal(raw, &probe) == nil && probe.Code != "" && probe.Message != "" {
			var f Fault
			if json.Unmarshal(raw, &f) == nil {
				return &f
			}
		}
		rest = rest[len(faultStart):]
	}
	return nil
}
