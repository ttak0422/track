---
name: track
description: Maintain a Track v1 vault. Use for selecting a vault, renaming notes, listing daily activity, diagnosing index issues, or coordinating several Track operations.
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

## Review activity

Use `track agenda` for today or `track agenda --date 2026-09-24` for the notes created or updated on a day. Read the returned notes before drawing conclusions. Checkboxes are ordinary Markdown.

## Diagnose and recover

- Inspect `ok` and `issues` from `track doctor`. Use `doctor --fix` only for an authorized repair after checking sync and backups. It can recreate a missing body as an empty file.
- Run `track reindex` to update the index. Report skipped files and `read_state.partial`. Use `--prune-missing` only after confirming the files were deliberately removed.
- Scope these commands to a registered vault with `--vault NAME`. Setting `TRACK_VAULT` alone can still allow both commands to visit every registered vault.
- For a requested deletion, confirm the target and use `track rm --id N`. Track moves the body and metadata to `.track/trash/`.

## Protect work across edits

Before a batch edit, confirm the target vault and inspect the affected notes. For a recovery copy, finish syncing, pause edits and use `track backup --out /path/to/backup.tar.gz` with an existing parent directory on independent storage outside the vault. Review the result before editing.

Read back the changed documents and verify affected links. Before sharing exported Markdown, inspect the code fences. Source text remains visible even if a legacy header requested results only.
