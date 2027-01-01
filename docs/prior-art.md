# 前例調査と採用判断

YOMIの設計にあたり調査した前例と、採用した点・しなかった点の記録である。

## 現行IMEの辞書

### Meltype

語の辞書は表記をキーに複数の読みと英字綴りをぶら下げ、読みごとにRARE、SHORTENED、MISSPELLED のフラグが付く。英字綴り SPELLING は読みと独立で、大文字小文字の一致条件まで規定がある。ユーザー辞書は読み・単語・品詞・分類の4項目で、品詞が「抑制単語」で始まる語は候補に出ない。辞書ごとのライセンス管理が徹底している。

採用: misspelled、rare、shortened、candidate-only フラグ。spelling と読み種別の分離。category。辞書単位ライセンスの必須級扱い。
参考: https://github.com/meltype/Meltype/blob/main/dictionaries/words/AGENTS.md

### azooKey

システム辞書エントリは表記・読み・左/右連接ID・意味クラスID・基礎コスト。ユーザー辞書は品詞が動詞か、人名か、地名かの3フラグで、日付やランダム変換のテンプレートと確定時アクションを持つ。配信辞書はファイル単位メタデータとエントリ単位の著者・日付を持つ。

採用: template と action の置き場。ファイル単位メタデータの充実。エントリ単位の author、created、updated。
参考: https://github.com/azooKey/AzooKeyKanaKanjiConverter/blob/main/Docs/dicdata_format.md

### karukan

エントリは読み・表記・scoreのみ。ユーザー辞書はMozc TSVの先頭2列だけ読む。学習は頻度と最終使用時刻で、辞書と分離している。

採用: Level 1を読みと表記だけでも参加できる低さに保つ根拠。学習状態を範囲外とする判断。
参考: https://github.com/togatoga/karukan/blob/main/docs/dictionary.md

### Mozc

ユーザー辞書品詞は45種で、短縮よみ、サジェストのみ、抑制単語、独立語、顔文字、句読点など振る舞いが品詞欄に同居する。システム辞書は読み・左ID・右ID・コスト・表記の5列で、IDの意味は同版の id.def で引く必要がある。

採用: 品詞登録簿の基礎。振る舞いのフラグ分離。左/右IDは ext 保持に留める判断。
参考: https://github.com/fcitx/mozc/blob/main/src/data/rules/user_pos.def

### SKK

品詞もコストもなく、候補順そのものが優先順位。注釈は候補ごとに付けられる。送りあり見出しは語幹読みと送り仮名の頭子音で、候補は語幹表記のみ。接頭辞・接尾辞は見出しの `>`、数値変換は `#` テンプレート、候補に区切り文字を含む場合は `(concat ...)` 式を使う。

採用: annotation の分離。候補順とpriorityの対応付け。okurigana-stem と語幹情報。式は concat リテラルだけを許可する安全規則。
参考: https://ddskk.readthedocs.io/ja/latest/06_apps.html

### Anthy (alt-cannadic)

品詞クラスと頻度と表記の組を1行に繰り返す。接続可否は排他ラベルではなく属性の組み合わせ。複合語は構成要素境界を保持する。用例辞書は共起情報を持つ。

採用: connect-suru、connect-na、connect-sa の直交フラグ。segments による複合語境界。共起情報は範囲外と明記。
参考: https://osamuaoki.github.io/jp/2019/05/10/jpn-ime-resource-05/

### ATOK

品詞は74種で文語活用や特殊音便まで含む。抑制は独立フラグ、推測候補の追加フラグ、大文字小文字区別、複数コメントを持つ。

採用: suggestion-also、case-sensitive フラグ。品詞登録簿の細分の参考。文語活用は v0.2 対象外とし原文保持で往復させる判断。
参考: https://atok.com/other/support/howtouse/mac/shrd/shrd_hinsi.htm

### Microsoft IME

簡易登録の品詞は6種だが、テキスト形式では細かい品詞が使われてきた。短縮よみは「その読み単独で変換したときだけ出る」出現条件である。入出力はUTF-16 LEまたはShift_JISで、UTF-8は不可。

採用: standalone-only を abbreviation と分ける判断。文字コード判定を変換器の仕事とする原則。
参考: https://atmarkit.itmedia.co.jp/ait/articles/1911/15/news013.html

### macOS標準日本語入力

ユーザ辞書は読みと語句のみのplist。追加辞書はCSVで品詞を持ち、メモは登録されない。

採用: annotation (表示用) と comment (非表示) の分離。plistと追加辞書CSVの両対応。
参考: https://support.apple.com/ja-jp/guide/japanese-input-method/jpim10226/6.3/mac/15.0

## 辞書形式の前例

### Rime (.dict.yaml)

YAMLヘッダ (name、version、sort、columns、import_tables) とタブ区切り本文。columns宣言、sort意味論の明示、辞書合成、重みなしエントリへの既定値補完、生成規則の分離が特徴。

採用: columns宣言の正当化。行順とpriorityの意味論の明文化。辞書合成とレイヤー優先順位の考え方。
不採用: YAMLヘッダ (型の曖昧さ)、ファイル名一致の制約、尺度無定義のweight。
参考: https://www.mintimate.cc/en/guide/customizationInput.html

### fcitx5 / libime table辞書

config、Rule、Data、Phraseのセクション分離。入力キーの文字集合宣言。表記だけ列挙して読みを生成するエントリ種別。ソース形式と実行時バイナリの分離。

採用: セクション分離の発想。生成規則をコア形式に入れない判断。
不採用: 空白区切り、メタデータと品詞の不在。
参考: https://fcitx5-android.github.io/en/faq/

### SudachiDict / UniDic / IPADIC

形態素解析辞書。品詞4階層、活用型と活用形の分離、原形、読みと発音の分離、正規化表記、辞書形IDによる束ね、語構成、簡易版と詳細版のプロファイル。

採用: 読み・発音・原形の分離。活用型と活用形の分離。group_id による束ね。normalized_surface、segments。適合レベル分けの前例。
不採用: 左/右文脈IDとコストの素の数値をコアに置くこと。固定列位置依存とCSV引用符問題。30列級のフィールド数をコアに入れること。
参考: https://clrd.ninjal.ac.jp/unidic/faq.html

### JMdict

安定したエントリID、複数表記と複数読みの束ね、読みと表記の対応制限、表記側と読み側で分かれた優先度、情報タグ、分野と用法タグ。

採用: id と group_id の標準化。domain、usage の標準キー。
不採用: XML形式そのもの。参考文献由来の優先度コード。
参考: https://www.edrdg.org/jmdict/jmdict_dtd_h.html

### TEI Lex-0 / OntoLex-Lemon

語彙資源の標準モデル。IDと言語タグ、form種別 (lemma、inflected、variant)、既定値の継承と上書き、エントリ、形、語義の三層分離、形態パターンの分離。

採用: form_type の標準化。辞書ヘッダ既定値とエントリ上書きの考え方。活用型を品詞から分離する根拠。
不採用: XMLやRDFの重さ。入力キーと候補順位の概念がない点。
参考: https://lex0.org/entries.html
参考: https://www.w3.org/community/ontolex/wiki/index.php?title=Final_Model_Specification

## きっかけ

田中さんの投稿「IME開発者のみなさん！！ 辞書形式統一しませんか！！！」
https://x.com/yksr_melt/status/2138952154320666967
