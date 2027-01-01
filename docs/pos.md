# 品詞ID登録簿

YOMIの共通品詞IDと、各IMEの品詞名との対応表である。複数の原文名が1つの共通IDに対応するため、変換器は原文名を ext の `x-original-pos` に保持する。形式と出力の条件は [SPEC.md](../SPEC.md) の3.1節に示す。

## 登録簿

| ID | 日本語ラベル | 主な対応元 |
|---|---|---|
| unknown | 不明 | その他 |
| none | 無品詞 | 品詞なし、無品詞 |
| noun | 名詞 | 名詞、一般名詞、普通名詞 |
| noun.suru | サ変名詞 | 名詞サ変、サ変名詞、さ変名詞 |
| noun.zuru | ザ変名詞 | 名詞ザ変、ざ変名詞 |
| noun.adjectival | 形動名詞 | 名詞形動、形動名詞 |
| noun.suru-adjectival | サ変形動名詞 | 名サ形動、さ変形動名詞 |
| noun.adverbial | 副詞的名詞 | 副詞的名詞 |
| noun.single-kanji | 単漢字 | 単漢字 |
| proper-noun | 固有名詞 | 固有名詞、固有一般、その他の固有名詞 |
| proper-noun.person | 人名 | 人名、固有人名 |
| proper-noun.person.family | 姓 | 姓、固有人姓 |
| proper-noun.person.given | 名 | 名 |
| proper-noun.person.other | その他の人名 | その他の人名、固有人他 |
| proper-noun.place | 地名 | 地名、地名その他、固有地名、単純地名 |
| proper-noun.place.suffixed | 接尾語付き地名 | 接尾語付き地名 |
| proper-noun.organization | 組織名 | 組織、組織名、固有組織 |
| proper-noun.product | 商品名 | 固有商品 |
| proper-noun.work | 作品名 | (新規) |
| verb | 動詞 | 動詞 |
| verb.godan | 五段動詞 | 五段動詞 |
| verb.godan.\<row\> | 五段動詞 (行別) | 動詞カ行五段、カ行五段、か行五段等。rowは a、ka、ga、sa、za、ta、da、na、ha、ba、pa、ma、ya、ra、wa |
| verb.ichidan | 一段動詞 | 一段動詞、動詞一段 |
| verb.suru | サ変動詞 | サ変動詞、動詞サ変 |
| verb.zuru | ザ変動詞 | ザ変動詞、動詞ザ変 |
| verb.kuru | カ変動詞 | カ変動詞、動詞カ変 |
| verb.rahen | ラ変動詞 | ラ変動詞、動詞ラ変 |
| verb.nahen | ナ変動詞 | ナ変動詞 |
| adjective.i | 形容詞 | 形容詞 |
| adjective.na | 形容動詞 | 形容動詞 |
| adjective.tari | 形動タリ | 形動タリ |
| adverb | 副詞 | 副詞 |
| rentaishi | 連体詞 | 連体詞 |
| conjunction | 接続詞 | 接続詞 |
| interjection | 感動詞 | 感動詞 |
| independent | 独立語 | 独立語、その他自立語 |
| particle | 助詞 | 助詞 |
| particle.final | 終助詞 | 終助詞 |
| auxiliary | 助動詞 | 助動詞 |
| prefix | 接頭語 | 接頭語、接頭辞 |
| prefix.person | 姓名接頭語 | 姓名接頭語 |
| prefix.place | 地名接頭語 | 地名接頭語 |
| prefix.number | 冠数詞 | 冠数詞、数字列接頭語 |
| suffix | 接尾語 | 接尾語、接尾辞、接尾一般 |
| suffix.person | 人名接尾語 | 接尾人名、人名接尾語 |
| suffix.place | 地名接尾語 | 接尾地名、地名接尾語 |
| suffix.organization | 組織名接尾語 | 組織名接尾語 |
| suffix.counter | 助数詞 | 助数詞 |
| suffix.number | 数字列接尾語 | 数字列接尾語 |
| ordinal | 序数詞 | 序数詞 |
| number | 数 | 数、数詞 |
| symbol | 記号 | 記号 |
| symbol.alphabet | アルファベット | アルファベット |
| symbol.emoticon | 顔文字 | 顔文字 |
| symbol.punctuation | 句読点 | 句読点 |
| phrase | 句・定型文 | (新規) |
| phrase.idiom | 慣用句 | 成句、慣用句 |

## 品詞ではなくフラグになるもの

既存形式では振る舞いが品詞欄に同居している。YOMIでは分離する。

| 原文名 | YOMIでの表現 |
|---|---|
| 短縮よみ、短縮読み | pos=unknown、flags=abbreviation,standalone-only |
| サジェストのみ | pos=unknown、flags=suggestion-only |
| 抑制単語 | pos=unknown、flags=suppress |
| 独立語 | pos=independent、flags=isolated |

## 対象外と未対応

- 文語活用 (四段、上二段、下二段) と形容詞ウ/イ/エは v0.2 の登録簿に含めない。原文名を x-original-pos に保持して往復させる。
- Anthyの品詞クラスは一部のみ対応付け済み (T35、JN、CN、KJ、KY、KS)。未対応クラスは ext の x-anthy.class に保持する。
- Mozcの左/右文脈IDとazooKeyの連接ID・意味クラスIDは、id.def等の対応表なしでは品詞に解決できない。ext に原値を保持する。抽象接続クラス (ext の connection) の登録簿は今後の課題である。

## 参考

- Mozcユーザー辞書品詞: https://github.com/fcitx/mozc/blob/main/src/data/rules/user_pos.def
- ATOK品詞一覧: https://atok.com/other/support/howtouse/mac/shrd/shrd_hinsi.htm
- macOS追加辞書: https://support.apple.com/ja-jp/guide/japanese-input-method/jpim10226/6.3/mac/15.0
- Meltype語の辞書: https://github.com/meltype/Meltype/blob/main/dictionaries/words/AGENTS.md
