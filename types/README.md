# Types for the embedded Omni Automation JS

`internal/omni/js/*.js` run inside OmniFocus. `make lint` type-checks them (plain JS, `// @ts-check` semantics via `checkJs`, JSDoc for annotations) with `tsc --noEmit -p types/tsconfig.json`. Nothing is built or emitted; the scripts embedded in the binary are the files themselves. TypeScript is a dev tool pinned in `mise.toml`; CI gets it from the same pin.

## What is checked

- `prelude.js` and every script are one program, as `bridge.go` `compose()` concatenates them: prelude helpers are real globals to the scripts and are checked themselves, so there is no second declaration of them.
- `omnifocus.d.ts` declares the Omni API surface the scripts use, plus the script globals (`flattenedTasks`, `inbox`, `library`, `moveTasks`, ...).
- `conformance.js` makes the goja fake (`internal/omni/testdata/fake_omni.js`) satisfy the collection interface, so fake and types cannot drift. The fake itself is `@ts-nocheck`: it builds partial objects and assigns globals.

## Where the types come from

Hand-written, from the API the scripts use and from facts verified against the live app (OmniFocus 4.10.2).

Not vendored, on purpose:

- Omni Group's `omnifocus.d.ts` (https://omni-automation.com/typescript/index.html, generated from OmniFocus 3.11.7 in 2021, no license). It types `TaskArray`, `ProjectArray` and friends as `extends Array`, but they are not Arrays at run time (`Array.isArray` is false; `flatMap` and `concat` do not behave as on Arrays), so the bug this check exists for type-checks silently. It also declares no script globals.
- `sellout/omni-automation-types` (AGPL).

The central fact: Omni collections are iterable and have `length`, index access, and `map`/`filter`/`some`/`forEach` returning real Arrays, and nothing more. `OmniCollection<T>` models exactly that. `Array.from(collection)` is the way to a real Array.

## Updating

Add a member only after a script uses it and you have confirmed the name, type and nullability against the live app (`make live`, or Script Editor / the OmniFocus Automation console). Run `make lint`; a missing member fails there, which is the prompt to add it. Do not add speculative members, and do not widen `OmniCollection` to Array.

Two deliberate looseness points:

- `ScriptArgs` and `Output` are `any`-valued: Go validates the arguments and owns the result shapes (`internal/server`, `internal/omni`).
- `AnyKind` (what `find(kind, id)` returns) intersects task, project, tag and folder, because `args.kind` picks the kind at run time. It catches misspelt members and wrong collection types, not a member used on the wrong kind; that stays with the script's kind branches. For the same reason all enumeration values share one type.
