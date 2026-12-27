---
name: track-comment
description: Read or add a comment on a Track passage, reply to a thread, resolve or reopen a discussion, or reattach a comment after an edit.
---

# Comment on a passage

Confirm the active vault with `track vault current` in Track v1. Keep the same `--vault NAME` on each command for a named vault. Comments live in `.track/comments/` and leave the Markdown body intact.

## Identify the thread or passage

Resolve a title with `track resolve --term "Test plan"` and use its `note_id` in place of 503.

```sh
track comment list --id 503
track cite --id 503
```

- Inspect the document-wide `revision` and `threads` from `list`. Identify the thread by its `id`, `passage.quote`, surrounding text, `resolved` state and `messages`. Stop here for a read-only request.
- If the saved body has changed and `passage.repeated_context` is true, even a single surviving copy is ambiguous. Ask which passage to use before reattaching it.
- For a new or moved passage, decode the current saved `body` from `cite` without a version. Count zero-based UTF-8 bytes, including Markdown and newlines. The range includes `--start` and excludes `--end`. Use context to disambiguate repeated text.
- Use the first 32 hexadecimal characters of this response's `content_hash` for `--etag`. Recompute it after an edit. If the editor differs from the saved body, preserve unsaved changes and confirm the intended passage.

## Add a comment

For a body starting with `Café menu`, the first four characters occupy five UTF-8 bytes. This example assumes a current revision of zero. Set `etag` as above and assign this write a unique operation ID in `op`.

```sh
track comment add --id 503 --start 0 --end 5 --etag "$etag" \
  --expect 0 --operation "$op" --body "Should we use this spelling throughout?"
```

## Update a thread

Use the thread ID returned in `threads` and the latest document-wide revision. Choose only the requested operation and set `thread`, `revision` and a fresh `op` for each write.

```sh
track comment reply --id 503 --thread "$thread" --expect "$revision" --operation "$op" --body "See [[Style guide]]."
track comment resolve --id 503 --thread "$thread" --expect "$revision" --operation "$op"
track comment reopen --id 503 --thread "$thread" --expect "$revision" --operation "$op"
track comment reattach --id 503 --thread "$thread" --expect "$revision" --operation "$op" --start 0 --end 5 --etag "$etag"
```

A resolved thread must be reopened before a reply. For reattachment, calculate the range and hash again from the current saved body.

Retry with the same operation ID and identical arguments only after a lost response. On a conflict, reload the thread list and body and check whether the write took effect. Stop if the target is ambiguous. Assign a new operation ID when changing the input. Verify the final quote and message or thread state.
