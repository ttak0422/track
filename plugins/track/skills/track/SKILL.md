---
name: track
description: Track v1 の vault を保守する。対象 vault の特定、タイトル変更、タスクの更新、診断、再インデックス、世代管理や複数操作の調整に使う。
---

# Track の vault を保守する

Track v1 の `track` CLI で操作する。[実行環境](references/runtime.md) に vault の選択と出力形式をまとめている。書き込み前に `track vault current` で対象を確認する。名前付き vault では各コマンドに `--vault NAME` を付けて範囲を限定できる。

関連する Skill が使える場合、作業に応じて参照する。

| 作業 | Skill |
| --- | --- |
| Page・Record・Journal の選択、作成、追記 | `track-create-note` |
| 検索、リンク解決、本文の閲覧 | `track-search-notes` |
| 図表、画像、Wiki リンク、プロパティ | `track-markdown` |
| 本文の一節に対するコメント | `track-comment` |
| 出典の版を固定して引用 | `track-source` |
| 旧 vault を別のディレクトリへ移行 | `track-migrate-v1` |

## タイトルとリンク

タイトルは本文の H1 と独立しており、`[[タイトル]]` の解決に使われる。先に `track resolve --term "旧タイトル"` で対象を確認し、返った `note_id` で被リンクを調べる。以下は ID が 503 の例。

```sh
track backlinks --id 503
track rename --id 503 --to "新タイトル"
track resolve --term "新タイトル"
track backlinks --id 503
```

結果の ID、更新された被リンク、必要に応じてリンク元の本文を確認する。メタデータのある `.track/notes/` やインデックスを直接書き換えない。

## タスク

`track cite --id 503` で最新の本文を確認し、1始まりの行番号を使う。

```sh
track toggle --id 503 --line 14 --state check
```

`check` は完了、`uncheck` は未完了、指定を省略すると反転する。結果の `checked` と `changed` を確認する。応答が途切れた場合、反転を繰り返す前に行と状態を再確認する。

## 診断と復旧

- `track doctor` で `ok` と `issues` を確認する。`doctor --fix` では失われた本文が空ファイルとして再作成されることもある。先に同期状態とバックアップを確認し、修復の依頼がある範囲で使う。
- `track reindex` で索引を更新する。`skipped` や `read_state.partial` があれば不完全な結果として扱う。`--prune-missing` は削除が意図したものと確認できた場合に限る。
- `doctor` と `reindex` は `TRACK_VAULT` を設定しても登録済みの全 vault を処理する場合がある。単一の登録先に対しては `track --vault NAME doctor` のように指定する。
- 削除の依頼には、対象を確認した上で `track rm --id N` を使う。本文とメタデータは `.track/trash/` に移る。

## 世代管理

一括編集の前に `track gen list` で世代と `cursor`、`track gen status` で未保存の差分を調べる。世代管理が有効で、作業前の状態を保存する場合は `track gen increment` を使う。カーソルより新しい世代があれば消えるため、残すべき履歴を事前に確認する。

`track gen peek --gen 2 --id 503` なら復元せずに過去の Markdown を読める。一部を戻すときは現在の本文と比較する。`track gen undo` と `track gen redo` は vault 全体に作用し、他の未保存の変更にも影響する。

世代が保存するのは文書、日誌、ノートのメタデータ。画像、出典の保存版、コメントも含めるには、対象 vault の外にある既存のディレクトリを選び、`track backup --out /path/to/backup.tar.gz` を使う。
