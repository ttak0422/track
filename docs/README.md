# Documentation

This directory contains durable project knowledge that should be committed and shared across agents and contributors.

The [published help](https://ttak0422.github.io/track/) comes from the [help vault](help/)
in this repository. The CLI guide explains how to [update workflows](help/note/1785024003000.md#upgrading-older-workflows)
and [migrate a vault to v1](help/note/1785024003000.md#move-an-existing-vault-to-v1).

## Specifications

- `roadmap.md`: candidate feature TODOs and discussion state.
- `spec/architecture.md`: implementation architecture and package boundaries.
- `spec/agent-workflows.md`: CLI workflow contract for agents and automation.
- `spec/storage.md`: vault layout, sidecar metadata, and SQLite cache shape.
- `spec/links.md`: `[[...]]` link syntax, keyword resolution, and link graph behavior.
- `spec/templates.md`: template file format, substitutions, and creation flows.
- [Backup](spec/backup.md) covers recovery copies of canonical vault files.
- `spec/export.md`: single-note Markdown export rendering and options.
- [ADR 0088](adr/0088-markdown-in-neovim.md) describes the move to ordinary Markdown in Neovim.
- `spec/visualization.md`: Canonical Data Model, View Spec, and chart rendering.
- [Track Lab fetch tools](https://github.com/ttak0422/track-lab) convert external data into the Canonical Data Model.

## Agent guides

- `agents/domain.md`: domain docs layout.
- `agents/issue-tracker.md`: GitHub Issues as the triage surface.
- `agents/triage-labels.md`: the canonical triage labels.

## ADRs

`adr/` holds the numbered architecture decision records, newest last. The filenames state the
decision, so browse the directory rather than a list here — a hand-maintained index goes stale
the moment an ADR lands.

## Not Here

Daily scratch notes, rough ideas, and private agent transcripts should stay in ignored local paths such as `.local/` or `devlog/`.
