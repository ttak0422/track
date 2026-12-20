---
name: track-create-note
description: Track でノートを作成・更新する。Page・Record・Journal の使い分け、タイトルによる既存文書の再利用、追記、テンプレートの適用を扱う。
---

# Track で文書を作成する

対象の vault を確認し、作成・追記には Track v1 の `track` CLI を使う。対象が登録済みなら `track --vault NAME vault current` で確認し、後の操作にも同じ `--vault NAME` を付ける。保存先の指定がなければ `track vault current` で通常の設定を確認する。依頼された範囲だけを書き込む。

## 何を残すかで選ぶ

ユーザーとエージェントのどちらが書く場合も、明示された種類を優先する。指定がなければ次の基準で選ぶ。

| 残すもの | 種類 | 作成方法 |
| --- | --- | --- |
| 通常のノート、判断とその理由、設計、複数の根拠をまとめたレポート | Page | `track new`。明示するなら `--kind page` |
| 特定時点の観測、取得した資料、実験結果、作業ログ | Record | `track new --kind record` |
| その日を入口にする日誌 | Journal | `track journal` |

例として「新しい索引を採用する」という判断を後から見直せるようにする。計測した値は Record に保存し、判断を説明する Page から参照する。既に根拠があればその文書を使う。普通のメモ一つに複数の文書を用意する必要はない。

```sh
track new --kind record --title "索引の計測 2026-09-24" --body "同じクエリを100回実行。中央値は12 ms。"
track new --kind page --title "索引の採用理由" --body "中央値が目標の20 ms以内に収まった。[[索引の計測 2026-09-24]] を参照。"
```

Page と Record は ID とタイトルの名前空間を共有する。種類を決めるのは `page/` と `record/` の保存先で、タグやプロパティを変更しても移動しない。旧 `note/` 形式で Record 作成を拒否されたら、その制約を報告する。Page への変更や vault 移行は別の判断になる。

## 作成と再利用

- 既存文書を探すときは `track resolve --term "索引の採用理由"`。作成の副作用がなく、見つかれば `note_id` と `path` が返る。文書の種類は返されたパスで確認する。
- `track new` は同名の文書があれば失敗する。新規の Record はこのコマンドで作る。既存の同名 Page に証拠を追記してよいとは限らない。
- `track open --title "設計メモ" --body ""` は既存の Page または Record を開き、見つからないときだけ **Page を作る**。`--kind` は指定できない。返された `created` を確認する。既存文書に本文やタグを渡すとエラーになる。
- `track journal --body ""` は当日、`--offset -1` は前日、`--offset 1` は翌日を開くか作成する。日誌は他の編集時に自動作成されることがある。既存日誌への追記には返された ID を使う。

本文は `--body` または標準入力から渡せる。タイトルはメタデータに保存されるので本文は任意の見出しから始めてよい。

```sh
track new --title "検証計画" --tag project < plan.md
track append --title "検証計画" --body "次は大きなデータで計測する。"
track append --title "検証計画" --tag review
```

追記は繰り返すと重複する。応答が失われたら本文とタグを確認する。本文全体を差し替える依頼では、先に `track cite --id N` の `body` で現状を読み、対象を確定してから `track update --id N < revised.md` を使う。別の編集が入っていたら差分を確認する。

## テンプレートと画像

`track template list` で名前を調べる。`track template open --name meeting` は存在しなければ作成する。`track template new --name meeting` は新規作成専用。テンプレートは `template/` の下に置き、冒頭のディレクティブは生成時に除かれる。

```markdown
<!-- track-template
name: meeting
-->
# {{ title }}

{{ date }} / {{ id }}
```

`track new --kind record --title "定例会 2026-09-24" --template meeting` のように使う。`{{ parent }}` には `--parent-path` で渡した親のタイトルが入る。`{{ kind }}` は Page と Record の両方で `note` になる。`--template` と本文の同時指定は避ける。`open` や `journal` に渡したテンプレートは新規作成時だけ適用される。

画像は `track asset import <file>` の `ref` を Markdown に、`vault_ref` を表紙のメタデータに使う。図表と埋め込みは `track-markdown`、根拠の版を固定する場合は `track-source` に詳しい手順がある。

## 確認

成功した作成結果の `id` と `path` を使い、必要な本文とリンクを確認する。失敗時は終了コードと JSON の `error` を確認し、別の vault に書き直さない。作成・更新した文書のタイトル、種類、操作を伝える。
