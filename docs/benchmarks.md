# ベンチマーク

Goの参照実装の速度とメモリ確保量の測り方と、測定結果の記録である。

## 測り方

```sh
cd implementations/go
go test -run '^$' -bench . -count 6 .
```

入力は `bench_test.go` が固定の乱数シードで生成するので、毎回同じ内容になる。実在の辞書はライセンスの都合でリポジトリに含めていない。

| 名前 | 内容 |
|---|---|
| Convert/SKKToYOMI | SKKからYOMI |
| Convert/SKKInEUCJPToYOMI | EUC-JPのSKKからYOMI。文字コードの判定を含む |
| Convert/YOMIToSKK | YOMIからSKK |
| Convert/MozcSystemToYOMI | Mozcシステム辞書からYOMI |
| Convert/Format | `--fmt` に当たる処理。行の順序を崩したYOMIを正規形にする |
| Check | `--check` に当たる処理。入力は正規形のYOMI |

変更の前後を比べるときは、同じマシンで測った2つの結果を [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) に渡す。所要時間はマシンとその負荷で変わる。確保量 (B/op) と確保回数 (allocs/op) はほとんど変わらないので、先にこの2つを見るとよい。

CIの benchmark ワークフローは、プルリクエストでは変更前と変更後、mainへのpushでは直前のコミットとの比較を実行し、結果をジョブのサマリーと成果物に残す。悪化しても失敗にはしない。

## 実在辞書での記録

測定日は2027-01-02。環境は Core i5-1335U、Windows 11、Go 1.27.5。各3回の平均で、ファイルの読み書きは含まない。変更前はコミット 8f5c612 である。

| 処理 | 入力 | 時間 | 確保量 | 確保回数 |
|---|---|---|---|---|
| SKKからYOMI | SKK-JISYO.L | 532ms → 159ms | 361MB → 152MB | 301万 → 32万 |
| YOMIからSKK | 上の結果の正規形 | 621ms → 392ms | 343MB → 181MB | 654万 → 134万 |
| MozcからYOMI | dictionary00.txt | 460ms → 180ms | 354MB → 229MB | 317万 → 103万 |
| `--fmt` | 上の結果 | 1,046ms → 322ms | 570MB → 233MB | 904万 → 192万 |
| `--check` | 上の結果の正規形 | 1,419ms → 349ms | 570MB → 130MB | 904万 → 218万 |

変更の前後で、SKK-JISYO.L、SKK-JISYO.geo、dictionary00.txt、Anthyの base.t を使う16通りの変換と検証を実行し、出力と警告がバイト単位で一致することを確かめた。損失レポートは、JSONのキーの順序を除いて一致した。

## 採用しなかった方法

- extの遅延解析。不正なJSON、重複キー、範囲外の数、禁止文字は読み込み時に報告する必要があるため、生のJSONを保持しても全文の走査は省けない。公開している `Entry.Ext` の型も変わる。代わりに、検証と値の組み立てを1回の走査にまとめた。
- エントリの値のスライス化。公開している `Dictionary.Entries` の型が変わる。代わりに、エントリを256件ずつまとめて確保した。
- 並列パース。警告の件数と順序、宣言を超えた列の番号付けは行の順序に依存するため、チャンクごとの結果をまとめる処理が要る。上の時間では、その複雑さに見合わないと判断した。
