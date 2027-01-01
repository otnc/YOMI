# Changelog

## 0.1.0 (2027-01-01)

最初の公開版。

- 仕様案0.1。UTF-8のTSVとメタデータヘッダ、共通品詞ID、フラグ、ext標準キー、正規形、エントリの同一性、適合する実装の種類、損失レポートの形式を定める
- Goによる参照実装とコマンド `yomi-convert`。Mozc/Google日本語入力、Microsoft IME、Meltype、Mozcシステム辞書、ATOK、SKK、Anthy、macOSユーザー辞書plist、macOS追加辞書CSVと相互に変換できる
- 参照実装をブラウザで動かすWebAssembly版の変換器
- Pythonの実装例。YOMIの読み書きと、ユーザー辞書TSV、SKKの読み込みに対応
- 実装に共通のテストベクタ testdata/conformance.json
- 実在する辞書 (SKK-JISYO、Mozc OSS辞書、Anthy) での往復変換の検証記録 docs/verification.md
