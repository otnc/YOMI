# Changelog

## Unreleased

- ブラウザ版の画面をWebTUIで作り直した。ファイルのドロップ、結果のコピー、明暗の配色の切り替えに対応し、大きな辞書は結果の先頭だけを表示する

## 0.2.1 (2027-01-02)

仕様の変更はない。

- 三方マージ `yomi-convert --merge` を追加。gitのマージドライバとして使える
- 実装ガイド docs/implementing.md と、取り込みだけの最小の実装例 examples/minimal_reader.py を追加
- ブラウザ版で、保存するファイルに形式に合った拡張子を付け、変換器を読み込めないときに知らせるようにした
- ブラウザ版を https://otnc.github.io/YOMI/ で公開
- Windows、macOS、Linux向けのビルド済みコマンドを配布

## 0.2.0 (2027-01-01)

互換性のない変更:

- C1制御文字 (U+0080からU+009F) を禁止し、含むエントリを除外する
- エントリの同一性に入力言語を加える

追加:

- エントリごとの言語指定。入力言語を ext の `language`、表記の言語を `surface_language` に書く。suppress はそのエントリの入力言語でだけ作用する
- 動詞の読みを終止形で書く規則。語尾が品詞と合わないエントリは、保持したまま警告する
- 取り込み時の安全性の章。改行を含む表記の確認と、辞書内のURLへの無断接続の禁止を定める

修正:

- Mozcへの書き出しで、300バイトを超える読みや表記を警告なしに出力していた。該当するエントリは除外し、報告する

`yomi/0.1` のファイルはそのまま読める。

## 0.1.0 (2027-01-01)

最初の公開版。

- 仕様案0.1。UTF-8のTSVとメタデータヘッダ、共通品詞ID、フラグ、ext標準キー、正規形、エントリの同一性、適合する実装の種類、損失レポートの形式を定める
- Goによる参照実装とコマンド `yomi-convert`。Mozc/Google日本語入力、Microsoft IME、Meltype、Mozcシステム辞書、ATOK、SKK、Anthy、macOSユーザー辞書plist、macOS追加辞書CSVと相互に変換できる
- 参照実装をブラウザで動かすWebAssembly版の変換器
- Pythonの実装例。YOMIの読み書きと、ユーザー辞書TSV、SKKの読み込みに対応
- 実装に共通のテストベクタ testdata/conformance.json
- 実在する辞書 (SKK-JISYO、Mozc OSS辞書、Anthy) での往復変換の検証記録 docs/verification.md
