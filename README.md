<p align="center">
  <img src="docs/assets/logo.png" alt="track" width="320" />
</p>

> [!CAUTION]
>  Please note that this is currently in an experimental phase. Destructive changes may be apply.

A journal + Zettelkasten note tool: a Go CLI/LSP engine with a SQLite index, plus a thin Neovim frontend.

The Go engine is the source of truth — it parses notes, maintains the index, and resolves links.
Use the CLI for scripts and the Neovim plugin with `track-lsp` for navigation and editing.
In nagi, open the same Markdown files directly. A page in `page/` and a record in `record/`
can both show `![Diagram](../assets/diagram.png)`. Use the `ref` from `track asset import`
in Markdown and its `vault_ref` in cover metadata.

**Documentation: <https://ttak0422.github.io/track/>** — [Markdown in nagi](docs/help/note/1785024017000.md),
[CLI and v1 migration](docs/help/note/1785024003000.md), activity by date and attachments.

## Read-only Web reader

Use `track web` to browse a local vault at `http://127.0.0.1:8765`. In Neovim, run
`:Track web` and `:Track webStop`. Edit Markdown in Neovim and reload the browser to see
saved changes. The Nix package includes the interactive reader.

To publish the bundled help, run `nix develop --command make site` and deploy only `_site/`.
For another vault, check the [Web reader guide](docs/help/note/1791109000000.md) before
choosing the notes and assets to publish.

## Layout

```
cmd/track/main.go        # thin CLI entry point
cmd/track-lsp/           # LSP server entry point
internal/cli/            # argument routing -> engine -> JSON
internal/track/          # engine (config, note metadata, store, index, link, lsp)
web/                     # read-only browser UI and static prerenderer
lua/track/               # Neovim frontend (config, client, lsp, follow, ...)
nix/apps/                # `nix run .#test-nvim` launcher
flake.nix                # Go CLI + Vim plugin packaging
```

## Agent skills

For a local MCP client, configure `track mcp --vault work` to search one registered
vault, inspect outlines and quote working or saved text. The client can read the
entire selected vault. See the [MCP server guide](docs/help/note/1798548300000.md)
for setup, index preparation and citation examples.

The [Track plugin](plugins/track/skills/) ships with the CLI. It covers choosing a page, record
or journal, creating and finding notes, comments, versioned sources, vault maintenance and
v0 migration. [Track Lab](https://github.com/ttak0422/track-lab) adds optional Markdown
authoring, research, writing and project workflows.

```sh
track skills                         # list the bundled names
track skills --out ./track-skills    # export to a new directory
```

Use the exported directories, the Codex or Claude Code plugin in this checkout, or
`nix build .#track-skills`. They contain the same skill files. See
[installation and updates](docs/spec/agent-workflows.md#installing-skills) for a local install
and a Home Manager example with optional Lab skills.

## Upgrading older workflows

Before switching to v1, read the [upgrade guide](docs/help/note/1785024003000.md#upgrading-older-workflows)
and [create a checked copy of your vault](docs/help/note/1785024003000.md#move-an-existing-vault-to-v1).
Review exported Markdown before sharing it. Code fences include their full source.

## Data safety

Note bodies are plain `.md` files, but their metadata (title, tags, creation date and properties) lives in sidecar files under `.track/notes/`.
The `.track/` directory is **authoritative** and cannot be fully rebuilt from the note bodies, so back it up and keep it in version control, just as you would `.git`.
The SQLite index is a disposable cache outside the vault. `track reindex --full` resets the cache schema in place and rebuilds it from note files and sidecar metadata, without unlinking databases held open by other Track processes.
See [docs/spec/storage.md](docs/spec/storage.md) for details.

For recovery copies, [`track backup --out /independent-backup/vault.tar.gz`](docs/spec/backup.md)
archives canonical vault files with a versioned checksum manifest. Keep the output on
independent storage; finish synchronization and pause editing before the backup.

## Platform support

The Nix flake supports Linux (`x86_64-linux`, `aarch64-linux`) and macOS on Apple Silicon (`aarch64-darwin`).
Intel macOS (`x86_64-darwin`) is no longer supported.

## Development

```sh
nix develop              # Go on PATH
go test ./...            # run the engine + CLI tests
go build ./cmd/track ./cmd/track-lsp  # build the Go binaries

nix build .#track-cli    # build the Go CLI and LSP binaries
nix build .#track        # build the Neovim plugin (references the CLI)
nix run .#test-nvim      # launch Neovim; the vault defaults to $HOME/track (TRACK_VAULT/config.yml override)

make site                # build the static help site from docs/help
```

The Nix-built Neovim plugin embeds goda.vim and the store paths of the matching `track`, `track-lsp` and `track-goda` binaries, so Nix users do not need to add them to `$PATH` manually.

Run `./scripts/deslop` for an optional check of Go, the TypeScript/JavaScript
workspace in `web/` and standalone Python scripts. Nix supplies a pinned
[deslop-please](https://github.com/deterministic-machines/deslop-please).
The root and `web/` each have a `.deslop-please.allow` for known findings.
Run `./scripts/deslop --all` to see them too. Remove entries as you fix them.

Design decisions live in [docs/adr/](docs/adr/), specifications in [docs/spec/](docs/spec/).

## License

MIT
