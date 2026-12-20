---
name: track-migrate-v1
description: Migrate a Track v0 vault from note/ to the v1 page/ and record/ layout. Use for a one-time migration, a dry run, or verification of the copy.
---

# Migrate a Track vault to v1

Use the Track v1 CLI that shipped this skill. Leave the original vault in place and keep the copy separate from switching the active vault. Run the blocks in one Bash session with jq available and stop on any error.

## Preview

1. Resolve the intended vault root as `src`, an absolute physical path. Confirm it contains the expected `note/<id>.md` files and `.track/notes/<id>.yaml` metadata. If it is already split, mixed, or unexpectedly empty, investigate before copying. Never infer the source from the current directory.
2. Identify any records. Legacy notes become pages unless their metadata has `props.track_kind: record` or their IDs are explicitly selected with `--records`. Keep journals as journals. Avoid guessing from titles or tags.
3. Resolve the v1 executable once. Check that `track migrate-v1 --help` supports `--out` and `--records`. Both versions can report the same version number. If necessary, build from a v1 checkout with `go build -o /path/to/track ./cmd/track` and set `bin` to the absolute path. Use a private temporary directory outside the vault. Isolate the config for every step because `reindex` and `doctor` can otherwise visit every registered vault, even with `TRACK_VAULT` set.

```bash
: "${src:?Set the absolute v0 vault path}"
work=$(mktemp -d)
bin=${bin:-$(command -v track)}
[[ "$bin" = /* && -x "$bin" ]] || exit 1
"$bin" migrate-v1 --help
touch "$work/config.yml"
track_v1_for() {
  local root="$1"
  shift
  env -i HOME="$work" TMPDIR="$work" PATH="$PATH" TRACK_CONFIG="$work/config.yml" \
    TRACK_CACHE_DIR="$work/cache" TRACK_VAULT="$root" "$bin" "$@"
}
records=()  # For an explicit selection, use records=(--records 501,502)
track_v1_for "$src" migrate-v1 "${records[@]}" > "$work/preview.json"
jq -e --arg src "$src" '.source == $src and .issues == []' "$work/preview.json"
```

A successful preview can still report problems. If the check fails, inspect `source` and `issues`. Review `documents`, `moves` and `rewritten_links` against expectations. Summarize counts and blockers without dumping private content. For a preview-only request, stop here.

## Create and verify the copy

Before copying, confirm the migration is authorized, writers and sync are paused, and an independent backup exists. If anything changed, repeat the preview. Set `dst` to a new path outside the source using the absolute physical path of an existing parent. Do not create or initialize it first. Keep the same record selection.

```bash
track_v1_for "$src" migrate-v1 "${records[@]}" --out "${dst:?Set a new destination}" > "$work/result.json"
jq -e --arg dst "$dst" --slurpfile preview "$work/preview.json" \
  --slurpfile manifest "$dst/.track/migration-v1.json" \
  '. == $manifest[0] and .destination == $dst and del(.destination) == $preview[0]' "$work/result.json"
```

This checks the manifest and every preview field, including `sha256` (the source inventory). On failure or mismatch, leave both trees intact and investigate before retrying.

```bash
track_v1_for "$dst" reindex
track_v1_for "$dst" doctor
```

Require no skipped files or partial reads. A clean reindex can omit `skipped` and `read_state`. Require a doctor report with `ok: true` and empty `issues`. Check representative IDs, wiki links, Markdown links across directories, and assets. If the source has old `.track/gen/` archives, verify they were copied unchanged. They keep the legacy layout. Review absolute paths, HTML and external scripts separately. See [CLI migration examples](https://github.com/ttak0422/track/blob/main/docs/help/note/1785024003000.md#move-an-existing-vault-to-v1).

Report the verified copy, manifest and any remaining concerns. Only change vault registration or editor paths when requested. Keep the original for rollback and account for any edits made after switching.
