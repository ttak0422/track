# Local vault backup

`track backup` writes a portable gzip-compressed tar archive of canonical vault files,
with their bytes unchanged. It leaves the vault and SQLite cache untouched and does
not upload anything. Use [export](export.md) for presentation copies of individual notes.

```sh
track backup --out /independent-backup/track-2026-11-01.tar.gz
track backup --vault work --out /independent-backup/work.tar.gz
track backup --all-vaults --out /independent-backup/all.tar.gz
track backup --out /independent-backup/latest.tar.gz --overwrite --timeout 10m
```

The destination's parent must already exist and be writable. Without `--overwrite`, an
existing destination is an error, including one created by another process while the
backup runs. `--overwrite` replaces a regular file only after the complete archive has
been written, flushed, and checked. The destination directory is then synced before
success is reported. Symlinks and directories are refused as destinations. A
same-directory temporary file is removed on normal pre-commit failure or deadline expiry
when the destination filesystem responds. Cleanup failures are reported on stderr. An
interruption such as killing the parent process or power loss can leave a
`.track-backup-*.partial` file; this is not a completed backup and can be removed when
no backup is running.

The default deadline is five minutes for the worker, including machine-config
resolution, directory enumeration, reads, compression, and file flushing. All source I/O
runs in a separate, disposable process. The parent requests termination at the deadline
without waiting indefinitely for a blocked source filesystem read. SIGKILL is a request:
an OS-uninterruptible worker may remain until its syscall yields, and a delayed
filesystem operation can leave a staging file. Only the parent can commit the final
destination. Output-directory access and the final filesystem rename are outside the
worker deadline; an unavailable backup destination can itself stall, including during
cleanup after timeout. Thus a bounded parent response assumes destination metadata
operations remain responsive. The source deadline starts after the worker process has
started. This feature does not change other Track commands' handling of blocked I/O.

Success prints one JSON object with `path`, `complete: true`, `format_version`, `files`,
and `vaults`. Failure prints `error` JSON and exits nonzero; there is no partial-success
mode. Failures before commit leave no new final artifact and preserve an existing
complete archive. A rename error can have an uncertain outcome on a network filesystem;
inspect the final path before retrying. If the rename succeeds but directory sync fails,
the error includes `commit_state: "committed"` and `durability: "uncertain"`: a complete
new archive is visible, but its directory update has not been confirmed durable. The
previous archive has already been replaced in that case; no rollback is claimed. macOS
and Linux use an atomic no-replace rename by default; unsupported destination filesystem
semantics fail closed. Atomic visibility and power-loss durability still depend on the
filesystem and storage hardware.

## Selection and archive contents

Without `--all-vaults`, only the active vault is exported, using the normal machine
configuration / `TRACK_VAULT` selection. `--vault NAME` selects a registered vault and
may appear before or after `backup`. `--all-vaults` includes every registered vault and
the active vault if it is unregistered; it cannot be combined with `--vault`. Every
selected vault must be available or the entire operation fails.

A single vault lives under `vault/`. Multiple vaults live under `vaults/0001/`,
`vaults/0002/`, etc., with an additional `vaults/active/` for an unregistered active
vault. The manifest maps each archive prefix to its registry name. Files with the same
note ID or asset name in different vaults remain separate. Original absolute vault
paths are not written into the manifest.

The following top-level directories, recursively, are included:

| Directory | Canonical state preserved |
| --- | --- |
| `page/`, `record/`, `journal/`, legacy `note/` | Original bodies, including legacy embedded metadata and sync conflict copies |
| `template/` | Template bodies and directives |
| `assets/` | Images, PDFs, attachments and other assets |
| `data/` | Canonical observations / JSONL data |
| `calendar/` | Archived event records, revisions and deleted content |
| `apps/` | Vault-local static app files; browser localStorage is outside the vault |
| `.track/` | Configuration, note sidecars, comments, trash, source versions and retained history such as `gen/`, `requests/` and `timelines/` |

A v1 vault requires `page/` and `record/`. Legacy vaults use `note/`. Both layouts also
require `journal/`, `template/`, `assets/`, `data/` and `.track/notes/` as real directories.
`calendar/`, `apps/`, vault configuration and optional history directories need not exist.
Unsupported entries directly under the vault root cause an error instead of being silently omitted or swept
into the archive. This strict first version does not support custom root layouts; it has
no option to bypass that check. Root `.git` entries and regular `.DS_Store` files are
explicitly excluded; unexpected directories, links or special entries named `.DS_Store`
cause an error. The check also prevents accidentally backing up an arbitrary personal
directory with a partial Track layout.

