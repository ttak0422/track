# 0086. Use goda.vim for Neovim integration

## Status

Accepted for v1. See [ADR 0088](0088-markdown-in-neovim.md) for the editing model.

## Decisions

### Keep note titles unique and make rename easy to use

Carry forward the per-vault title uniqueness rule from [ADR 0010](0010-unique-titles-open-command.md). A note keeps its ID when its title changes. Opening an existing title still opens its note. When a user intends to create a distinct note and the title is taken, the editor should identify the existing note and let the user revise the proposed title with their draft intact.

Make rename accessible from a note and from a link to it in Neovim. Show the target and prefill its current title. A collision should keep the input open for correction. On success, use the existing [link rewrite rules](../spec/links.md) for local title references, preserve explicit labels, anchors and ID targets, and report the affected references. For example, renaming a linked note from “Storage” to “Vault layout” should leave a link to a section in that same note usable after reopening the source. Verify this with an unsaved source buffer as well as a closed file.

### Adopt goda.vim for Neovim integration

Use [goda.vim](https://github.com/Shougo/goda.vim) to connect Neovim to a Track Go plugin. Keep vault rules in the shared Go engine and keep the CLI available to scripts, as established in [ADR 0001](0001-go-cli-as-source-of-truth.md). Neovim owns the buffer, selection, input method and undo history. Start with rename as an end-to-end operation and share the same title validation and reference handling with the CLI.

The plugin and [LSP](0007-go-lsp-for-editor-navigation.md) share the Go engine. Each save or rename should have one writer. Check dirty buffers, conflict feedback and undo in Neovim.
