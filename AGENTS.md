# AGENTS.md

Go MCP server for OmniFocus: every tool runs an Omni Automation script through `osascript`. `README.md` owns the tool contract; implement it, do not restate it.

- Gate: `make ready` (gofmt, vet, tests, build; CI runs the same). `make check` is the fast loop, `make lintfix` formats. `make mutate` is opt-in (`DIFF=<base>` for changed code).
- Layout: `main.go`; `internal/omni` (bridge + embedded `js/*.js`, `prelude.js` prepended to each); `internal/server` (tools, schemas, descriptions).
- Never interpolate user values into JS. Arguments reach scripts only through `Bridge.call` (a JSON literal the script parses). Each script is a function expression `(function (args) { ... })` returning JSON-serialisable data.
- Omni collections (`flattenedTasks`, `project.flattenedTasks`, `task.tags`, ...) are iterable but not Arrays. `Array.from` them before `flatMap`, `concat` and other Array-only methods; `.map` and `.filter` return real Arrays.
- `make lint` type-checks `js/*.js` with `tsc` against the hand-written `types/omnifocus.d.ts` (collections are a non-Array `OmniCollection`). A member a script uses must be declared there; source and update path are in `types/README.md`.
- Script behaviour is proven in the goja harness (`internal/omni/jsharness_test.go` over `testdata/fake_omni.js`), not by source-substring guards. Teach the fake only what you verified against the live app.
- Unit tests never shell out: fake `omni.Runner`. `make live` (build tag `live`) drives the real OmniFocus; run it only on request or when changing `js/`. A live test that writes creates and removes its own uniquely named objects.
- Input types validate before any script runs (schema derived from the types, plus `check`). Destructive operations stay their own tools (`drop`, `delete`) so clients can gate them by name.
- A tool description holds what a caller needs to choose and call the tool; rules shared by all tools live in `instructions` (`internal/server/server.go`); the full contract is README.md. Any change to a name, description or schema regenerates the golden: `go test ./internal/server -update`, then review the diff.
