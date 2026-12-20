---
name: track-markdown
description: track 固有の Markdown 構文を使うときに参照する。リンク、埋め込み、図表、タスク、メタデータを扱う。
---

# track Markdown

Track v1 で Page、Record、Journal の本文を書くときに使う。本文は通常の Markdown ファイルで、タイトルとタグは別のメタデータに保存する。文書の種類と作成方法は `track-create-note`、検索は `track-search-notes` を参照する。

編集には Neovim、閲覧には `track web` を使える。埋め込みや図表の描画は表示先によって異なる。Nagi で表示する場合は、通常の Markdown で読めるリンクと、文書から解決できる相対パスを使う。

## 内部リンク（Wikilink）

```markdown
[[Title]]                Link to the note titled exactly "Title"
[[Title|display]]        Same target, shown as "display" (first | splits)
[[Note#Heading]]         Link to the h1 heading "Heading" in Note
[[Note##Heading]]        Link to the h2 heading "Heading" in Note
[[Note#^block-id]]       Link to the block marked "^block-id" in Note
```

- 解決は**タイトルの完全一致**のみです。パスも `.md` 拡張子もエイリアスも使えません。タイトルが唯一のリンクキーワードであり、タイトルはボールト全体で一意です。
- **見出しアンカーはレベルベース**です。`#` の数が見出しの**レベル**を選びます。`[[Note#foo]]` は `# foo` (h1) を指し、`[[Note##bar]]` は `## bar` (h2) を指し、h6 まで続きます。レベルとテキストの両方が文書順で最初に一致する見出しが選ばれます。
- `[[#Heading]]`（タイトルのない同一ノート内アンカー）はリンクでは**ありません**。完全なタイトルを書くか、省いてください。
- 本文の H1 を編集してノートをリネームしてはいけません。`track rename` でタイトルを変更し、バックリンクを書き換えてもらいます。

```sh
track rename --title "<old title>" --to "<new title>"
```

## ブロックアンカー

段落やリスト項目の末尾の `^id` は、そのブロックをリンク先としてマークします。

```markdown
The paragraph worth pointing at. ^explicit-links

- a list item worth citing ^li-1
```

- id は `^` の後に英数字、その後に文字・数字・`-`・`_` が続きます。テキストとは空白で区切られている必要があるため、`foo^2` は散文のままです。
- **id は手動のみ**です。track が自動生成することはなく、レンダラーはマーカーを隠します。ノート内で id を一意に保ってください。最初に現れたものが優先されます。
- `[[Note#^id]]` でそれを指すか、`![[Note#^id]]` でそのブロックだけをトランスクルードします（マーカーは取り込み時に取り除かれます）。

## トランスクルージョンとメディア埋め込み

`![[Note]]` を単独の行に置くと、別のノートの内容を埋め込みます。これは**ブロックレベルのみ**で、本文の途中ではディレクティブになりません（`[[...]]` の部分は通常のリンクのままです）。これは実在するリンク（グラフ・バックリンク・リネーム）として扱われ、再帰的に展開されることはありません。

```markdown
![[Note]]                          Embed the whole note body
![[Note##Heading]]                 Embed one h2 section
![[Note#^block-id]]                Embed one marked block
![[Note|caption]]                  Embed with a caption
![[Note##Heading]] :only-contents  Drop the heading line itself
![[Note]] :lines 4-5,8             Embed only these 1-based lines
```

track では `![[image.png]]` は画像構文では**ありません**。メディアには、ボールトの唯一のトップレベル `assets/` ディレクトリを指す標準 Markdown を使います。

```sh
track asset import ./file.png
```

```markdown
![構成図](../assets/file.png)
```

取り込み結果の JSON から、本文には `ref`（例 `../assets/file.png`）、表紙の `track meta --image` には `vault_ref`（例 `assets/file.png`）を使う。同名ファイルがある場合も返された名前をそのまま使う。本文に `assets/file.png` と書くと Nagi は文書のディレクトリ内を探す。

Track Web で単独の `![alt](url)` 行はリッチ埋め込みです。画像・YouTube プレイヤー・Google マップ・ツイート・PDF ビューア・Open Graph カードになります。段落内のインライン画像は通常の画像のままです。トランスクルージョンの完全な文法と埋め込みカタログは [EMBEDS.md](references/EMBEDS.md) を参照してください。

## アラート

track のコールアウトは GitHub アラートです。ちょうど5種類だけで、それ以外はありません。

```markdown
> [!NOTE]
> Useful context the reader should notice.
```

| 種類 | 用途 |
| --- | --- |
| `[!NOTE]` | 役立つ文脈 |
| `[!TIP]` | 役立つ提案 |
| `[!IMPORTANT]` | 見逃してはいけない情報 |
| `[!WARNING]` | 注意が必要な事柄 |
| `[!CAUTION]` | 危険を伴う操作 |

この5種類以外は存在しません。他の型も、マーカーの後の独自タイトルも、折りたたみ用の `-`/`+` 修飾子もありません。`[!TYPE]` マーカーのない引用ブロックは通常の引用です。

## タスク行

GFM のチェックボックス項目はタスクであり、括弧内の文字がその状態を表します。既定の状態は次の5種類です。vault で `task_states` を設定している場合は、その定義を確認します。

