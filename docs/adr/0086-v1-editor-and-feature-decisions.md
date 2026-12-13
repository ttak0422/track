# 0086. Use goda.vim for Neovim integration and streamline the v1 feature set

## Status

Accepted for v1. Implementation will proceed through separate pull requests targeting the `v1` branch.

## Context

Track v1 aims to let a reader edit formatted text in place and comment on a selected passage. The first client is Neovim. Its existing Lua plugin uses both the CLI and the Go LSP server. The document format and editing contract will inform the later Web design.

## Decisions

### Retire Agent Timeline and the Rust GPUI experiment

Retire the Agent Timeline feature described in [ADR 0084](0084-explicit-agent-timeline-records.md) and [ADR 0085](0085-normal-session-timeline-adapter.md). This covers `timeline-project`, `timeline-session`, their hook and API integrations, and the project views in Neovim and Web. Preserve existing `.track/timelines/*.json` files when migrating a vault. The [history of checkbox tasks](../spec/task-timeline.md) has its own data and commands. Research findings and work logs can be recorded as linked documents.

Retire the [Rust GPUI experiment](https://github.com/ttak0422/track/tree/99d8e6fb/experiments/gpui) and its dedicated packaging, tests and CI. Check for other consumers before removing shared Go functionality. The shipping [macOS app](../../desktop/README.md) uses AppKit and WKWebView. Its future belongs to the Web design discussion.

### Keep note titles unique and make rename easy to use

Carry forward the per-vault title uniqueness rule from [ADR 0010](0010-unique-titles-open-command.md). A note keeps its ID when its title changes. Opening an existing title still opens its note. When a user intends to create a distinct note and the title is taken, the editor should identify the existing note and let the user revise the proposed title with their draft intact.

Make rename accessible from a note and from a link to it in Neovim. Show the target and prefill its current title. A collision should keep the input open for correction. On success, use the existing [link rewrite rules](../spec/links.md) for local title references, preserve explicit labels, anchors and ID targets, and report the affected references. For example, renaming a linked note from “Storage” to “Vault layout” should leave a link to a section in that same note usable after reopening the source. Verify this with an unsaved source buffer as well as a closed file.

### Adopt goda.vim for Neovim integration

Use [goda.vim](https://github.com/Shougo/goda.vim) to connect Neovim to a Track Go plugin. Keep vault rules in the shared Go engine and keep the CLI available to scripts, as established in [ADR 0001](0001-go-cli-as-source-of-truth.md). Neovim owns the buffer, selection, input method and undo history. Start with rename as an end-to-end operation and share the same title validation and reference handling with the CLI.

The integration design still needs to assign individual operations between goda.vim and the [existing LSP](0007-go-lsp-for-editor-navigation.md). Each save or rename should have one writer. Verify dirty-buffer handling, conflict feedback and undo in Neovim before extending the approach to rendered text and range comments. Vim compatibility can be evaluated separately.

## Follow-up

Decide the on-disk representation for final documents, research records and range comments alongside the Neovim editing model. Revisit Web once those contracts are settled.
