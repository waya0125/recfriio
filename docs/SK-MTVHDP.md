# SKNET MonsterTV HDP (V1) (`3275:7010`)

SKNET MonsterTV HDP（初代 V1、ファーム適用後 USB ID `3275:7010` / コールドブート時 `1738:5211`）の Linux 向け対応メモです。

## 設計方針

- Quixun QRS-UT100B（`internal/ut100b`）と設計が混同しないよう、専用パッケージ `internal/mtvhdp` として分離実装しています（`internal/ut100b` は無変更）。
- `recfriio` の `--mtvhdp` オプション（または自動検出）から呼び出せます。

## ファームウェアの準備と投入

コールドブート時の `1738:5211` に対して、`SKNET_AS11Loader.sys` から取り出したファームウェアを `ut100b-firmware` で投入すると `3275:7010` として再列挙されます。

```bash
# 取り出し（初回のみ）
bin/ut100b-firmware extract /path/to/SKNET_AS11Loader.sys -o asv5211-firmware.bin

# コールドデバイスへ投入
bin/ut100b-firmware load asv5211-firmware.bin
```

## 録画コマンド例

```bash
# 地デジ 19ch を内蔵 B-CAS 復号ありで標準出力へ流す（Mirakurun 用）
bin/recfriio --mtvhdp --b25 19 - -
```

## 検証結果（Mirakurun 4.3.0 Docker）

検証環境（Ubuntu 24.04 / Mirakurun 4.3.0 Docker コンテナ）にて以下の実機テストを通過しました。

- **単体 30 分連続録画**（GR 19ch）:
  - `3,609,149,176 B (3.4 GB) / 19,197,602 pkts / sync_err=0 / tei=0 / cc_err=0 / scrambled=0`
- **DELL 0RX482 との同時稼働テスト**（30秒×3ch 切替＋5分連続録画）:
  - 19ch 30s (`56.6 MB`), 21ch 30s (`59.0 MB`), 22ch 30s (`58.6 MB`), 19ch 300s (`613.6 MB`) — 全ファイル `sync_err=0 / tei=0 / cc_err=0 / scrambled=0`
- **デコード確認**:
  - `ffprobe` / `ffmpeg` で `mpeg2video (1440x1080)` + `aac (48kHz, stereo)` をエラーなしでデコード確認済み。

## 残課題（今後の運用・検証項目）

- コールドブート時（`1738:5211`）の自動ファームロード運用（udev ルールまたは Docker エントリポイントへの組み込み）
- 姉妹リポジトリ `BonDriver_Friio` の Windows 実機 DLL ビルドおよび TVTest 等での動作確認（Linux 側 `ctest` まで完了）
- 本番 Mirakurun 環境への反映判断
