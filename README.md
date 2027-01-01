# YOMI: Open IME Dictionary Format

YOMI (Yomi-based, Open, Mergeable, Interchangeable) は、日本語IMEの辞書交換形式です。仕様案と、既存形式との相互変換ツールの参照実装を含みます。

状態: ドラフト 0.2。互換性は保証しません。

## 形式

UTF-8のTSVにメタデータヘッダを付けた形です。

```text
# format: yomi/0.2
# name: example-user-dictionary
# language: ja
# license: CC0-1.0
# columns: reading surface pos priority flags annotation comment ext
かんじ	漢字	noun	0		基本用語
たなか	田中	proper-noun.person.family	10
あり	ありがとうございます	phrase	10	abbreviation,standalone-only
かく	書く	verb.godan.ka	0
かんじ	感じ	unknown	0	suppress
```

- 品詞は英語の階層ID ([登録簿](docs/pos.md))
- 短縮よみ、抑制、予測専用などの振る舞いはフラグで表します
- ext はJSONオブジェクトで、標準キーとエンジン固有情報の置き場です
- 未知のメタデータ、列、品詞、フラグ、extキーは保持します
- 入力言語と表記の言語をエントリごとに指定できます
- 正規形 (canonical form) が定義されており、`--fmt` で整形、`--check` で検証できます

仕様の詳細は [SPEC.md](SPEC.md) を参照してください。

## 変換ツール

```sh
cd implementations/go
go build -o yomi-convert ./cmd/yomi-convert

./yomi-convert ../../examples/skk-jisyo.txt
./yomi-convert --from msime user-dict.txt out.yomi.tsv
./yomi-convert --to skk out.yomi.tsv SKK-JISYO.utf8
./yomi-convert --to skk --output-encoding euc-jp out.yomi.tsv SKK-JISYO.L
./yomi-convert --sort --dedupe --report report.json SKK-JISYO.L out.yomi.tsv
./yomi-convert --fmt out.yomi.tsv out.yomi.tsv
```

対応形式 (双方向):

- Mozc / Google日本語入力 ユーザー辞書TSV
- Microsoft IME ユーザー辞書テキスト
- Meltype ユーザー辞書
- Mozc システム辞書ソース
- ATOK 単語ファイル
- SKK-JISYO
- Anthy / alt-cannadic 辞書ソース
- macOS ユーザー辞書 plist、追加辞書CSV

入力の形式と文字コード (UTF-8/16、EUC-JP、Shift_JIS) は自動判定し、曖昧な場合は警告します。情報が落ちる変換では必ず警告し、`--report` を付けると落ちた値を1件ずつJSONに書き出します。出力先で意味を表せないエントリ (suppress等) は、通常エントリとして書き出さず除外します。

Mozcのシステム辞書を扱うときは、`--id-def` に id.def を渡すと、左/右IDがどの版の値かをメタデータに記録します。

## 実装

- Go: `implementations/go/` (Go 1.27以上。全形式に対応する参照実装)
- WebAssembly: Go実装をブラウザで動かす変換器。`scripts/build-wasm.sh` で `wasm/` にビルドし、静的ホスティングで配布できます
- Python: `implementations/python/` (標準ライブラリのみ。YOMIの読み書きと、ユーザー辞書TSV、SKKの読み込みに対応)

## ドキュメント

- [SPEC.md](SPEC.md): 仕様案
- [docs/pos.md](docs/pos.md): 品詞ID登録簿と対応表
- [docs/prior-art.md](docs/prior-art.md): 前例調査
- [docs/verification.md](docs/verification.md): 実在辞書での検証記録
- [testdata/](testdata/): 実装に共通のテストベクタ
- [examples/](examples/): 各形式のサンプル辞書
- [schema/](schema/): ext のJSON Schema

## 未対応

- SudachiDict / UniDic / IPADIC との相互変換
- Mozcの id.def による品詞解決
- Anthy品詞クラス全体の対応表
- ATOK現行版、Microsoft IME現行版での実ファイル検証

## ライセンス

MIT。辞書データ自体のライセンスは各辞書のメタデータで示します。
