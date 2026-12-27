# Export Specification

This document describes how track writes a note out to a portable format. The current target is Markdown. The design rationale is [ADR 0011](../adr/0011-markdown-export-pipeline.md).

Export is read-only with respect to the vault: it never rewrites the source note, its sidecar metadata, or the index.

## Scope

The current implementation exports a **single note** per invocation. Batch export (whole vault, a tag, or a search result) is future work; see [Future](#future).

Because only one note is exported, cross-note link targets are not known, so links are not rewritten into paths. They are flattened to plain text (see [Wiki links](#wiki-links)).

## Pipeline

Export runs in five stages:

1. **Load** — read the note body and its sidecar metadata. Split off legacy `<!--track ... -->` footmatter if present, keeping only the body.
2. **Scan** — recognize fenced code first, then extract wiki links and action links from prose.
3. **Transform** — replace each scanned span with the renderer's output. Plain Markdown lines pass through unchanged.
4. **Assemble** — optionally prepend a metadata frontmatter block, then the transformed body.
5. **Emit** — write to stdout (default) or to a file (`--out`).

The Markdown renderer flattens wiki links. The Web renderer keeps them for navigation.

## Element Handling

### Headings

ATX headings pass through unchanged. Body headings are content; the exported title, when requested as frontmatter, comes from sidecar metadata.

### Wiki links

`[[...]]` links are flattened to plain text. No dictionary resolution happens, so export does not depend on the index.

| Source | Output |
| --- | --- |
| `[[Go]]` | `Go` |
| `[[Go\|ゴー]]` | `ゴー` |
| `[[note#heading]]` | `note` |
| `[[note##bar\|Label]]` | `Label` |

The display text wins when present; otherwise the note key is used. The heading anchor is dropped. Links inside fenced code blocks are not touched (the parser already skips fences).

### Markdown action links

Template-backed action links cannot be evaluated outside track, so they are removed:

| Source | Output |
| --- | --- |
| `[今日のjournal](<journal?offset=0>)` | `今日のjournal` |
| `[会議](<note?template=mtg&title=...>)` | `会議` |
| `<journal?offset=0>` (no label) | *(removed)* |

A labeled action link is flattened to its label; a bare angle-bracketed action with no label is dropped entirely.

### Code fences

Export preserves fenced code verbatim, including the full opening line and its language or
other arguments. A matching close uses the same marker and at least as many backticks or
tildes as the opening fence. A longer outer fence protects shorter examples inside it.
Track never evaluates the code or inserts stored output.

**Review older notes before sharing.** Export includes the full source even if a legacy
block specifies `:exports none` or `:exports results`. Remove sensitive content from the copy
before publishing.

### Legacy footmatter

A trailing `<!--track ... -->` block is removed during Load and never appears in output.

### Metadata

By default no metadata is emitted; the output is the body only. With `--frontmatter`, a YAML frontmatter block is prepended:

```markdown
---
title: ...
created: ...
tags: [...]
---
```

Only non-empty `title`, `created`, `tags`, `description` and `image` fields appear in frontmatter.

## Options

| Option | Default | Effect |
| --- | --- | --- |
| `--frontmatter` | off | Prepend a YAML metadata block. |
| `--out <file>` | stdout | Write to a file instead of stdout. |

## CLI

```sh
track export (--id <n> | --title <s> | --path <p>) [--out <file>] [--frontmatter]
```

The target note is given by `--id`, by `--title` (resolved through the keyword dictionary like other commands), or by `--path`. The rendered Markdown is written to stdout. With `--out`, it is written to the file instead and the command prints `{"path": <file>}` as JSON, matching the other commands.

## Backup archives

Use [`track backup`](backup.md) for recovery. Its checksummed archive includes bodies, sidecars,
assets, data and vault history. A presentation export alone cannot recover the vault.

## Static site export

Run `nix develop --command make site` for the interactive [Web reader](web.md). This builds the
Vite client and server renderer, runs `track export-site --frontend web/dist-static` and
prerenders real directory indexes. The default vault is `docs/help`. The output is `_site/`.
Set `SITE_VAULT` to a vault with a configured home, `SITE_BASE` to the deployment path
(e.g. `/track/`) and `SITE_ORIGIN` to its absolute URL for canonical and social links.
Use `SITE_CALENDAR=true` for activity pages or `SITE_SHARE=true` for sharing with a public origin.
The build publishes all non-journal notes plus the root. Only the bundled help enables the
counter app by default. Use a fresh output directory for custom `SITE_OUT` values.

Use `track export-site --all --root ID --out DIR` with a fresh output directory. The default
Go renderer produces standalone HTML, relative navigation and content-addressed attachments.
The landing page and note pages use the same published keys as the optional bundle format.
Markdown raw HTML is disabled. View Spec image attachments are rendered as SVG.
The home dashboard uses only the published notes. The interactive frontend also draws resolved
`viewspec` charts and `metrics-dashboard` panels.
The vault keys `web.home` and `web.icon` still select a landing page and favicon.

Use repeated `--id` for a selection. The root is always included and `--all` excludes journals.
The `--base-url` flag adds social metadata, sitemap and robots files. Vault apps are opt-in with
`--app NAME`. `--frontend DIR` writes the data bundle and client shell. Only that mode supports `--calendar` and `--share`.

### Publication scope and flag checks

Publish from a vault containing material approved for one audience
([ADR 0090](../adr/0090-publish-from-a-reviewed-vault.md)). Without `--all` or
`--id`, the resolved root is the entire selection. An explicit ID or root may
name a journal. `CONFIDENTIAL` does not change the selection. By default a
marked note is published, including its body in interactive search data.

`--reject-confidential` checks the loaded flags of every selected note, including
the explicit `--root` or configured `web.home`. Invalid flags or a normalized
`CONFIDENTIAL` value stop the build before creating the site directory. The CLI
returns a nonzero status and a JSON error identifying the note by ID. Other
notes in the same vault do not participate in the flag check. Normal indexing
and validation still run.

This option requires a previously absent `--out`. Reusing an older export can
leave earlier pages, assets and data in place. With `SITE_REJECT_CONFIDENTIAL=true`,
`make site` passes the option and leaves any existing `_site` in place. Set
`SITE_OUT` to a new path for each build. A later rendering or copy failure can
leave partial output. Deploy only a successful build as a complete replacement.

The check applies to site export only. It does not inspect prose, link labels,
images, attachment bytes, chart inputs, the frontend or app files for sensitive
information. It does not control access to the host or remove previous releases.

## Future

- **Batch export** of a whole vault, a tag, or a search result. With the export set known, wiki links can be rewritten as relative Markdown links (`[[a]]` → `[a](a.md)`) instead of being flattened — implemented as an alternative renderer rather than a change to the pipeline. The selection vocabulary already exists on the site exporter (`--all`, `--id`) and should be the same one here rather than a second spelling of it.
- **Additional renderers** (e.g. HTML). Formats that need paragraph or list structure would require extending the Scan stage, not just the renderer (see [ADR 0011](../adr/0011-markdown-export-pipeline.md)).
- **Per-note export exclusion** (an `org`-style `:noexport:` equivalent) so a note can opt out of batch export. This is no longer speculative: `export-site --all` already ships one exclusion, and it is hardcoded — journals, because indexing writes them without anyone asking and the set of them records which days their author worked. That is the right default and the wrong shape for a rule; a sidecar opt-out would state it once, per note, and let `--all` mean "every note that has not opted out" instead of "every note, except the kind we decided about in code".
- **Directory import.** Publishing a directory of plain Markdown was directory mode's job, and removing it (ADR 0059) removed that path with no command in its place: turning a directory into a vault today means writing `note/<id>.md` files and sidecars by hand, which is how `docs/help` was migrated. A `track import-dir` would assign ids, take each file's first H1 as the title, and pin `slug:` so an already-published directory keeps its URLs — the three things that migration actually did.