```markdown
- [ ] TODO — not started
- [/] DOING — in progress
- [?] WAITING — blocked on someone else
- [x] DONE — finished
- [-] CANCELLED — will not happen
```

未定義のマーカー文字を持つ行は通常のリスト項目のままです。行のどこかに置いた括弧トークンはメタデータを追加します。

| トークン | 意味 |
| --- | --- |
| `[#A]` | 優先度。`A` が最高（任意の1文字） |
| `[sched:2026-07-18]` | 作業を予定している日 |
| `[due:2026-07-24]` | 期限 |
| `[done:2026-07-09]` | 完了日。**CLI が書き込む**もので、手では書きません |

日付は常に `YYYY-MM-DD` で、ボールトの表示形式には依存しません。見出しや親リスト項目にある `[n/m]` や `[p%]` のクッキーは、その下のタスク数を数えます（見出しは同じか浅いレベルの次の見出しまで数え、リスト項目はより深くインデントされた子を数えます）。

```markdown
### Release checklist [1/3]

- [/] Write the announcement post [#A] [due:2026-07-24]
- [ ] Refresh the screenshots [#B] [sched:2026-07-18]
- [x] Tag the release candidate [done:2026-07-09]
```

既存タスクの更新には、保存済み本文の行を確認してから操作します。 `[done:]` のスタンプ、親のクッキー、サイドカーの遷移ログ、インデックスがすべて整合を保つよう、CLI を使います。

```sh
track task set --title "<note>" --line <n> --state DOING   # 1-based line in the saved Markdown
track task cycle --title "<note>" --line <n>               # advance to the next state, wrapping
track tasks --overdue --sort priority                      # query across the vault (JSON)
```

空の ` ```taskboard ` フェンスは、ノートのタスクをかんばんボードとして描画します。フェンスの本文ではなくタスク行を読み取ります。

## メタデータとプロパティ

**YAML frontmatter は絶対に書かないでください。** ノートのメタデータ（title, tags, created, description, image, icon, 型付き props）はすべて、`.track/` の下のノートごとのサイドカーに置き、CLI でのみ設定します。`new`/`open`/`append`/`update` の `--tag` フラグと、それ以外は `track meta` です。本文の H1 はタイトルではなく通常のコンテンツです。

```sh
track meta --title "<note>" --set status=draft --set rating=8
track new --kind page --title "設計" --tag project --body "設計メモ"
```

散文に属するデータについては、本文中のインライン型付きプロパティがサポートされています。行全体またはリスト項目としての `key:: value`、文の途中での `[key:: value]` です。ノートレベルの事実（title, tags, icon）は代わりにサイドカーへ置きます。構造的役割を持つインライン項目が1つあります。`up:: [[Parent]]` は階層ナビゲーションのためにノートの親を宣言します。サイドカーの形、`track meta` の使い方、型付けルール、`up` リレーションについては [PROPERTIES.md](references/PROPERTIES.md) を参照してください。

## 数式と描画フェンス

数式は KaTeX による LaTeX です。インラインは `$...$`、ブロックは `$$...$$`。

図表やクエリなどの描画フェンスを使うときは [DRAWING.md](references/DRAWING.md) を参照する。
図の種類と記述形式は[問いから選ぶ指針](references/DRAWING.md#ダイアグラムの選び方)に従う。
構成図には [Mermaid architecture、LikeC4、D2 の例と制約](references/ARCHITECTURE.md)がある。
狭いカラムやテーマでの見やすさと、構文検査、描画、viewspec の検証も確認する。

## ハウススタイル（track fmt）

日本語本文を新規執筆・整形する場合は [本文の表記](references/PROSE_STYLE.md) を参照する。
以下の Markdown 整形とは別に、改行、句読点、強調の既定を扱う。引用や保存した原文は書き換えない。

`track fmt` はノートを標準スタイルに書き換えます。`fmt` が何もしなくて済むよう、すでに準拠した Markdown を生成してください。

- 箇条書きは `-` のみ。`*` や `+` は使わない。
- 各見出しの前にはちょうど2行の空行、後には1行の空行を置く（文書の先頭にある見出しの前には置かない。先頭の空行は削除される）。
- その他の連続する空行は1行の空行にまとめる。
- 末尾の空白は置かない。ファイルはちょうど1つの改行で終わる。
- コードブロックは常にフェンスで囲む。インデントされたコードブロックは `fmt` の保護対象外です。

```sh
track fmt --check --all    # CI check; track fmt <path> formats in place
```

## 非対応の構文

これらはリテラルテキストとして表示されます。生成してはいけません。`%%comments%%`（代わりに `<!-- HTML comments -->` を使う）、`==highlight==`、本文中のインライン `#tags`（タグはサイドカーのみ。`#tag` は検索クエリでのみ機能する）、インライン脚注 `^[text]`（GFM の `[^label]`＋定義を使う）、サイズ付き画像 `![alt|300](url)`、そしてノートをまたぐ ` ```tasks ` や ` ```query ` ブロック（ノート自身のタスクには ` ```taskboard ` を、ボールト全体には CLI の `track tasks` / `track search` を使う）です。

音声と動画にはプレイヤーがありません。代わりにアセットへリンクします。`[label](../assets/file.mp3)`。
