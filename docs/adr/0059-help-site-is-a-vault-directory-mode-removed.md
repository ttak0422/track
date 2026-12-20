# 0059. The help site is a vault, and directory mode is gone

Status: Accepted

Follows [ADR 0049](0049-published-site-config.md) and
[ADR 0055](0055-vault-publishing-replaces-directory-mode.md).

## Decision

Publish `docs/help` with the same vault exporter used for other sites. Each note has
a body in `note/<id>.md` and metadata in `.track/notes/<id>.yaml`. The vault's
`.track/config.yml` selects the home page and disables journals.

- **`--all`** keeps the build in sync with the note list. It excludes journals
  so that a site does not disclose the days on which its authors worked.
- **`--root` defaults to `web.home`.** An explicit flag overrides the vault
  setting. Provide a root when the vault has no home page.
- **Pinned slugs** preserve published addresses independently of note IDs.

## Consequences

Find pages by title in the sidecars. For example, the CLI guide's title is in
[its metadata](../help/.track/notes/1785024003000.yaml) and the text is in
[the matching note](../help/note/1785024003000.md). Update both when adding or
removing a page. Build the site with `make site` and check that the build leaves
the help vault unchanged.
