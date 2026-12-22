# AGENTS.md

Go MCP server for OmniFocus: every tool runs an Omni Automation script through `osascript`. The Go input/output types and tool descriptions own the tool contract; `docs/tools.json` (machine-readable `tools/list`) and `docs/tools.md` are generated from them (never hand-edit either), `docs/semantics.md` is the hand-written rest.

- Gate: `make ready` (gofmt, vet, tests, build; CI runs the same). `make check` is the fast loop, `make lintfix` formats. `make mutate` is opt-in (`DIFF=<base>` for changed code).
- Actions are locked in `.github/workflows/actions.lock`: after any `uses:` change or Dependabot bump, run `gh actions-lock` and commit the lockfile (CI verifies it).
- Layout: `main.go`; `internal/omni` (bridge + embedded `js/*.js`, `prelude.js` prepended to each); `internal/server` (tools, schemas, descriptions).
- Never interpolate user values into JS. Arguments reach scripts only through `Bridge.call` (a JSON literal the script parses). Each script is a function expression `(function (args) { ... })` returning JSON-serialisable data.
- Omni collections (`flattenedTasks`, `project.flattenedTasks`, `task.tags`, ...) are iterable but not Arrays. `Array.from` them before `flatMap`, `concat` and other Array-only methods; `.map` and `.filter` return real Arrays.
- `make lint` type-checks `js/*.js` with `tsc` against the hand-written `types/omnifocus.d.ts` (collections are a non-Array `OmniCollection`). A member a script uses must be declared there; source and update path are in `types/README.md`.
- Script behaviour is proven in the goja harness (`internal/omni/jsharness_test.go` over `testdata/fake_omni.js`), not by source-substring guards. Teach the fake only what you verified against the live app.
- Unit tests never shell out: fake `omni.Runner`. `make live` (build tag `live`) drives the real OmniFocus; run it only on request or when changing `js/`. A live test that writes creates and removes its own uniquely named objects.
- Input types validate before any script runs (schema derived from the types, plus `check`). Destructive operations stay their own tools (`drop`, `delete`) so clients can gate them by name.
- A tool description holds what a caller needs to choose and call the tool; rules shared by all tools live in `instructions` (`internal/server/server.go`); the full contract is `docs/tools.json` / `docs/tools.md`. Any change to a name, description, schema or instruction regenerates both: `make docs`, then review the diff; `make check` fails while either is stale. Behaviour the schema cannot express goes in `docs/semantics.md`, and README does not restate the contract.
