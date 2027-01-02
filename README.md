# YOMI: Open IME Dictionary Format

YOMI (Yomi-based, Open, Mergeable, Interchangeable) は、日本語IMEの辞書を、元の情報を失わずに交換するためのテキスト形式です。このリポジトリには、仕様案、9形式と相互に変換できるツール、実装に共通のテストデータがあります。

状態: ドラフト 0.2。互換性は保証しません。

*YOMI is an open, TSV-based interchange format for Japanese IME dictionaries. The reference converter reads and writes Mozc / Google Japanese Input, Microsoft IME, ATOK, SKK, Anthy, macOS and Meltype dictionaries, and reports every value that a target format cannot hold.*

## どんな形式か

読みと表記をタブで区切って書けば、それだけで辞書になります。

```text
# format: yomi/0.2
# columns: reading surface
かんじ	漢字
たなか	田中
```

品詞、優先度、注釈などは、必要な列だけを足して書けます。

```text
# format: yomi/0.2
# name: example-user-dictionary
# license: CC0-1.0
# columns: reading surface pos priority flags annotation
あり	ありがとうございます	phrase	10	abbreviation,standalone-only
かく	書く	verb.godan.ka	0
かんじ	感じ	unknown	0	suppress
かんじ	漢字	noun	0		基本用語
たなか	田中	proper-noun.person.family	10
```

## 特徴

- 変換で落ちる情報を必ず報告します。落ちた値は、行番号とともに1件ずつJSONに書き出せます。
- 知らない品詞、フラグ、列、メタデータも保持します。
- gitで管理しやすい形です。1行に1語を書き、並び順まで決まった正規形があります。別々の語への変更は、付属のマージツールで衝突せずにまとまります。
- 短縮よみや抑制などの振る舞いを、品詞とは別のフラグで表します。
- ユーザー辞書だけでなく、活用、頻度、複合語の区切りを持つシステム辞書も書けます。

SKK-JISYO.L、SKK-JISYO.geo、Mozcのシステム辞書の一部、合わせて492,952エントリをYOMI経由で元の形式に戻し、変わったのは4エントリでした。4件とも損失レポートに載ります。手順と結果は [docs/verification.md](docs/verification.md) にあります。

## 変換ツール

インストールせずに試すなら、[ブラウザ版](https://otnc.github.io/YOMI/) を使えます。辞書はブラウザの外へ送信されません。

コマンドは [Releases](https://github.com/otnc/YOMI/releases) からダウンロードできます。Go 1.27以上があれば、次のコマンドでも入ります。

```sh
go install github.com/otnc/YOMI/implementations/go/cmd/yomi-convert@latest
```

入力の形式と文字コード (UTF-8/16、EUC-JP、Shift_JIS) は自動で判定します。

```sh
# 手元の辞書をYOMIにする
yomi-convert SKK-JISYO.L dictionary.yomi.tsv

# YOMIから各IMEの形式にする
yomi-convert --to mozc dictionary.yomi.tsv mozc-user.txt
yomi-convert --to msime dictionary.yomi.tsv msime-user.txt

# 落ちた情報を1件ずつ確かめる
yomi-convert --to atok --report report.json dictionary.yomi.tsv atok.txt
```

| 形式 | `--from` / `--to` に渡す名前 |
|---|---|
| Mozc / Google日本語入力 ユーザー辞書 | mozc |
| Microsoft IME ユーザー辞書 | msime |
| Meltype ユーザー辞書 | meltype-user |
| ATOK 単語ファイル | atok |
| SKK-JISYO | skk |
| macOS ユーザー辞書 (plist) | macos-plist |
| macOS 追加辞書 (CSV) | macos-additional |
| Mozc システム辞書ソース | mozc-system |
| Anthy / alt-cannadic 辞書ソース | anthy |

suppressのように出力先で意味を表せないエントリは、通常のエントリとして書き出さず除外し、警告します。Mozcのシステム辞書では、`--id-def` に id.def を渡すと、左/右IDがどの版の値かをメタデータに記録します。

ブラウザ版を自分のサーバーに置く場合は、`scripts/build-wasm.sh` が `wasm/` に作る静的ファイルを配置してください。

## gitで辞書を管理する

`--fmt` で正規形に整え、CIで `--check` を実行すると、整形されていない変更を検出できます。

```sh
yomi-convert --fmt dictionary.yomi.tsv dictionary.yomi.tsv
yomi-convert --check dictionary.yomi.tsv
```

コンフリクトしたら、次のコマンドで解消できます。行の位置ではなく語ごとにマージします。

```sh
yomi-convert --resolve
```

事前の設定は要りません。解消する人だけが使えばよく、ほかの共同編集者の環境には影響しません。同じ語を両方で違う内容に変えた場合だけ、その語がコンフリクトとして残ります。詳しくは [docs/merging.md](docs/merging.md) にあります。

`#` で始まるメモの行は正規形に残りません。メモは comment 列に書いてください。

## IMEやツールに組み込む

[docs/implementing.md](docs/implementing.md) に、読み込みの手順と、確かめ方をまとめています。ユーザー辞書の取り込みだけなら、[examples/minimal_reader.py](examples/minimal_reader.py) の70行ほどで足ります。

- Go: `implementations/go/` (全形式に対応する参照実装。ライブラリとしても使えます)
- Python: `implementations/python/` (標準ライブラリのみ。YOMIの読み書きと、ユーザー辞書TSV、SKKの読み込み)

## ドキュメント

- [SPEC.md](SPEC.md): 仕様案
- [docs/implementing.md](docs/implementing.md): 実装ガイド
- [docs/pos.md](docs/pos.md): 品詞ID登録簿と対応表
- [docs/prior-art.md](docs/prior-art.md): 前例調査
- [docs/verification.md](docs/verification.md): 実在辞書での検証記録
- [docs/merging.md](docs/merging.md): gitでのマージの方法と、その理由
- [docs/benchmarks.md](docs/benchmarks.md): 速度とメモリ確保量の測り方と記録
- [testdata/](testdata/): 実装に共通のテストベクタ
- [examples/](examples/): 各形式のサンプル辞書
- [schema/](schema/): ext のJSON Schema

## 未対応

- SudachiDict / UniDic / IPADIC との相互変換
- Mozcの id.def による品詞解決
- Anthy品詞クラス全体の対応表
- ATOK現行版、Microsoft IME現行版での実ファイル検証

変換できない辞書や、仕様で表せない項目を見つけたら、[Issue](https://github.com/otnc/YOMI/issues) で教えてください。

## ライセンス

MIT (辞書は別途記載)
