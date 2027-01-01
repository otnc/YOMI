# 実在辞書での検証

参照実装を実在の辞書データで検証した記録である。検証日は2027-01-01。データはリポジトリに含めていない。

## SKK-JISYO.L

出典: https://github.com/skk-dev/dict (SKK-JISYO.L、EUC-JP)

- 自動判定でSKK形式とEUC-JPを検出し、240,298エントリを変換
- YOMIを経由してSKKへ戻し、再度読み込んだ結果を表記、注釈、priority、ext まで含めて行単位で比較
- 差があったのは4行で、すべて損失レポートに載る。1行は注釈に `/` を含むため空白に置換された。残る3行は、同じ見出しが2行に分かれていて候補の順位が変わった
- SKK-JISYO.jinmei (39,274エントリ) は注釈に `/` か `;` を含む2行だけが変わり、SKK-JISYO.geo (124,457エントリ) は全行一致
- Go実装とPython実装の変換結果は、SKK-JISYO.L の全エントリで一致

この検証で見つけて修正した問題:

- 大きな辞書のSKK出力でスタックオーバーフローしていた
- `(株)` や `(笑)` のような括弧付き表記を、動的候補のLisp式と誤判定して落としていた
- `(concat "and\057or")` のような8進エスケープを解釈できず、表記が `and057or` になっていた。SKK-JISYO.L では6件が該当する。エントリ数の比較と、ext に残した原文の比較では検出できなかった
- 空白を含む候補を、元の辞書にない concat 式に書き換えていた
- EUC-JPの「〜」などの対応表がGoとPythonで異なり、89行の文字が食い違っていた

## Mozc OSS辞書

出典: https://github.com/google/mozc (src/data/dictionary_oss/dictionary00.txt)

- 128,197行を変換し、YOMIを経由して戻した結果が元ファイルと全行一致
- 左ID・右ID・コストは ext に保持され、そのまま復元される
- 品詞への解決には id.def が必要で、未対応である旨を警告する

## Anthy / alt-cannadic

出典: https://github.com/fujiwarat/anthy-unicode (mkworddic/base.t、mkworddic/name.t)

- base.t (553エントリ) と name.t (1,265エントリ) が往復で全行一致
- 人名の複合語表記 (`#_4愛内_2里菜` 形式) も保持される

## 未検証

- ATOK現行版、Microsoft IME現行版の実ファイル
- SudachiDict、UniDic、IPADIC (変換自体が未対応)
- Mozcの id.def による品詞解決
