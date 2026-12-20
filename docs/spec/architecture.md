# Architecture

track is a journal and Zettelkasten note tool built around a Go engine and a thin Neovim frontend.

## Source of Truth

The Go engine is the source of truth for note parsing, metadata loading, indexing, search, and link resolution.
The CLI, LSP server and goda.vim host share these engine packages.
The Neovim plugin delegates persistent behavior to those Go frontends instead of implementing state management itself.

Reusable engine code lives under `internal/track/*`:

- `config`: vault, database, note, and metadata paths; merges the machine config with the vault config `<vault>/.track/config.yml` (ADR 0050).
- `note`: note file parsing and versioned sidecar metadata.
- `store`: SQLite schema and queries.
- `index`: filesystem scan, metadata ingestion, and link graph rebuilds.
- `link` extracts `[[...]]` references from note text.
- `fence` detects Markdown code boundaries for links, formatting, export and dashboard rendering.
- `site` builds the read-only Web snapshot, including resolved charts and optional static applications.
- `metrics` and `viewspec` read observations and prepare charts. External collection tools live in [Track Lab](https://github.com/ttak0422/track-lab).

The CLI layer under `internal/cli` handles argument parsing, command routing, and JSON output.
`cmd/track/main.go` is only the process entry point.
The LSP layer under `internal/track/lsp` handles JSON-RPC, document link requests, definition requests, completion, and open document text.
`cmd/track-lsp/main.go` is only the LSP process entry point.
The editor opens ordinary Markdown files. A GUI such as nagi can resolve local images from the buffer path. The [Web reader](web.md) uses the same read-only data bundle for local browsing and external static publication. The CLI also exports standalone HTML.

## Data Flow

1. A command creates or updates a markdown note in the vault.
2. Per-note metadata is written under `.track/notes/`.
3. The indexer parses note bodies and metadata.
4. The SQLite cache index under the user cache directory is updated.
5. Neovim uses goda.vim for title lookup, the CLI for document creation and the LSP server for navigation and rename.

## Neovim Frontend

The Lua plugin is intentionally thin:

- It resolves the `track`, `track-lsp` and `track-goda` binaries.
- It resolves the vault from the user config file or `setup({ vault_dir = ... })`, defaulting to `$HOME/track` when neither is set (ADR 0015); `TRACK_VAULT=<path>` selects the active vault by path, which is how an unregistered vault is addressed (ADR 0061).
- It registers the `:Track` dispatcher command with subcommands such as `:Track open`, `:Track follow`, and `:Track journal`.
- Markdown display, wrapping and conceal follow Neovim and its GUI.
- It starts `track-lsp` for markdown buffers under the vault.
- It underlines resolved links. The LSP server reports unresolved links through diagnostics.
- It follows links through `textDocument/definition` and completes titles inside `[[` through `textDocument/completion`.

Persistent behavior should stay in the Go engine unless there is a clear reason to duplicate it in Lua.

## Packaging

Nix packages the following components.

- `track-cli` installs the CLI, `track-lsp` and `track-goda` together.
- `track` supplies the Neovim plugin with paths to the matching binaries.
- `track-skills` provides the CLI workflows as files for agents. See [Agent workflows](agent-workflows.md).

The Nix-built plugin can invoke these binaries without adding them to `$PATH`.
