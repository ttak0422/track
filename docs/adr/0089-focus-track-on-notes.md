# 0089. Keep note activity and retire unused execution workflows

Accepted for v1. Revises the feature choices in [ADR 0087](0087-v1-documents-and-workspace.md) and retains [Markdown in Neovim](0088-markdown-in-neovim.md).

## Context

Track Lab retired the memory consolidation workflow that used vault generations and orphan reports. The former agent gateway and interactive Web workspace also left behind execution records and reading state without active writers. The current clients edit Markdown in Neovim and read a local or published snapshot.

## Decisions

- Retire `track gen` and `graph --orphans`. Keep the local graph, backlinks, soft deletion, backups and pinned source versions. A backup is a recovery copy. It does not provide undo or redo.
- Retire the old request store, dispatch and settlement code and reading milestones. The CLI and official agent skills remain available. Reserve `dump` for debugging.
- Retire standalone calendar events and task management, including the task index, planning agenda, task history UI, board and editor controls. A checklist is Markdown. No external task manager is installed or required. Keep note activity in `track agenda`, journals, editor notifications, On this day and the reader's activity calendar.
- Retire Babel and the table query language. Search terms, note properties and regular Markdown code fences remain supported. Review exported source before sharing. Legacy export headers no longer suppress source or substitute stored results.
- Move the five `track-fetch-*` programs and element capture extension to [Track Lab](https://github.com/ttak0422/track-lab). They still produce the data or Markdown consumed by Track. Keep the dataset contract, ViewSpec, metrics, dashboards and static applications in Track.

## Existing vaults

No cleanup runs against a user's vault. Preserve archived files and unknown sidecar values through ordinary edits. The v1 migration converts current documents while copying old generation directories intact. Back up the original files before switching binaries, and keep the original vault for rollback. The old CLI can inspect an original snapshot if needed. A newer CLI rebuilds its own schema-specific index.

Remove retired calls from wrappers, cron jobs and editor mappings. Install the external fetchers separately where used. [The CLI guide](../help/note/1785024003000.md#upgrading-older-workflows) describes the changes for users.
