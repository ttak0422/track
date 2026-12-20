# 0056. Drop semantic related-notes and its embedder command

Status: Accepted

## Decision

Keep note search local to the index. A vault may be cloned from an untrusted source,
so opening it or searching its contents must never launch a program selected by its
configuration or send note text to that program. The [configuration split](0050-vault-owned-configuration.md)
keeps command execution out of both configuration schemas.

## Consequences

`track search` uses titles and the [body index](0045-fts5-body-search.md).
The cache has no embeddings table. Rebuilding it leaves the vault files intact.
