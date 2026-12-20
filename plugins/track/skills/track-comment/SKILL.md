---
name: track-comment
description: Track の本文の一節にコメントを付ける、スレッドを読む・返信する、解決・再開する、位置がずれたコメントを付け直すときに使う。
---

# 本文の一節にコメントする

Track v1 の `track vault current` で対象を確認する。名前付き vault なら後続の操作にも同じ `--vault NAME` を付ける。コメントは `.track/comments/` に保存され、本文を変更しない。

## 対象と範囲を確定する

タイトルから探す場合は `track resolve --term "タイトル"` の `note_id` を使う。以下は ID が 503 の例。

```sh
track comment list --id 503
track cite --id 503
```

- `list` は文書単位の `revision` と `threads` を返す。スレッドの `id`、`passage.quote`、前後の文脈、`resolved`、`messages` で対象を確かめる。読み取りだけならここで終える。
- `cite` は版指定なしで現在の保存済み本文を返す。JSON の `body` をデコードして UTF-8 バイト列にし、対象の先頭を `--start`、末尾の次を `--end` にする。0始まりで、改行や Markdown 記号も含む。同じ語が複数ある場合は文脈まで確認する。
- `--etag` にはこの応答の `content_hash` の先頭32桁を使う。古いコメントのハッシュを流用しない。編集画面と保存済みの内容が異なる場合は、未保存の内容を勝手に保存しない。

## 追加と返信

本文の先頭が「検証結果」で「検証」を選択する場合、2文字で6バイトになる。以下は初回の例。`etag` には上で確認した値を、`op` にはこの書き込み専用の一意な ID を入れる。

```sh
track comment add --id 503 --start 0 --end 6 --etag "$etag" \
  --expect 0 --operation "$op" --body "再試験の条件も残せますか？"
```

成功時の `threads` で対象のスレッド ID を確認し、次の操作の `--thread` に渡す。`--expect` は文書全体の最新の `revision`。下の例から依頼された操作だけを選び、`thread`、`revision`、`op` は操作ごとに設定する。

```sh
track comment reply --id 503 --thread "$thread" --expect "$revision" --operation "$op" --body "条件は [[再現テスト]] にあります。"
track comment resolve --id 503 --thread "$thread" --expect "$revision" --operation "$op"
track comment reopen --id 503 --thread "$thread" --expect "$revision" --operation "$op"
track comment reattach --id 503 --thread "$thread" --expect "$revision" --operation "$op" --start 0 --end 6 --etag "$etag"
```

解決済みのスレッドへの返信には再開が必要。位置の付け直しでは、現在の本文から範囲とハッシュを取り直す。

応答を受け取れなかった場合に限り、同じ操作 ID と全く同じ引数で再送できる。競合したら `list` と本文を再取得し、既に反映済みかを調べる。対象が曖昧になったら推測で書き込まない。入力を変える場合は新しい操作 ID を使い、最後に引用箇所と投稿内容または状態を確認する。