The configured machine file itself is not included (placing that file or a hard link to
it inside an included directory causes an error): it can contain retired agent
credentials, local paths, cache locations, and display settings. The vault's config
schema has no credential fields, so `.track/config.yml` is preserved byte for byte
without parsing or rewriting it. This is not content scanning or redaction: independent
copies of machine configuration and any secrets written in vault files remain included.
Review vault content and protect the resulting archive accordingly. No external paths,
environment values, machine-owned palette, SQLite databases, WAL/SHM files or caches are
followed. Renamed titles and current identities live in bodies and sidecars; Track has
no separate vault UUID or rename ledger. Registry names are machine-owned identity and
are retained in the manifest so cross-vault links can be restored with the same names.

Tar entries are only regular files and directories with relative paths. Symlinks,
special files and paths containing backslashes are refused, including links within the
vault. Reads, staging and staging cleanup are anchored at `os.Root`. Parent and worker
validate the destination directory identity, and the requested output path is checked
again before commit. Concurrent namespace changes after the last check cannot be
prevented without broader filesystem coordination. Final file opens use no-follow and
nonblocking flags. Output archives are created with mode `0600`; archive members use
owner-only file/directory permissions, preserving owner executable bits. Ownership,
ACLs, extended attributes, hard-link identity and provider metadata are not preserved.
File bytes and modification times are preserved; this is a logical vault backup, not a
filesystem image.

## Completeness and concurrent writes

Every file has an inventory entry with its archive path, byte size and SHA-256. Empty
directories are included. Files are checked before and after copying, with inode
identity, size, mode, modification time and change time. A second directory inventory
checks for changes, additions, removals and replacements after copying. A missing,
unreadable, unsupported or observably changing entry fails the backup and discards its
temporary output.

On macOS, known `UF_DATALESS` placeholders and legacy `.icloud` stubs are refused before
opening their contents. Other providers can represent placeholders as ordinary files:
availability cannot be determined universally. The worker deadline bounds an unavailable
read, but it cannot guarantee that every provider avoids hydration. The command never
explicitly requests a provider to download files.

The manifest's `complete` means all supported canonical files observed locally were
copied and checked. `completeness_scope` states that it does **not** verify remote sync
completion or detect data already absent before the backup started. It preserves
malformed or legacy data as-is rather than "repairing" it. It does not diagnose missing
note/sidecar pairs; use read-only `track doctor --vault NAME` separately when
investigating divergence. A locally empty but initialized vault can be backed up; the
archive cannot reconstruct data that was already lost.

This is **not an atomic filesystem snapshot**. A writer can change files after its last
check, and multi-file edits that were already partly complete when the scan began may
look stable. Finish synchronization and pause editing before running a backup. The
manifest records the copy interval and consistency model. No source files are deleted or
moved, and no locks are acquired that could make other Track operations wait for this
feature.

## Inspect and restore into a new directory

There is intentionally no command to restore over a live vault. First inspect and
extract a trusted archive into a new, isolated directory:

```sh
tar -tzf /independent-backup/track-2026-11-01.tar.gz
mkdir /separate-recovery/inspection
tar -xzf /independent-backup/track-2026-11-01.tar.gz -C /separate-recovery/inspection
```

Read `manifest.json`: `format` must be `track-backup`, `version` must be supported
(currently `1`), and `complete` must be true. Check each file's byte size and SHA-256
against `entries` before use. The tests exercise both Go's tar reader and the installed
`tar` tool, then compare all restored body, sidecar, asset, config, history, event and
data bytes/checksums.

The extracted `vault/` directory (or an individual `vaults/<prefix>/`) is the new vault
root: do not flatten the `.track/` directory or merge different vaults. Keep existing
vaults untouched. Manually register recovered vault roots under the manifest's original
names in a new machine configuration when cross-vault links are needed. Reapply required
machine-local environment overrides separately; they were intentionally not archived.
After verification, Track can build fresh indexes against the recovered directory;
the archive includes no index. Recovery restores old generation and calendar files as
archived data. Track v1 has no command to load an archived generation or edit an event.

Place or copy backups to independent storage. An archive beside the original data on the
same failing disk or sync account does not protect against loss of that storage.
Destinations inside any selected source vault, including symlink aliases, are always
refused to prevent self-inclusion. The command cannot determine whether two different
paths share a disk or synchronization account. Tar.gz is compression, not encryption;
use the protection of your chosen backup destination for sensitive content, including
old generations and deleted notes.