# 0049. A published site's config travels with its content

Status: Accepted. See [ADR 0059](0059-help-site-is-a-vault-directory-mode-removed.md) for the help vault.

## Decision

A site should keep its home page, hierarchy and presentation when it moves to a new host.
Store the site's `web.home` in the vault configuration. Store each page's icon, tags, cover
and parent in its sidecar. The [configuration split](0050-vault-owned-configuration.md)
lets CI and a contributor's machine publish the same content.

Keep deployment choices such as `--base-url`, `--out` and `--frontend` on the command line.
Changing the destination should leave the vault untouched.
