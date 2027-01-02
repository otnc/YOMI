# 実装ガイド

IMEや辞書ツールをYOMIに対応させるための手引きである。要求の正確な定義は [SPEC.md](../SPEC.md) にある。

## 取り込みだけに対応する

ユーザー辞書を取り込むIMEは、読み込んだ辞書をYOMIとして書き出さない限り、知らない列やフラグを保持しなくてよい。次の手順で読める。[examples/minimal_reader.py](../examples/minimal_reader.py) はこの手順の実装例である。

1. UTF-8として読む。不正なバイト列があればエラーにする。文字コードを推測しない。
2. `# format: yomi/0.x` を確かめる。メジャー版が0でなければエラーにする。
3. `# columns:` から列の順序を得る。宣言がなければ標準の8列とする。
4. `#` で始まらない行をタブで分け、列名と対応させる。行の途中で終わっている列は空とみなす。
5. reading、surface、annotation の `\t`、`\n`、`\r`、`\\`、`\#` を元の文字に戻す。
6. reading か surface が空の行と、禁止文字 (SPEC.md 2章) を含む行を、警告して除外する。

reading にも surface にもUnicode正規化を適用しない。正規化すると、人名や地名の旧字が別の字になる。読みの比較だけは、両方をNFCにして行う。

## 候補の出し方

| 列、フラグ | IMEの動作 |
|---|---|
| suppress | 読みと表記が同じ候補を、品詞によらず隠す |
| suggestion-only | 予測候補にだけ出す |
| standalone-only | その読みだけを変換したときに出す |
| priority | 同じ読みの候補を、大きい順に並べる。ほかの辞書の値とは比べない |
| annotation | 候補の横に表示してよい |
| comment | 利用者に見せない |
| ext の language | 入力言語が一致するときだけ使う。なければメタデータの language に従う |

suppress と suggestion-only を表せないIMEは、該当するエントリを取り込まない。通常のエントリとして取り込むと、隠すはずの語が候補に出る。

知らない品詞IDは、末尾の `.` 以降を1つずつ外し、知っているIDになるまで上の階層をたどる。`proper-noun.person.family` を知らなければ `proper-noun.person`、次に `proper-noun` を使う。どの階層も知らなければ名詞などの既定の品詞を使い、警告する。

第三者の辞書を取り込む場合は、surface に改行を含むエントリを利用者に示し、確認を求めることを勧める。

## 書き出しに対応する

- reading、surface、pos の3列を書けば、ユーザー辞書として十分に使える。
- 独自の品詞は最も近い共通品詞IDに変え、元の名前を ext の `x-original-pos` に書く。対応表は [docs/pos.md](pos.md) にある。
- 独自の情報は ext の `x-<エンジン名>` に書く。ほかの実装はこれを保持する。
- 読み込んだYOMIファイルを編集して書き戻す場合は、知らない列、フラグ、メタデータ、ext のキーをそのまま残す。

書き出したファイルは `yomi-convert --fmt` で正規形にできる。正規形での出力は必須ではない。

## 確かめる

[testdata/conformance.json](../testdata/conformance.json) に、実装に共通のテストベクタがある。取り込みだけの実装では、kind が `reject` の入力をエラーにし、`canonical` の入力からエントリを正しく読めることを確かめる。形式の説明は [testdata/README.md](../testdata/README.md) にある。

Goで書かれたツールなら、参照実装をそのまま使える。

```go
result, err := yomi.Convert(data, yomi.Options{To: "mozc"})
```

大きなYOMIファイルは、全体をメモリに載せずに1エントリずつ読める。書き出しには `yomi.NewWriter` を使う。

```go
reader, err := yomi.NewReader(file)
if err != nil {
	return err
}
for entry, err := range reader.All() {
	if err != nil {
		return err
	}
	fmt.Println(entry.Reading, entry.Surface)
}
```
