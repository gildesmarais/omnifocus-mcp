# omnifocus-mcp

An [MCP](https://modelcontextprotocol.io) server that lets AI assistants read and edit your [OmniFocus](https://www.omnigroup.com/omnifocus) database: list and search tasks, add and edit tasks in batches, and manage projects, tags and folders.

It is a single Go binary speaking MCP over stdio. Each tool call runs an Omni Automation script inside OmniFocus through `osascript`, so it works with your local database and needs no account, sync server or API key.

## Requirements

- macOS with OmniFocus 4 installed and running (OmniFocus 3 with Omni Automation may work but is untested).
- Go 1.27 or newer to build it (`go install` fetches the toolchain if yours is older).
- Automation permission: the first tool call makes macOS ask whether the host app (your terminal, Claude Desktop, …) may control OmniFocus. Allow it. To change it later, go to System Settings > Privacy & Security > Automation.

## Install

```sh
go install github.com/gildesmarais/omnifocus-mcp@latest
```

The binary lands in `$(go env GOPATH)/bin/omnifocus-mcp`, usually `~/go/bin/omnifocus-mcp`. MCP clients need the absolute path.

Or download `omnifocus-mcp_<version>_darwin_universal.tar.gz` (Apple silicon and Intel) from [Releases](https://github.com/gildesmarais/omnifocus-mcp/releases), check it against `SHA256SUMS`, and unpack it. The binary is unsigned, so macOS quarantines it: run `xattr -d com.apple.quarantine omnifocus-mcp` once, or right-click it in Finder and choose Open.

Or build from a clone:

```sh
git clone https://github.com/gildesmarais/omnifocus-mcp.git
cd omnifocus-mcp
make build   # produces ./omnifocus-mcp
```

## Verify a release

Each release is built by GitHub Actions from a tagged commit on `main`. It ships `SHA256SUMS`, a build-provenance attestation for the tarball and binary, and an SPDX SBOM (`omnifocus-mcp_<version>.spdx.json`) attested against the tarball.

```sh
shasum -a 256 -c SHA256SUMS
gh auth login   # once; attestation verification needs a GitHub login
gh attestation verify omnifocus-mcp_<version>_darwin_universal.tar.gz -R gildesmarais/omnifocus-mcp \
  --signer-workflow gildesmarais/omnifocus-mcp/.github/workflows/release.yml \
  --source-ref refs/tags/v<version>
gh attestation verify omnifocus-mcp_<version>_darwin_universal.tar.gz -R gildesmarais/omnifocus-mcp \
  --predicate-type https://spdx.dev/Document/v2.3
```

`shasum` only checks integrity against the file next to it; the attestation is what ties the tarball to this workflow and tag. The binary is not Apple-signed or notarized, so Gatekeeper warns on first run; see the `xattr` note under Install. Remaining gap: the runner image and the toolchains fetched at run time are not pinned by the action lock.

## Configure a client

Claude Code:

```sh
claude mcp add omnifocus -- "$(go env GOPATH)/bin/omnifocus-mcp"
```

Claude Desktop (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "omnifocus": {
      "command": "/Users/you/go/bin/omnifocus-mcp"
    }
  }
}
```

Any other MCP client: run the binary as a stdio server with no arguments.

### Safety

The server can change and delete data in OmniFocus. Read tools are safe to allow without prompting. Have your client ask before every `drop` and `delete` call. They are separate tools so you can gate them by name. Both refuse risky cases (see [Destructive](docs/semantics.md#destructive-drop-delete)), and `delete` cannot be undone. Back up your database before trying it on a library you care about.

## Tools

| Group | Tools |
| --- | --- |
| Read | `list_tasks`, `list_projects`, `list_tags`, `list_folders`, `list_perspectives`, `get_task`, `get_project`, `get_tag`, `get_folder` |
| Task writes | `add_tasks`, `edit_tasks` |
| Structure writes | `add`, `edit` (projects, tags, folders) |
| Destructive | `drop`, `delete` |

Example prompts: "What's flagged and due this week?", "Add these five tasks to the Groceries project", "Move everything tagged `waiting` in my inbox to the Follow-ups project", "Put the Renovation project on hold".

## Tool reference

The contract is generated from the Go types, tool descriptions and server instructions, so it cannot drift from the code:

- [docs/tools.md](docs/tools.md): every tool (rendered from the same data) with its description, input fields and output fields (type, required, enum, default).
- [docs/semantics.md](docs/semantics.md): behaviour a schema cannot express (null-clears, date handling, ambiguity rules, repetition, review, destructive checks).
- [docs/tools.json](docs/tools.json): the machine-readable contract, the server instructions and the MCP `tools` array as served by `tools/list` (each tool's `inputSchema` and `outputSchema` are JSON Schema). MCP has no OpenAPI equivalent; this is it.

## Troubleshooting

- **`unavailable`, "OmniFocus is not running"**: start OmniFocus and retry.
- **`unavailable`, "not authorized to control OmniFocus"**: allow the host app under System Settings > Privacy & Security > Automation. If no prompt ever appeared, run `tccutil reset AppleEvents` (this resets Automation permission for every app) and try again.
- **A read failed with `timeout`**: OmniFocus was busy or the query too broad. Narrow the filters, set a limit, or retry later; do not retry in a tight loop.
- **A write failed with `partial`**: a write that times out or is cancelled may still finish, or partly apply, in OmniFocus. List the affected objects before retrying.
- Every failure is `{code, message, hint}`; follow the hint. See [docs/semantics.md](docs/semantics.md) for the codes.

### Configuration

Environment variables, read once at startup. Values are Go durations (`45s`, `2m`); an invalid or non-positive value stops the server with an error.

| Variable | Default | Bounds |
| --- | --- | --- |
| `OMNIFOCUS_MCP_TIMEOUT` | `30s` | one read call |
| `OMNIFOCUS_MCP_WRITE_TIMEOUT` | `120s` | one write call |

OmniFocus handles one script at a time, so the server runs one `osascript` process at a time. This serializes the processes, not OmniFocus's own work: after a killed write, OmniFocus may still be running the batch. A call queued behind another does not spend its own timeout while it waits. The wait ends when the client cancels the request (`notifications/cancelled`), when it disconnects, or when the calls ahead finish, each within its own timeout, so a deep queue can wait up to the number of calls ahead times the timeout. The SDK sets no per-request deadline.

## Development

```sh
make ready   # gofmt check, go vet, unit tests, build
make docs    # regenerate docs/tools.json and docs/tools.md after changing a tool
make live    # integration tests against the real OmniFocus
make mutate  # opt-in mutation testing (gremlins, all mutators via .gremlins.yaml); PKG=./internal/omni narrows it, DIFF=main mutates only code changed since main
```

Unit tests fake the script runner and never touch OmniFocus. `make live` needs OmniFocus running with Automation permission. It reads your database and creates, edits and deletes its own objects: tasks in an "MCP Sandbox" project (the project itself stays), an "MCP Sandbox Folder", `mcp-test-*` folders, tags and projects. Run it on a test database if you'd rather not have those appear in your sync.

Layout:

- `main.go`: stdio entry point.
- `internal/omni`: the bridge to OmniFocus, plus the embedded Omni Automation scripts in `js/`. Every call goes through one function. It passes arguments as a JSON literal that the script parses, so user values are never spliced into code. The script reaches `osascript` on stdin rather than argv.
- `internal/server`: tool registration and input/output types.

## License

[MIT](LICENSE)
