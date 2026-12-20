# 0060. A checkout can carry a vault, through the registry

Status: Accepted.

## Context

The [help site](0059-help-site-is-a-vault-directory-mode-removed.md) is a vault
inside this repository. `TRACK_VAULT=docs/help` selects it for one command.
A contributor may also want to address it by name while keeping a personal
vault active. A process-local registry entry allows this without changing the
machine configuration or trusting paths provided by a cloned vault.

## Decision

`TRACK_VAULTS_<NAME>=<path>` registers one vault for the process.

This follows the existing convention for settings such as `TRACK_CACHE_DIR`,
`TRACK_CAPTURE_INBOX` and `TRACK_DEFAULT_TEMPLATE`.

- **The name is derived, not chosen.** `vaults:` is plural in the config, so the
  variable is `TRACK_VAULTS_`. The suffix lowercases and maps `_` to the dash a
  vault name uses (`TRACK_VAULTS_TRACK_HELP` → `track-help`), which round-trips
  because an environment name cannot hold a dash and a vault name cannot hold an
  underscore.
- **Each variable sets the one thing it names.** A `TRACK_VAULTS_` entry adds a
  vault, or replaces the same-named one, and never displaces the rest of the
  registry.
- **Everything else is validated identically.** Absolute path, name pattern, and
  one name per vault: a second name for a directory the config already registered
  is the same ambiguity whichever side it arrives from, so it is the same hard
  error.
- **Registering is not selecting.** The active vault is untouched. Commands still
  read and write the user's own vault while the checkout's is reachable by name.

## Why the environment and not discovery

Walking up from `$PWD` for a `.track/` — the git/direnv shape — would need no
setup at all, and is a reasonable follow-up. It is not this change, for two
reasons.

The consent question is already answered here. The vault does not name itself;
the shell entering the checkout names it, and the user's `.envrc`, devshell hook,
or Makefile is where that consent already lives — direnv's per-file allow-list
being the clearest example.

And discovery does not actually reach the motivating case. `docs/help` is a
*descendant* of the repository root, not an ancestor of it, so standing at the
root finds nothing; only a downward scan would, and that stops being cheap or
predictable. The variable covers a vault anywhere, including one the search would
miss.

## Consequences

- A repository can ship a vault and have every contributor get it from the
  devshell or `.envrc` — no per-machine registration, no absolute paths in
  anyone's config.
- The derived index cache needs no plumbing: it is already keyed by a hash of the
  vault path, so a registered vault gets its own index automatically. The
  `TRACK_CACHE_DIR=.site-cache` in this repository's Makefile exists only to keep
  the help vault's index out of the developer's cache directory, and is optional.
- A vault reached this way can be the target of a cross-vault reference, which
  means a note in it can be linked from outside it by a name that only exists
  inside one shell. That is the same situation as any registry entry that is not
  on another machine, and resolves the same way: an unresolved qualified link.
- The registry is now assembled from two sources, so `Vaults()` and `Load()` both
  go through one `vaultEntries` overlay rather than reading `mc.Vaults` directly.
