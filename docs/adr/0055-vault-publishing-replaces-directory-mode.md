# 0055. A vault can publish what a directory published

Status: Accepted

## Context

Published notes need stable addresses when their storage layout changes. A vault
checked into a public repository also needs a way to avoid recording which days
its authors worked. The [help vault](0059-help-site-is-a-vault-directory-mode-removed.md)
uses both features.

## Decision

- **A note may pin its published address.** A sidecar `slug:` freezes the URL a
  note is already reachable at; empty derives it from the id as before. One
  resolver decides a doc's slug and every surface that addresses a note — the
  bundle, the page writer, the link-resolution map, the OGP head — goes through
  it, so a pinned note is addressed consistently or not at all.
- **A vault may disable journals.** With `journal: false` in the vault config,
  indexing skips daily journals and `track journal` reports that they are disabled.

## Why the published slug keeps its current derivation

The multi-vault design contemplated prefixing the slug input with the vault name
so two vaults' slugs differ. That is not done here. The publishing unit is one
vault to one site, so two vaults' pages never share an address space, and
prefixing would move every already-published URL to buy nothing. Pinning covers
the case that actually needs an address to survive.

## Consequences

- A vault can now be the source of a published site that a directory used to
  serve, with its URLs intact.
- Sidecar metadata gains a version (v8) for `slug`. Older builds reject a sidecar
  that carries one, which is the established behaviour for a newer version.
