---
name: track-create-note
description: Create or update a Track v1 page, record or journal. Use to choose a document kind, reuse a title, append text, apply a template or link an attachment.
---

# Write a Track document

Confirm the destination with `track vault current`. For a registered vault, verify `track --vault NAME vault current` and keep the same `--vault NAME` on each command. Write only what the user requested and use their language for note content.

## Choose by purpose

Honor an explicit choice of kind. Otherwise, decide what the reader will return to, regardless of whether a person or an agent wrote the note.

| What the reader needs | Kind | Command |
| --- | --- | --- |
| An ordinary note, decision, design, plan or synthesis of several sources | Page | `track new` or `track new --kind page` |
| An observation, captured source, experiment result or work log from a particular time | Record | `track new --kind record` |
| A diary entry organized by day | Journal | `track journal` |

For example, preserve benchmark results in a record and link to them from a decision page. Reuse existing evidence. A simple memo usually needs only one page.

```sh
track new --kind record --title "Index benchmark 2026-09-24" --body "100 identical queries. Median latency was 12 ms."
track new --kind page --title "Index decision" --body "Adopt the new index. The median was below our 20 ms target. See [[Index benchmark 2026-09-24]]."
```

Pages and records share IDs and a vault-wide title namespace. The parent directory (`page/` or `record/`) determines the kind. Changing tags or properties does not move a document. If a legacy `note/` vault rejects a record, report the constraint. Converting the request into a page or migrating the vault requires a separate decision.

## Create or reuse

- Look up a title without creating anything with `track resolve --term "Index decision"`. Check `found`, `note_id` and `path`. Preserve an existing document's kind.
- `track new` rejects a duplicate title. If a page already uses the title of a proposed record, check the intended destination before appending evidence.
- `track open --title "Design notes" --body ""` reuses a matching page or record and creates a page when absent. Check `created`. This command has no `--kind` option. Passing a nonempty body or tags for an existing document fails.
- `track journal --body ""` opens or creates today's journal. Use `--offset -1` for yesterday and `--offset 1` for tomorrow. Other edits may already have created the day's journal. Use its returned ID for appends.

## Edit the body

Pass Markdown through stdin or `--body`. Track stores the title and tags separately. Use `track rename` to change a title and `track meta` for metadata. Keep frontmatter out of the body.

```sh
track new --title "Test plan" --tag project < plan.md
track append --title "Test plan" --body "Repeat with a larger dataset."
track append --title "Test plan" --tag review
```

An append can duplicate text. If the result is uncertain, read the body and tags before retrying. For a requested full replacement, inspect the current `body` with `track cite --id N` before `track update --id N < revised.md`. Reconcile intervening edits first.

## Apply a template or attach an image

List templates with `track template list`. `track template open --name meeting` creates a missing template. `track template new --name meeting` requires a new name. Templates live in `template/`. Track strips the leading directive during expansion.

```markdown
<!-- track-template
name: meeting
-->
# {{ title }}

{{ date }} / {{ id }}
```

Use `track new --kind record --title "Meeting 2026-09-24" --template meeting` without a body or piped input. `{{ parent }}` expands to the title of the document passed via `--parent-path`. Both pages and records expand `{{ kind }}` to `note`. With `open` and `journal`, a template applies only on creation.

Use the returned `ref` from `track asset import FILE` for a Markdown image and `vault_ref` for cover metadata. Keep the exact returned filename. To preserve a source version, use `track-source`.

## Verify the write

Check the returned ID and path, then read back the relevant text and links. On failure, inspect the exit status and JSON error before proceeding. Never redirect a failed write to a different vault. Report the title, kind and change.
