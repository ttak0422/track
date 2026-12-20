# 0050. Keep note settings with the vault and paths on the machine

Status: Accepted.

## Context

A work vault and a public help vault can use different property schemas and templates.
The same vault can live at different paths on two machines. Publishing the vault in CI
should use the same note metadata as publishing it locally.

## Decision

- The machine configuration (`TRACK_CONFIG`) selects vaults and the cache directory.
  [ADR 0064](0064-the-index-location-is-always-derived.md) describes how the index path is derived.
- The optional `<vault>/.track/config.yml` travels with the notes. It owns settings such as
  `properties`, `icons`, `default_template`, `capture_inbox`, `archive_note` and `web.home`.

Both files reject unknown keys. A vault-scope key in the machine file is a hard error naming the new
location; a machine-scope key in the vault file is a hard error naming the offending key. There is no
fallback layer and no merging of the same key from both files: every key has exactly one home.

Environment overrides keep their existing test/one-off role and precedence (env > file > default),
whichever file the key lives in.

## Why keys with paths or commands never move into the vault

A vault is synced and clonable — that is its point. So a vault must not be able to say what runs on
the reader's machine, or where that machine reads and writes.

Neither configuration file can name a command. Machine-specific paths belong only in the
machine schema. This prevents a cloned vault from redirecting writes to a path chosen by
someone else.

## Consequences

- Long-lived processes (LSP, `track web`) read config at startup, so editing a vault config requires
  a restart, same as the machine config before.
- Existing machine configs carrying vault-scope keys fail loudly on upgrade and must move those keys
  into `<vault>/.track/config.yml`. This is a deliberate breaking change; a silent fallback would
  leave the ownership split fictional.
