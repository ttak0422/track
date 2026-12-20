---
name: track
description: Maintain a Track v1 vault. Use for selecting a vault, renaming notes, updating tasks, diagnosing index issues, managing generations, or coordinating several Track operations.
---

# Maintain a Track vault

Run `track vault current` before writing. For a registered vault, use `track --vault NAME vault current` and keep that selector on every command. See [CLI and vault selection](references/runtime.md) for output formats and isolation.

Use the relevant skill for a specific task.

| Task | Skill |
| --- | --- |
| Choose a page, record or journal and write to it | `track-create-note` |
| Search, resolve a link or read a passage | `track-search-notes` |
| Comment on a passage or manage a thread | `track-comment` |
| Save a source version or cite fixed evidence | `track-source` |
| Migrate a legacy vault into a separate copy | `track-migrate-v1` |

## Rename a note and verify its links

The title in Track's metadata identifies the note in title links. Editing an H1 only changes the body. Resolve the old title with `track resolve --term "Old title"` and use its `note_id`. The examples use ID 503.

```sh
track backlinks --id 503
track rename --id 503 --to "New title"
track resolve --term "New title"
track backlinks --id 503
```

Confirm that the new title resolves to the same ID. Inspect the backlinks and affected passages. Leave the metadata in `.track/notes/` and the index to the CLI.

## Change a task

Read the latest body with `track cite --id 503`. Identify the task by its text and one-based line number.

```sh
track toggle --id 503 --line 14 --state check
```

Use `check` to mark a task done and `uncheck` to clear it. Omitting the state toggles the checkbox. Check `checked` and `changed` in the result. If the response is lost, reread the line before repeating the operation.

## Diagnose and recover

- Inspect `ok` and `issues` from `track doctor`. Use `doctor --fix` only for an authorized repair after checking sync and backups. It can recreate a missing body as an empty file.
- Run `track reindex` to update the index. Report skipped files and `read_state.partial`. Use `--prune-missing` only after confirming the files were deliberately removed.
- Scope these commands to a registered vault with `--vault NAME`. Setting `TRACK_VAULT` alone can still allow both commands to visit every registered vault.
- For a requested deletion, confirm the target and use `track rm --id N`. Track moves the body and metadata to `.track/trash/`.

## Protect work across edits

Before a batch edit, inspect the generations and `cursor` with `track gen list` and pending changes with `track gen status`. If generations are enabled, `track gen increment` saves a snapshot and discards any generations ahead of the cursor. Check that history first.

Use `track gen peek --gen 2 --id 503` to read earlier Markdown without restoring it. Compare with the current body before restoring a passage. Both `track gen undo` and `track gen redo` affect the whole vault, including other pending changes.

Generations cover notes, journals and note metadata. To include assets, saved source versions and comments, run `track backup --out /path/to/backup.tar.gz` with an existing parent directory outside the vault.
