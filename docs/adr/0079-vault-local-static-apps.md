# 0079. Publish vault-local static apps by explicit selection

Status: Accepted

## Context

A vault may hold browser tools that the author wants to keep private. The local
[Web reader](../spec/web.md#local) serves documents and their referenced assets.
Publishing an application requires an explicit choice at export time.

## Decision

- A vault app is `apps/<name>/index.html` plus relative files. Names are stable lowercase segments
  matching `[a-z0-9][a-z0-9-]{0,62}`; they are not hashes of app content. No manifest or build system is
  required.
- `export-site` copies only explicitly allowlisted apps (`--app`, default none), preserving their
  directory structure, names, and bytes under `apps/`. A rebuild replaces that output tree, preventing
  a previously selected but now unselected app from remaining published. `/apps/<name>/` and
  vault-relative `apps/<name>/` links resolve under the site's base path; `--apps-base-url` optionally
  routes them to a separately hosted apps prefix.

## Consequences

- An app opens as a top-level page and can load scripts and styles using relative links.
- Publish only trusted code. Apps hosted on the same origin share browser storage.
  Use a separate origin when the apps need separate storage.
- The [static app guide](../help/note/1790486345000.md) includes a working counter.
