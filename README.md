# yure

**TUI の 2 次元空間で、軟組織（胸部）の揺れを科学するための生体力学ワークベンチ CLI（Pure Go）**

[NatuPy](https://github.com/mino-minomushi/NatuPy)（v0.1.0, MIT License, Copyright (c) 2026 るー @ru__ru__ru__ru）の数式物理モデルを Pure Go に移植し、Python 依存ゼロの単一バイナリとして 2D 軌道比較・部品アブレーション・非線形共振スイープ・ローカル国産 LLM（`llama-server` + GBNF + RAG）による解説を統合しています。

## 特徴
- **Pure Go 移植 & 数値検証済み**：NatuPy `validation/results.csv` 全 52 ケースを `0.0011 mm` 以内で再現（`go test ./internal/physics`）。
- **部品を外して解剖する（Ablation）**：12 本の片方向ストラップを両方向線形バネ（Linear Twin）に差し替えたり、二次項・速度項・外力項・履歴補正をリアルタイムに ON/OFF して、FEM との RMSE 差を mm 単位で観測可能。
- **2D TUI ならではの科学可視化**：
  - `yure fig`：FEM 正解 / NatuPy / 線形双子の 3 列 Braille 軌道比較（mm/dot 固定・1:1 縦横比）＋上位アクティブストラップ張力帯
  - `yure lab`：同期再生・コマ送り・部品 ON/OFF・正面/側面/位相図/19点マップ切替・ピン比較・`experiment.toml` & Markdown 出力
  - `yure fold`：上下半周期の反転重ね合わせ図 & 上下非対称指数 $AI = (U-D)/(U+D)$
  - `yure sweep`：周波数 × 加振強度 × 軸の 2D 非線形共振マップ
  - `yure doctor`：モーション CSV の軸・重力（`-9.80665`）・cm/m 混同・fps 不足チェック
  - `yure ask`：ローカル `llama-server`（極小 `edama` 等）＋ GBNF 文法制約＋ OpenOPPAI RAG による実測連動解説

## ビルドと実行

```bash
go test ./...
go build -o yure ./cmd/yure

# 1) 静止 3 列比較図（FEM vs NatuPy vs 線形双子）
./yure fig --adult --volume 743.54 --condition none --motion run_fitted

# 2) インタラクティブ 2D 生体力学ワークベンチ
./yure lab --adult --volume 743.54 --condition none

# 3) 上下反転重ね合わせ & 非対称指数 AI
./yure fold --adult --volume 400 --condition none --freq 2.7 --amp 20

# 4) 周波数 × 加振強度の 2D 非線形共振マップ
./yure sweep --adult --volume 743.54 --condition none --axis y

# 5) ローカル国産 LLM（llama-server）連携
llama-server -m /path/to/edama-petit-mobile-m29-bal-v2.gguf --port 8080
./yure ask --adult "743mLの走行で下に沈まない理由を線形バネと比較して教えて"
```

## 注意事項（科学的誠実さ）
- 本家 NatuPy と同様、成人モデル対象の確認として `--adult` フラグを必須としています。
- NatuPy は有限要素法（FEM）シミュレーションとの比較で同定されたモデルであり、人体での直接実測とは未比較です。
- 画面には常に根拠レベル（`[FEM]` / `[MODEL]` / `[DOUBTFUL]`）を表示します（`sports` 条件等は本家検証でも未検証・要注意扱いです）。
