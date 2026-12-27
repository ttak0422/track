# 0090. Publish from a reviewed vault

Accepted for v1. Extends [note flags](0074-note-flags.md) and the
[static publication model](0069-the-published-data-bundle-is-locked.md).

## Decision

Use a separate vault for each publication audience. Keep only reviewed material
in a vault built with `--all`. For a small release, select the landing note and
individual IDs explicitly. Keep `CONFIDENTIAL` as a label. Do not add a per-note
visibility field or silently drop marked notes from an export.

Offer `track export-site --reject-confidential` as an additional check. Refuse
the entire selection if its resolved landing note or any other selected note
has the flag. Check the metadata loaded for this build before writing the site.
Require a new output directory so that a narrower release cannot inherit pages,
data or attachments from a previous one.

## Why

The same note can carry a warning for a group allowed to read it. The public
help vault even includes a marked example on purpose. Treating the flag as
permission would change which documents those sites publish.

Omitting a page alone cannot keep its information private. A selected page can
repeat a private title in link text, quote a passage, or refer to the same
attachment. The interactive reader also distributes search text and other
data that a visitor can read. A name on a list of excluded notes cannot
classify that material.

## Consequences

Review content, metadata, referenced files, chart data and apps together.
Deploy only a successful build, replace the previous release and remove stale
files at the host. A public copy already downloaded cannot be recalled.
Use a host with access controls for a restricted audience.

Revisit per-note policy if a single source vault must serve multiple audiences
and separate reviewed copies prove impractical. Such a design needs explicit
rules for the landing note, references, shared assets and every generated
representation, with tests against the full release.
