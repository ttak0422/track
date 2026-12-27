# Export Specification

This document describes how track writes a note out to a portable format. The current target is Markdown. The design rationale is [ADR 0011](../adr/0011-markdown-export-pipeline.md).

Export reads the source documents and metadata. Batch export refreshes the derived
index before selecting documents and never edits vault files.

## Scope

Single-note export flattens wiki links. [Batch export](#batch-export) knows its
document set and renders links between the copies as relative Markdown paths.

## Pipeline

Export runs in five stages:

1. **Load** — read the note body and its sidecar metadata. Split off legacy `<!--track ... -->` footmatter if present, keeping only the body.
2. **Scan** — recognize fenced code first, then extract wiki links and action links from prose.
3. **Transform** — replace each scanned span with the renderer's output. Plain Markdown lines pass through unchanged.
4. **Assemble** — optionally prepend a metadata frontmatter block, then the transformed body.
5. **Emit** — write to stdout, a file, or a new directory for a batch.

The single-note Markdown renderer flattens wiki links. The Web renderer keeps them for navigation.

## Element Handling

### Headings

ATX headings pass through unchanged. Body headings are content; the exported title, when requested as frontmatter, comes from sidecar metadata.

### Wiki links

The single-note renderer flattens `[[...]]` links to plain text without a dictionary lookup.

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

## Single-note options

| Option | Default | Effect |
| --- | --- | --- |
| `--frontmatter` | off | Prepend a YAML metadata block. |
| `--out <file>` | stdout | Write to a file instead of stdout. |

## CLI

```sh
track export (--id <n> | --title <s> | --path <p>) [--out <file>] [--frontmatter]
```

The target note is given by `--id`, by `--title` (resolved through the keyword dictionary like other commands), or by `--path`. The rendered Markdown is written to stdout. With `--out`, it is written to the file instead and the command prints `{"path": <file>}` as JSON, matching the other commands.

## Batch export

```sh
track export (--all | --tag TAG | --query TEXT [--scope S]) [--include-journals] --out NEW_DIR [--frontmatter]
track export --id N --id M ... --out NEW_DIR [--frontmatter]
```

Batch mode considers indexed documents in the active vault only. `--all` selects
pages and records (legacy notes included). `--tag` matches an exact sidecar or
inline tag, optionally prefixed with `#`. `--query` uses the regular search
engine with `all` (default), `title`, `body` or `path` scope and no interactive
result cap. These three selections exclude journals by default. Add
`--include-journals` to include matching journals, including day, month and
year hubs. Explicit IDs are repeatable or comma-separated and may name
journals directly. A single ID always selects single-note mode.

The success object has `path` (the requested directory), `files` (an ID-ordered
array of `{"id":101,"path":"101.md"}`), `linked` and `flattened` (document link
counts). All filenames derive from IDs. The output contains only the selected
Markdown files, with the same optional frontmatter as single-note export.

The directory renderer resolves title and explicit ID links using the complete
local dictionary and the vault's link format. It rewrites selected targets to
`[label](ID.md)`. A wiki heading adds a lowercase, dash-separated fragment
whose support depends on the reader. Block links open the document. Existing
single-line relative Markdown links resolve from the physical source file and
keep queries, fragments and titles. Missing, ambiguous, unselected and
cross-vault document links become text. Includes never expand other documents.
Images, ordinary external links, inline code and fences stay in the source.
This is a local copy and offers no redaction of content, URLs or embedded paths.

The command performs a strict full refresh and pins one index snapshot. It
refuses indirect document or sidecar paths, duplicate IDs, an incomplete read,
missing explicit IDs and empty selections. It checks document and sidecar
versions again before publication. Pause editing and sync because these checks
cannot provide an atomic source snapshot.

The output parent must already exist outside the source vault. A private sibling
directory holds the files while their saved bytes are verified. An exclusive
rename on macOS or Linux publishes the directory without replacing a concurrent
writer's result. Unsupported platforms fail closed. On failure, check the
destination, resolve input or output conflicts and retry with an unused name.
An interrupted process can leave a hidden `.track-*.partial` sibling containing
private copies. Inspect and remove only the interrupted run's staging directory.

## Directory import

```sh
track import-dir --src DIR --out NEW_DIR [--apply TOKEN]
```

This command creates a new v1 copy from plain Markdown, following the separate
copy model of [ADR 0087](../adr/0087-v1-documents-and-workspace.md). It never
writes to an active vault, changes registration or merges with an existing
destination. It takes explicit source and output paths and refuses `--vault`.

### Preview

Without `--apply` the command only reads input. A successful JSON plan has
`applied: false`, canonical `source` and `destination`, `files`, `rewritten_links`,
`diff`, `skipped` and `token`. The diff contains complete before and after lines.
Keep the plan private. Line numbers are one-based in the source files.

- Enumerate visible regular UTF-8 `.md` files recursively, including uppercase
  extensions. Ignore dot names and non-Markdown files. Refuse a `.track` marker,
  a visible symbolic link, legacy footmatter, incomplete reads and empty input.
- Assign pages in relative path order. The first ID is the preview's Unix
  second multiplied by 1,000. Later IDs advance by one. Creation dates use the
  preview day in UTC. A new preview can assign a new set of IDs.
- Each file entry contains the relative `source` name, source `sha256`, page `id`
  and `path`, `title` and `title_source`. Prefer the first ATX H1, then the
  frontmatter title, then the filename stem. Headings and YAML remain in the
  body. Duplicate titles and titles reserved by `id-v1` fail the plan.
- For top-level files only, pin `slug` using the previous directory publisher's
  one-based ordering of filename stems and the existing `site.PublishID`
  formatter. Restoring those URLs requires the same set of top-level names.
  Duplicate top-level stems are invalid. Nested pages use normal ID-based URLs.

Relative inline Markdown links to imported files retain their labels, titles,
queries and fragments. The new destination is the numeric file in `page/`.
Wiki references and includes to unique local titles, basenames and relative
paths become `id-v1` links with labels and anchors preserved. Bare ambiguous
keys fail the plan. Use an explicit `./` or `../` path to disambiguate. Missing
document targets, qualified wiki references and unsafe labels stay in place
and appear in `skipped`. No link triggers a file read. Fences, inline code,
images and external URLs stay intact. Reference definitions, assets and
legacy site settings are outside the conversion scope.

### Apply and recovery

`--apply TOKEN` rebuilds the preview. The token binds both resolved directories,
the input names and hashes, the assigned IDs, link conversions and all planned
file bytes. An unmatched token fails without publishing. Pause concurrent
edits and sync until the copy is verified.

A private directory holds `page/<id>.md`, versioned sidecars,
`link_format: id-v1` settings and a relative `.track/import-dir.json` array matching `files`.
The command initializes the remaining v1 directories, builds a strict temporary
index, reads the pages back, rescans the source and verifies the saved bytes.
The same no-replace directory publication and recovery limits as
[batch export](#batch-export) apply. A successful result has `applied: true`.
Inspect the copy before switching clients. The original files remain available
for rollback.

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

- **Additional renderers** (e.g. HTML). Formats that need paragraph or list structure would require extending the Scan stage, not just the renderer (see [ADR 0011](../adr/0011-markdown-export-pipeline.md)).
- **Per-note export exclusion** (an `org`-style `:noexport:` equivalent) so a note can opt out of batch export. This is no longer speculative: `export-site --all` already ships one exclusion, and it is hardcoded — journals, because indexing writes them without anyone asking and the set of them records which days their author worked. That is the right default and the wrong shape for a rule; a sidecar opt-out would state it once, per note, and let `--all` mean "every note that has not opted out" instead of "every note, except the kind we decided about in code".
