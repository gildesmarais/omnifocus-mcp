package omni

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type fake struct {
	got string
	res string
	err error
}

func (f *fake) Run(ctx context.Context, src string) (string, error) {
	f.got = src
	return f.res, f.err
}

func TestPerspectivesDecodes(t *testing.T) {
	f := &fake{res: `[{"id":null,"name":"Inbox","builtin":true},{"id":"abc","name":"Mine","builtin":false}]`}
	got, err := (&Bridge{Runner: f}).Perspectives(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != nil || *got[1].ID != "abc" || !got[0].Builtin {
		t.Fatalf("unexpected: %+v", got)
	}
	if !strings.HasPrefix(f.got, prelude) || !strings.Contains(f.got, "\nJSON.stringify((") {
		t.Fatalf("source not wrapped: %.60s", f.got)
	}
}

func TestComposeEmbedsArgsAsLiteralNotCode(t *testing.T) {
	evil := `"); deleteObject(x); ("` + "\u2028"
	src, err := compose("(function(a){return a})", map[string]string{"q": evil})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(src, "\u2028") || !strings.Contains(src, `\"); deleteObject`) {
		t.Fatalf("argument escaped its literal: %s", src)
	}
	if !strings.Contains(src, "JSON.parse(") {
		t.Fatal("args must be parsed from a JSON literal")
	}
}

func TestComposeEscapesLineSeparators(t *testing.T) {
	src, err := compose("(function(a){return a})", map[string]string{"q": "a\u2028b\u2029c"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(src, "\u2028\u2029") || !strings.Contains(src, `\u2028`) || !strings.Contains(src, `\u2029`) {
		t.Fatalf("separators not escaped: %s", src)
	}
}

func TestRunnerErrorIsWrapped(t *testing.T) {
	_, err := (&Bridge{Runner: &fake{err: ErrNotRunning}}).Perspectives(context.Background())
	if !errors.Is(err, ErrNotRunning) {
		t.Fatalf("got %v", err)
	}
}

func TestBadJSONResult(t *testing.T) {
	if _, err := (&Bridge{Runner: &fake{res: "nope"}}).Perspectives(context.Background()); err == nil {
		t.Fatal("want decode error")
	}
}

func TestUnknownScript(t *testing.T) {
	if err := (&Bridge{Runner: &fake{}}).call(context.Background(), script{name: "nope"}, nil, new(any)); err == nil {
		t.Fatal("want error")
	}
}

type slow struct{}

func (slow) Run(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestTimeoutApplied(t *testing.T) {
	_, err := (&Bridge{Runner: slow{}, Timeout: 10 * time.Millisecond}).Perspectives(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestClassify(t *testing.T) {
	cause := errors.New("exit 1")
	if !errors.Is(classify("execution error: Not authorized to send Apple events to OmniFocus. (-1743)", cause), ErrNotAuthorized) {
		t.Error("auth")
	}
	if !errors.Is(classify("Application isn't running. (-600)", cause), ErrNotRunning) {
		t.Error("running")
	}
	if errors.Is(classify("boom", cause), ErrNotRunning) {
		t.Error("generic")
	}
	if errors.Is(classify("execution error: Can't get object. (-1728)", cause), ErrNotRunning) {
		t.Error("-1728 is a script error, not 'not running'")
	}
	// Each marker alone is enough.
	for stderr, want := range map[string]error{
		"error (-1743)":              ErrNotAuthorized,
		"Not authorized to send":     ErrNotAuthorized,
		"error (-600)":               ErrNotRunning,
		"Application isn't running.": ErrNotRunning,
	} {
		if got := classify(stderr, cause); !errors.Is(got, want) {
			t.Errorf("%q: got %v, want %v", stderr, got, want)
		}
	}
	got := classify(" boom \n", cause)
	if !errors.Is(got, cause) || !strings.HasSuffix(got.Error(), ": boom") {
		t.Errorf("generic error must wrap the cause and carry trimmed stderr: %v", got)
	}
}

func TestClassifyUnknownFilterIsNotFound(t *testing.T) {
	cause := errors.New("exit status 1")
	for stderr, want := range map[string]string{
		`osascript: exit status 1: execution error: Error: Error: Error: {"code":"not_found","message":"project not found: mcp-test-no-such-project","object":"project"} undefined:79:61 (3)` + "\n": "project not found: mcp-test-no-such-project",
		`osascript: exit status 1: execution error: Error: Error: Error: {"code":"not_found","message":"tag not found: mcp-test-no-such-tag","object":"tag"} undefined:79:61 (3)`:                    "tag not found: mcp-test-no-such-tag",
		`execution error: Error: {"code":"not_found","message":"tag not found: my tag","object":"tag"} (-2700)`:                                                                                      "tag not found: my tag",
		`execution error: Error: {"note":"{unrelated}"} {"code":"not_found","message":"project not found: a } b","object":"project"} (-2700)`:                                                        "project not found: a } b",
	} {
		got := classify(stderr, cause)
		if f := FaultOf(got); f.Code != CodeNotFound || f.Message != want {
			t.Errorf("%q: got %+v, want not_found %q", stderr, f, want)
		}
	}
	// Anything without a coded fault stays internal, with the cause and the text.
	for _, stderr := range []string{"execution error: Error: boom (-2700)", `execution error: Error: {"foo":1} (-2700)`, `{"code":"not_found"}`, "{ unbalanced"} {
		got := classify(stderr, cause)
		if f := FaultOf(got); f.Code != CodeInternal || !errors.Is(got, cause) || !strings.Contains(f.Message, strings.TrimSpace(stderr)) {
			t.Errorf("%q: got %+v, want internal", stderr, f)
		}
	}
}

// A script's thrown not-found reaches callers as a not_found Fault with a hint through the bridge.
type failing struct{ stderr string }

func (f failing) Run(context.Context, string) (string, error) {
	return "", classify(f.stderr, errors.New("exit status 1"))
}

func TestListTasksUnknownProjectIsNotFound(t *testing.T) {
	b := &Bridge{Runner: failing{`execution error: Error: {"code":"not_found","message":"project not found: X","object":"project"} (-2700)`}}
	_, _, err := b.ListTasks(context.Background(), TaskFilter{Project: "X"})
	if f := FaultOf(err); f.Code != CodeNotFound || !strings.Contains(f.Hint, "list_projects") {
		t.Fatalf("got %+v, want not_found with a list_projects hint", f)
	}
}

func TestMarshalEscapesLineSeparators(t *testing.T) {
	b, err := json.Marshal("a\u2028b\u2029c")
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(string(b), "\u2028\u2029") || !strings.Contains(string(b), `\u2028`) || !strings.Contains(string(b), `\u2029`) {
		t.Fatalf("json.Marshal must escape U+2028/2029: %q", b)
	}
}

func TestWriteTimeoutLongerAndWarnsOfPartialApply(t *testing.T) {
	b := &Bridge{Runner: slow{}}
	writes := map[string]bool{"add_tasks": true, "edit_tasks": true, "add_structure": true, "edit_structure": true, "drop": true, "delete": true}
	for _, s := range allScripts {
		want := DefaultTimeout
		if writes[s.name] {
			want = DefaultWriteTimeout
		}
		if s.write != writes[s.name] {
			t.Fatalf("%s: write flag %v, want %v", s.name, s.write, writes[s.name])
		}
		if got := b.timeoutFor(s); got != want {
			t.Fatalf("%s: timeout %v, want %v", s.name, got, want)
		}
	}
	if DefaultWriteTimeout < 120*time.Second {
		t.Fatal("write timeout too short")
	}
	b = &Bridge{Runner: slow{}, WriteTimeout: 10 * time.Millisecond}
	_, err := b.AddTasks(context.Background(), []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); !errors.Is(err, context.DeadlineExceeded) || f.Code != CodePartial || !strings.Contains(f.Message, "timed out") || !strings.Contains(f.Message, "partially applied") || !strings.Contains(f.Hint, "List the affected") {
		t.Fatalf("got %+v", f)
	}
	_, _, err = (&Bridge{Runner: slow{}, Timeout: 10 * time.Millisecond}).ListTasks(context.Background(), TaskFilter{})
	if f := FaultOf(err); !errors.Is(err, context.DeadlineExceeded) || f.Code != CodeTimeout || strings.Contains(f.Message, "partially") {
		t.Fatalf("reads must not claim partial apply: %+v", f)
	}
}

func TestOsascriptSourceTravelsOnStdinNotArgv(t *testing.T) {
	cmd := osascriptCmd(context.Background(), "SECRET-USER-DATA")
	if cmd.WaitDelay != killWaitDelay {
		t.Fatalf("WaitDelay = %v: a killed osascript must not hold the slot on open pipes", cmd.WaitDelay)
	}
	for _, a := range cmd.Args {
		if strings.Contains(a, "SECRET") {
			t.Fatalf("source leaked into argv: %q", a)
		}
	}
	got, err := io.ReadAll(cmd.Stdin)
	if err != nil || string(got) != "SECRET-USER-DATA" {
		t.Fatalf("stdin = %q %v", got, err)
	}
}

var allScripts = []script{
	scriptListPerspectives, scriptTasks, scriptProjects, scriptTags, scriptFolders,
	scriptAddTasks, scriptEditTasks, scriptAddStructure, scriptEditStructure, scriptDrop, scriptDelete,
}

func TestEveryScriptFileExists(t *testing.T) {
	names := map[string]bool{}
	for _, s := range allScripts {
		if names[s.name] {
			t.Errorf("duplicate script %q in allScripts", s.name)
		}
		names[s.name] = true
		if _, err := s.body(); err != nil {
			t.Errorf("%s: %v", s.name, err)
		}
	}
	entries, err := scripts.ReadDir("js")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	for _, e := range entries {
		n := strings.TrimSuffix(e.Name(), ".js")
		if n == "prelude" {
			continue
		}
		files[n] = true
		if !names[n] {
			t.Errorf("js/%s has no script value in allScripts", e.Name())
		}
	}
	for n := range names {
		if !files[n] {
			t.Errorf("script %q has no js file", n)
		}
	}
}

func TestDefaultTimeouts(t *testing.T) {
	if DefaultTimeout != 30*time.Second || DefaultWriteTimeout != 120*time.Second {
		t.Fatalf("timeouts = %v, %v", DefaultTimeout, DefaultWriteTimeout)
	}
	if got := (&Bridge{}).timeoutFor(scriptTasks); got != 30*time.Second {
		t.Fatalf("read default = %v", got)
	}
	if got := (&Bridge{}).timeoutFor(scriptDrop); got != 120*time.Second {
		t.Fatalf("write default = %v", got)
	}
	if b := (&Bridge{Timeout: time.Second, WriteTimeout: 2 * time.Second}); b.timeoutFor(scriptTasks) != time.Second || b.timeoutFor(scriptDrop) != 2*time.Second {
		t.Fatal("explicit timeouts must win over defaults")
	}
}

func TestNewUsesOsascriptRunner(t *testing.T) {
	if _, ok := New().Runner.(OsascriptRunner); !ok {
		t.Fatalf("New().Runner = %T", New().Runner)
	}
}

// A cancelled context stops exec before osascript starts, so the error path
// of Run is reachable without shelling out.
func TestOsascriptRunnerReportsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out, err := OsascriptRunner{}.Run(ctx, "x")
	if out != "" || !errors.Is(err, context.Canceled) || err.Error() != "osascript: context canceled" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestConfigFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	r, w, err := ConfigFromEnv(env(nil))
	if err != nil || r != 0 || w != 0 {
		t.Fatalf("unset: %v %v %v", r, w, err)
	}
	r, w, err = ConfigFromEnv(env(map[string]string{EnvTimeout: "45s", EnvWriteTimeout: "3m"}))
	if err != nil || r != 45*time.Second || w != 3*time.Minute {
		t.Fatalf("valid: %v %v %v", r, w, err)
	}
	for _, bad := range []string{"abc", "30", "0s", "-5s"} {
		for _, key := range []string{EnvTimeout, EnvWriteTimeout} {
			_, _, err := ConfigFromEnv(env(map[string]string{key: bad}))
			if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), bad) {
				t.Errorf("%s=%q: got %v", key, bad, err)
			}
		}
	}
}

func TestReadTimeoutErrorNamesTimeoutAndRemedy(t *testing.T) {
	_, _, err := (&Bridge{Runner: slow{}, Timeout: 10 * time.Millisecond}).ListTasks(context.Background(), TaskFilter{})
	f := FaultOf(err)
	if f.Code != CodeTimeout || !strings.Contains(f.Message, "timed out after 10ms") {
		t.Fatalf("got %+v", f)
	}
	for _, want := range []string{"Narrow the filters", "limit", "retry later"} {
		if !strings.Contains(f.Hint, want) {
			t.Fatalf("missing %q in hint %q", want, f.Hint)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cause lost: %v", err)
	}
}

func TestCancelledReadIsNotReportedAsTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := (&Bridge{Runner: slow{}}).ListTasks(ctx, TaskFilter{})
	if f := FaultOf(err); err == nil || f.Code != CodeCancelled || strings.Contains(f.Message, "timed out") {
		t.Fatalf("got %+v", f)
	}
}

// overlap records the highest number of concurrent Run calls.
type overlap struct {
	mu      sync.Mutex
	active  int
	max     int
	started chan struct{}
	proceed chan struct{}
}

func (o *overlap) Run(ctx context.Context, _ string) (string, error) {
	o.mu.Lock()
	o.active++
	o.max = max(o.max, o.active)
	o.mu.Unlock()
	o.started <- struct{}{}
	select {
	case <-o.proceed:
	case <-ctx.Done():
	}
	o.mu.Lock()
	o.active--
	o.mu.Unlock()
	return `[]`, nil
}

func TestCallsNeverOverlapInRunner(t *testing.T) {
	o := &overlap{started: make(chan struct{}, 8), proceed: make(chan struct{})}
	b := &Bridge{Runner: o}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := b.Perspectives(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	for range 4 {
		<-o.started // each call enters Run only after the previous one left
		o.proceed <- struct{}{}
	}
	wg.Wait()
	if o.max != 1 {
		t.Fatalf("max concurrent runs = %d, want 1", o.max)
	}
}

func TestQueuedCallBoundedByCallerCtxNotBridgeTimeout(t *testing.T) {
	o := &overlap{started: make(chan struct{}, 2), proceed: make(chan struct{})}
	b := &Bridge{Runner: o, Timeout: time.Hour}
	done := make(chan error, 1)
	go func() { _, err := b.Perspectives(context.Background()); done <- err }()
	<-o.started // first call holds the slot

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := b.Perspectives(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "waiting for an earlier OmniFocus call") {
		t.Fatalf("got %v", err)
	}
	select {
	case <-o.started:
		t.Fatal("queued call reached the runner")
	default:
	}
	o.proceed <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type flaky struct{ errs []error }

func (f *flaky) Run(ctx context.Context, _ string) (string, error) {
	if len(f.errs) == 0 {
		return `[]`, nil
	}
	err := f.errs[0]
	f.errs = f.errs[1:]
	if err == context.DeadlineExceeded {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "", err
}

func TestSlotReleasedAfterTimeoutAndRunnerError(t *testing.T) {
	b := &Bridge{Runner: &flaky{errs: []error{context.DeadlineExceeded, ErrNotRunning}}, Timeout: 10 * time.Millisecond}
	for i, want := range []error{context.DeadlineExceeded, ErrNotRunning, nil} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := b.Perspectives(ctx)
		cancel()
		if !errors.Is(err, want) || (want == nil && err != nil) {
			t.Fatalf("call %d: got %v, want %v (slot leaked?)", i, err, want)
		}
	}
}

func TestParentCancelIsNotReportedAsOwnTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, _, err := (&Bridge{Runner: slow{}, Timeout: time.Hour}).ListTasks(ctx, TaskFilter{})
	if f := FaultOf(err); !errors.Is(err, context.DeadlineExceeded) || f.Code != CodeCancelled || strings.Contains(f.Message, "timed out after") || strings.Contains(f.Hint, "Narrow") {
		t.Fatalf("got %+v", f)
	}
}

// bare returns an error that does not wrap the context error.
type bare struct{}

func (bare) Run(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", errors.New("killed")
}

func TestContextErrorWrappedWhenRunnerDoesNotWrapIt(t *testing.T) {
	_, _, err := (&Bridge{Runner: bare{}, Timeout: 10 * time.Millisecond}).ListTasks(context.Background(), TaskFilter{})
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out after 10ms") {
		t.Fatalf("got %v", err)
	}
}

// A write whose caller cancels mid-run may have half-applied: partial, and the message says cancelled.
func TestCancelledWriteIsPartial(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	_, err := (&Bridge{Runner: slow{}}).AddTasks(ctx, []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); f.Code != CodePartial || !strings.Contains(f.Message, "cancelled") || strings.Contains(f.Message, "timed out") {
		t.Fatalf("got %+v", f)
	}
}

// A call that never got the slot ran nothing, so even a write is timeout or cancelled, never partial.
func TestWaitingForTheSlotIsNeverPartial(t *testing.T) {
	b := &Bridge{Runner: slow{}}
	b.acquire(context.Background()) // occupy the slot
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := b.AddTasks(ctx, []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); f.Code != CodeTimeout || !strings.Contains(f.Message, "waiting") {
		t.Fatalf("got %+v", f)
	}
}

// fail() starts a fault with its code, the one place scriptFault decodes from.
func TestFailThrowsCodeFirst(t *testing.T) {
	r := runJS(t, scriptTasks, sample, map[string]any{"project": "Nope"})
	if r.err == nil || !strings.HasPrefix(r.err.Error(), faultStart) {
		t.Fatalf("a script fault must start with %s: %v", faultStart, r.err)
	}
}

// A project named like an osascript code stays not_found: the fault wins over the text around it.
func TestClassifyFaultBeatsStderrCodes(t *testing.T) {
	cause := errors.New("exit status 1")
	for _, name := range []string{"-600", "-1743", "Not authorized", "isn't running"} {
		stderr := osascriptStderr(`{"code":"not_found","message":"project not found: ` + name + `","object":"project"}`)
		if f := FaultOf(classify(stderr, cause)); f.Code != CodeNotFound {
			t.Errorf("%s: got %+v", name, f)
		}
	}
	// Without a fault the texts still map to unavailable.
	if f := FaultOf(classify("execution error: OmniFocus got an error: Application isn't running. (-600)", cause)); f.Code != CodeUnavailable {
		t.Errorf("not running: %+v", f)
	}
	if f := FaultOf(classify("execution error: Not authorized to send Apple events to OmniFocus. (-1743)", cause)); f.Code != CodeUnavailable {
		t.Errorf("not authorized: %+v", f)
	}
}

// Brace-heavy stderr costs a bounded amount, in the decoder and in the runner's cap.
func TestScriptFaultIsBoundedOnHostileStderr(t *testing.T) {
	for name, stderr := range map[string]string{
		"braces":     strings.Repeat("{", 200_000),
		"nested":     strings.Repeat(`{"code":`, 25_000),
		"lookalikes": strings.Repeat(`{"code":"x","message":"`, 8_000),
		"fault last": strings.Repeat(`{"code":{`, 20_000) + `{"code":"not_found","message":"m"}`,
	} {
		start := time.Now()
		got := classify(stderr, errors.New("exit status 1"))
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("%s: took %v", name, d)
		}
		if f := FaultOf(got); f.Code != CodeInternal && name != "lookalikes" {
			t.Errorf("%s: %+v", name, f.Code)
		}
	}
}

func TestHeadWriterKeepsTheHead(t *testing.T) {
	w := &headWriter{limit: 10}
	n, err := w.Write([]byte(strings.Repeat("a", 6)))
	n2, _ := w.Write([]byte(strings.Repeat("b", 6)))
	n3, _ := w.Write([]byte("c"))
	if err != nil || n != 6 || n2 != 6 || n3 != 1 || w.String() != "aaaaaabbbb [stderr truncated]" {
		t.Fatalf("%q", w.String())
	}
	if w := (&headWriter{limit: 10}); func() string { w.Write([]byte("abc")); return w.String() }() != "abc" {
		t.Fatal("short output must be kept whole")
	}
}

// partial needs the script to have started: a write the runner never started is timeout or cancelled.
type neverStarted struct{}

func (neverStarted) Run(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", &notStarted{ctx.Err()}
}

func TestWriteThatNeverStartedIsNotPartial(t *testing.T) {
	_, err := (&Bridge{Runner: neverStarted{}, WriteTimeout: 10 * time.Millisecond}).AddTasks(context.Background(), []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); f.Code != CodeTimeout || strings.Contains(f.Message, "partially") || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout before start: %+v", f)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = (&Bridge{Runner: neverStarted{}}).AddTasks(ctx, []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); f.Code != CodeCancelled || strings.Contains(f.Message, "partially") {
		t.Fatalf("cancel before start: %+v", f)
	}
	// Started (an ordinary runner error from a running script) stays partial.
	_, err = (&Bridge{Runner: slow{}, WriteTimeout: 10 * time.Millisecond}).AddTasks(context.Background(), []TaskAdd{{Name: "x"}})
	if f := FaultOf(err); f.Code != CodePartial {
		t.Fatalf("timeout after start: %+v", f)
	}
}

// The real runner reports a cancelled start as notStarted.
func TestOsascriptRunnerCancelledBeforeStartIsNotStarted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := OsascriptRunner{}.Run(ctx, "x")
	var ns *notStarted
	if !errors.As(err, &ns) {
		t.Fatalf("got %v", err)
	}
}
