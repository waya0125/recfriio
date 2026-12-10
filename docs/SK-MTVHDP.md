# SKNET MonsterTV HDP (V1)（ASICEN ASV5211 + ASIE5606 + 57.143 MHz IF PLL）

SKNET MonsterTV HDP（初代 V1、地デジ・CATV）を Go 版の `recfriio --mtvhdp` で使うときの説明と、中身を調べた結果です。  
共通の使い方とオプションは [README](../README.md) にあります。

## 1. 概要

| 項目 | 内容 |
|---|---|
| USB ID | `1738:5211`（ファームが無い状態）→ `3275:7010`（ファームを送ったあと） |
| 放送波 | 地デジ（UHF 13〜62ch）・CATV（C13〜C63ch） |
| チューナー数 | 1 |
| B-CAS | 本体のスロット（外付けのカードリーダー `--pcsc` も可） |
| ファームウェア | 電源が入るたびに送る必要がある（ASV5211 共通の 16 KiB ファーム） |
| Linux | [recfriio](../README.md)（`--mtvhdp`） |
| Windows | [BonDriver_Friio](https://github.com/waya0125/BonDriver_Friio) |

## 2. 準備

udev ルールは [README の「準備」](../README.md#準備) にあります（`1738:5211` と `3275:7010` の両方に書き込み権限が必要です）。

MonsterTV HDP (V1) は QRS-UT100B と同じ ASV5211 ブリッジを使っているため、電源が入るたびにファームの無い状態（`1738:5211`）で起動します。  
ASV5211 向けの 16 KiB（`0x4000` バイト）ファームを送ると `3275:7010` として再列挙されます。  
ファームはメーカーの著作物なので、このリポジトリには含めていません。

```bash
# 既知の ASV5211 ファーム（起動アドレス自動判定）を送る
bin/ut100b-firmware load asv5211-firmware.bin

# 未知のファーム（別ドライバから取り出したもの等）を送る場合は起動アドレスを指定
bin/ut100b-firmware load /path/to/firmware.bin --index 0x5399
```

- `ut100b-firmware load` は再列挙先として `3275:7020`（UT100B）と `3275:7010`（MonsterTV HDP V1）の両方を待ち受けます（`firmware.LoadAny`）。
- `recfriio --mtvhdp --firmware asv5211-firmware.bin ...` とすると、ファームの無い `1738:5211` しか無いときに自動で送ってから `3275:7010` を開きます（既知ハッシュのファームが対象）。
- 現時点で `ut100b-firmware extract` が自動切り出しに対応しているローダー（`KnownLoaders`）は `Quixun_AS11Loader.sys` の 2 版のみです。SKNET のローダーからの直接 `extract` は未対応です。

## 3. 使い方

- 受けられるのは地デジ（`13`〜`62`）と CATV（`C13`〜`C63`、`K13` 表記可）です。
- 本体の ASIE5606 が USB 転送でかける DES は自動で外します（放送の B25 スクランブルとは別）。
- `--b25` は内蔵スロットの B-CAS カードを使います。外付けのカードリーダーを使うときは `--pcsc` を付けます。
- ヌルパケット（PID `0x1fff`）はハードウェアの TS フィルターで捨てているため、`--strip` が無くても出力されません。
- ほかのプロセスが使用中の機器はスキップされます（USB インターフェースを取得できないため）。
- 環境変数 `RECFRIIO_USB_TRACE=1` で、制御転送をすべて標準エラーに出力できます。

```bash
# 地デジ 19ch を 30 秒、内蔵 B-CAS で復号して録画
bin/recfriio --mtvhdp --b25 19 30 out.ts

# Mirakurun から標準出力へ流し続ける例
bin/recfriio --mtvhdp --b25 --strip 19 - -
```

### Mirakurun（`tuners.yml`）の設定例

```yaml
- name: MonsterTV-HDP
  types:
    - GR
  command: /usr/local/bin/recfriio --mtvhdp --b25 --strip --firmware /usr/local/lib/recfriio/asv5211-firmware.bin <channel> - -
  decoder: ~
  isDisabled: false
```

## 4. 動作確認の記録

Ubuntu 24.04（kernel `6.8.0-155-generic`、amd64）および Mirakurun 4.3.0 Docker コンテナで実機確認しました。

| 確かめたこと | 結果 |
|---|---|
| 単体試験（`go test ./...`） | `internal/mtvhdp`（PLL フレーム計算・周波数計算ほか）を含む全テストパッケージ通過 |
| Mirakurun 単体 30 分連続録画（GR 19ch、`--b25`） | `3,609,149,176 B`（3.4 GB）、`19,197,602` パケット、`sync_err=0 / tei=0 / cc_err=0 / scrambled=0`、`pat=17978 / sdt=899 / eit=99836`、終了コード 0 |
| DELL 0RX482 との同時稼働（30 秒×3ch 切替） | 19ch（`56.6 MB`）・21ch（`59.0 MB`）・22ch（`58.6 MB`）すべて `sync_err=0 / tei=0 / cc_err=0 / scrambled=0` |
| DELL 0RX482 との同時稼働（5 分連続、GR 19ch） | `613.6 MB`、`sync_err=0 / tei=0 / cc_err=0 / scrambled=0` |
| 映像・音声の実デコード（`ffprobe` / `ffmpeg`） | `hdp-p1-ch19-30s.ts` で `mpeg2video (1440x1080)` + `aac (48kHz, stereo)` をエラー無しでデコード完了 |

まだ確かめていないこと・残課題:
- CATV（`C13`〜`C63`）チャンネルでの実機受信
- 外付けカードリーダー（`--pcsc`）との組み合わせ
- 30 分を超える長時間連続録画
- `SKNET_AS11Loader.sys` からの `ut100b-firmware extract` 直接対応
- コールドブート（`1738:5211`）時の udev / Docker エントリポイントでの自動ファームロード運用
- 姉妹リポジトリ `BonDriver_Friio` の Windows 実機 DLL ビルドおよび TVTest 等での動作確認（Linux 側 `ctest` まで完了）

## 5. 注意事項

- 電源が入るたびにファームを送る必要があります（`--firmware` を付けるか、`ut100b-firmware load` で投入します）。
- `--hdp` は C/C++ 版 recfriio 互換で **QRS-UT100B（`3275:7020`）** を指します。MonsterTV HDP (V1)（`3275:7010`）を明示指定する場合は **`--mtvhdp`** を使用してください。
- `--card-log` の記録には鍵が入ります。人に渡さないでください。
- MonsterTV HDP2 など別リビジョンの製品は実機が無いため未確認です。

## 6. 技術メモ

実装（`internal/mtvhdp/`）とドライバ解析（`SKNET_HDTV_V1_BDA.sys` / `Hdus.cpp`）から確認したハードウェア・制御仕様です。

### 6.1 ハードウェア構成

| 部分 | 内容 | 確度 | 根拠 |
|---|---|---|---|
| USB ブリッジ | ASICEN **ASV5211**（8051 系マイコン内蔵） | 確実 | コールド ID `1738:5211` および ASV5211 ブート ROM 手順（`0xab`×3 + `0xac`）で `3275:7010` へ起動 |
| 暗号・カード IC | ASICEN **ASIE5606**（B 版、`0x09` の下位 3 bit が `6` → DES モード `0x80`） | 確実 | レジスタ `0x09` の応答、DES 復号、B-CAS ATR・APDU の実機疎通。I2C アドレスは `0x5a`（HDUS 基板）を先に試し、無応答なら `0x4a`（HDP 基板）へフォールバック |
| 復調部 | 東芝 **TC9050x 系**（I2C `0x20`） | 確実（系統は実測） | `SKNET_HDTV_V1_BDA.sys` 準拠の 88 レジスタ初期値でロックし、C/N レジスタ `0x8b`〜`0x8d`（24 bit）が正常値を返す |
| チューナー | **57.143 MHz IF 5 バイト PLL チューナー**（I2C `0xc0`、復調部のリピータ `0xfe` 経由） | 確実 | `SKNET_HDTV_V1_BDA.sys @ 0x1c27c` 準拠の 5 バイト PLL フレームで UHF 各局が正常ロック |

### 6.2 QRS-UT100B（`3275:7020`）との違いとパッケージ分離

QRS-UT100B（`3275:7020`）と MonsterTV HDP V1（`3275:7010`）は、USB ブリッジ（`ASV5211`）とカード／DES IC（`ASIE5606`）を共有していますが、**フロントエンドが異なります**。

- **QRS-UT100B（`internal/ut100b`）**: 4 MHz Low-IF ソニー製シリコンチューナー
- **MonsterTV HDP V1（`internal/mtvhdp`）**: 57.143 MHz IF の 5 バイト PLL チューナー＋専用の TC9050x 復調部初期値（88 ペア）

設計の混同を防ぐため、`internal/ut100b` は変更せず、復調部初期化と選局を `internal/mtvhdp` として独立させています。USB ブリッジ制御（`internal/asv5211`）、内蔵 B-CAS リーダー（`internal/asie5606`）、TS 同期アライナー（`ut100b.Aligner`）は共通利用しています。

### 6.3 選局と 5 バイト PLL フレーム計算

`internal/mtvhdp/tuner.go` の `PLLFrame(freqMHz)` は `SKNET_HDTV_V1_BDA.sys`（`@ 0x1c27c`）に準拠しています。

- 中間周波数: `IF = 57.143 MHz`（`loKHz = freqMHz * 1000 + 57143`）
- ステップ: `1/7 MHz`（`div = round(loKHz * 28 / 4000)`）
- バンド切替（第 4 バイト下位）:
  - `loKHz < 279143` → `0x01`（VHF-L）
  - `279143 <= loKHz < 526143` → `0x02`（VHF-H / mid）
  - `526143 <= loKHz` → `0x04`（UHF）
- 送信フレーム（5 バイト、復調部 `0x20` のリピータ `0xfe` → `0xc0` へ送信）:
  - `[ (div >> 8) & 0x7f, div & 0xff, 0x91, 0x80 | band, 0xe3 ]`

選局前後に復調部の AGC / 制御レジスタ（`0x1c`, `0x25`, `0x23`, `0x1e`, `0x1f`, `0x01`）を操作し、ロック後の C/N は `0x8b`〜`0x8d` の 24 bit 値から TC90522 地上波系と同じ多項式で dB 換算します。

### 6.4 USB バルク転送と TS フィルター

- エンドポイント: Bulk IN `0x81`（非同期 URB 32 本 × 16,384 B）
- TS フィルター: リセット後、`0x40` に `| 0x0f` を書き込み、除外 PID 範囲 `0x41`〜`0x43` に `0x1fff`（ヌルパケット）を設定してストリームを開始します。
