# yure

> **[English](README.md) | [日本語](README.ja.md)**

**TUI の 2 次元空間で、軟組織（胸部）の揺れを科学するための生体力学ワークベンチ CLI（Pure Go）**

[NatuPy](https://github.com/mino-minomushi/NatuPy)（v0.1.0, MIT License, Copyright (c) 2026 るー @ru__ru__ru__ru；物理係数・検証データは v0.2.0 / `631e85f` と同一）の数式物理モデルを Pure Go に移植し、Python 依存ゼロの単一バイナリとして側面断面プロファイル比較・正面サーフェス格子・部品アブレーション・60Hz 自由揺れ・非線形共振スイープ・ローカル国産 LLM（`llama-server` + GBNF + RAG）による解説を統合しています。

## インストール & 起動

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/hibalos/yure/main/install.sh | sh
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/hibalos/yure/main/install.ps1 | iex
```

### 起動

```sh
yure
```

（引数なしで `yure` を実行すると、インタラクティブ TUI ワークベンチ `yure lab` が起動します）

### Go がある場合

```sh
go install github.com/hibalos/yure/cmd/yure@latest
```

---

## アップデート方法（`yure update` ＆ 自動アップデート）

- **TUI 自動アップデート**：18 歳以上の年齢確認ゲート通過後、`yure` は 6 時間ごとに最大 1 回 `releases/latest` をバックグラウンドで確認します（3 秒タイムアウト・オフライン時は無音スキップ）。厳密な SemVer の新バージョンがあり実行ファイル配置先へ書き込み可能な場合は、SHA-256 検証付きで自動取得・原子的置換を行い、ステータスバーに 1 行通知（`v0.1.x へ自動更新しました（次回起動から反映）`）を出します。Homebrew や `/usr/local/bin` など権限がない配置先ではクラッシュせず案内のみ表示します。`yure acp` やワンショット CLI サブコマンドでは自動チェックを行いません。
- **自動アップデートの無効化**：`yure config set auto_update false` または環境変数 `YURE_NO_UPDATE_CHECK=1` で無効化できます。
- **手動アップデート**：

```sh
yure update --check           # 更新の有無のみ確認（バイナリ非変更）
yure update                   # ダウンロード・SHA-256 検証・原子的差し替え
yure update --version v0.1.1  # 指定バージョンのインストール（dev ビルドからの明示指定も可）
```

---

## ローカル AI モデルのダウンロードと使い方（任意・約 499 MiB）

`yure` は **モデルなし・完全オフラインでもそのまま動作します**（物理シミュレーション・60Hz 自由揺れ・26 枚カードの OpenOPPAI 生き字引 RAG・ルールベース TUI 操作はすべて単体で完結）。

さらに専用チューニング済みの国産極小モデル `edama-yure-m20-v2.gguf`（約 499 MiB、`third-intelligence/edama-petit-0.1-31b-a3b` / Apache-2.0 ベース）を使う場合は以下の手順で導入できます：

### 最短ルート：TUI 上のワンクリック導入ボタン

`yure` を起動し、右ペインの **`[ローカルLLMを導入 (約500MB)]`** ボタンをクリックするだけです（右ペインが隠れる狭幅 `80×24` の 3 列表示時は、上部バーの `設定›` をクリックするか `Tab → s` で設定モーダルを開き **`ローカルLLM`** から実行できます）。

- 既存の `llama-server` があればそのまま再利用し、未導入時のみ公式 `ggml-org/llama.cpp b13895` をキャッシュディレクトリへ自動取得します（SHA-256 検証済み・システム `PATH` は汚しません）。
- `edama-yure-m20-v2.gguf` を SHA-256 ＆ GGUF v2/v3 ヘッダー検証付きで保存します。
- 完了後は再起動不要でそのまま sidecar を起動し、`● 準備完了` になります。

### CLI ルート（`yure model pull`）

```sh
# 公式 edama-yure-m20-v2.gguf を取得（URL 省略可・固定 SHA-256 ＆ GGUF ヘッダー検証付き）
yure model pull

# 任意のカスタムモデル URL を検証付きで取得する場合
yure model pull --url https://example.com/custom.gguf --sha256 <hex> --out /path/to/model.gguf

# モデル・llama-server・キャッシュ先・ランタイム配置先の状態確認
yure model status
```

- `edama-yure-m20-v2.gguf` 検証済み SHA-256：`8af4be51bd59010a5d97084437462f034972ecdfc950f4595667d1183938aaac`
- キャッシュ先（`~/.cache/yure/models/edama-yure-m20-v2.gguf` または OS 標準キャッシュ）へ原子的置換で保存されます。
- 手動で `llama-server` を導入する場合（Intel Mac `darwin/amd64` を含む）：macOS は `brew install llama.cpp`、Linux / Windows は [ggml-org/llama.cpp Releases](https://github.com/ggml-org/llama.cpp/releases) から取得して `PATH` に配置するか、`YURE_LLAMA_SERVER=/path/to/llama-server` を設定してください。

### 使い方

```sh
# TUI 起動（モデルと llama-server が揃っていれば裏で自動起動し、終了時に自動停止します）
yure

# CLI から直接質問・自動実験
yure ask --adult "743mLの走行で下に沈まない理由を線形バネと比較して教えて"
```

- すでに自分で `llama-server` を `http://127.0.0.1:8080` で起動している場合は、二重起動せず既存サーバーを再利用します。
- 自動起動を抑止したい場合は `--no-auto-llm`（または `yure config set auto_llm false`）を指定してください。

---

## AI エージェントに渡す場合はこちら（Claude Code / Codex / Cursor / Zed / T3 Code）

お使いの AI コーディングエージェントや ACP クライアントから `yure` を使わせたい場合は、以下のどちらかを使ってください。

### 方法 A：コーディングエージェント（Claude Code / Codex / Cursor 等）へそのまま渡す指示文

以下をコピペしてエージェントに渡すと、インストール〜非対話での物理検証・解説までそのまま扱えます：

```text
`yure` CLI（NatuPy の Pure Go 移植・2D 軟組織生体力学ワークベンチ）を使って解析・検証してください。
未導入なら以下でインストールできます：
- macOS / Linux: curl -fsSL https://raw.githubusercontent.com/hibalos/yure/main/install.sh | sh
- Windows: irm https://raw.githubusercontent.com/hibalos/yure/main/install.ps1 | iex
最新版への更新: `yure update`（確認のみ: `yure update --check`）。

非対話コマンドでは必ず `--adult` を付けてください（引数なし `yure` は対話 TTY 専用でパイプ入力時は即終了します）。
よく使う非対話コマンド：
- 側面断面・アブレーション／3条件比較図：
  yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens ablation|garment|fps|physbone
- 半周期反転＆上下非対称指数 AI：
  yure fold --adult --volume 400 --condition none --freq 2.7 --amp 20
- 非線形共振マップ（Hz/BPM・ブラ抑制率比較）：
  yure sweep --adult --volume 743.54 --condition none --compare bra --axes x,y,z
- モーション CSV 診断（重力・軸・fps・角速度ゼロ検出）：
  yure doctor <motion.csv>
- 自然言語での実験＆OpenOPPAI 生き字引（`--no-auto-llm` で即オフライン決定論回答）：
  yure ask --adult "<質問>"
- 任意ローカル LLM（499 MiB GGUF）の取得（URL 省略可・固定 SHA-256 検証付き）：
  yure model pull
  yure model status
```

### 方法 B：ACP（Agent Client Protocol）サーバーとして接続（Zed / T3 Code 等）

`yure acp` は **JSON-RPC 2.0 over stdio** の ACP サーバーとして動作します（`stdout` には JSON-RPC のみ出力、起動ログ・エラー・sidecar 通知はすべて `stderr`）。

```json
{
  "agent_servers": {
    "yure": {
      "command": "yure",
      "args": ["acp", "--adult", "--lang", "ja"]
    }
  }
}
```

- `--adult` なしで起動した場合、初回プロンプトで 18 歳以上・成人モデル範囲の確認ゲート（`はい` / `yes` / `y` / `/confirm-adult`）を挟みます。
- 任意オプション：`--lang auto|ja|en`、`--llm-url <url>`、`--model <path>`、`--no-auto-llm`。

#### 利用可能な ACP スラッシュコマンド（`available_commands_update`）

| コマンド | 説明 | 例 |
| --- | --- | --- |
| `/ask <question>` | 自然言語で OpenOPPAI 生き字引に質問・自動実験 | `/ask OpenOPPAIとは？` |
| `/fig` | 側面断面 / 正面メッシュ / 軌道図（アブレーション比較） | `/fig 400 sports run_unseen` |
| `/fps` | Native / 60fps / 30fps 縮小率比較レンズ | `/fps 743.54 none run_fitted` |
| `/physbone` | NatuPy vs PhysBone（振幅一致 vs 位相一致硬化）比較レンズ | `/physbone 743.54 none run_fitted` |
| `/garment` | `NONE \| BRA \| SPORTS` 3 条件同時比較レンズ | `/garment 743.54 run_fitted` |
| `/fold` | 半周期反転・片方向ストラップ非対称性実験 | `/fold 400 none y 2.7 20` |
| `/sweep` | 非線形共振マップ（`Hz / BPM 168`、`bra` 軸別比較対応） | `/sweep 743.54 bra` |
| `/doctor <path.csv>` | 駆動 CSV 診断（重力・軸・単位・fps・角速度ゼロ） | `/doctor motion.csv` |
| `/model` | ローカル `edama-yure` モデル＆`llama-server` 状態表示 | `/model` |

---

## 特徴
- **Pure Go 移植 & 数値検証済み**：NatuPy `validation/results.csv` 全 52 ケースを `0.0011 mm` 以内で再現（`go test ./internal/physics`）。
- **部品を外して解剖する（Ablation）**：12 本の片方向ストラップを両方向線形バネ（Linear Twin）に差し替えたり、二次項・速度項・外力項・履歴補正をリアルタイムに ON/OFF して、FEM との RMSE 差を mm 単位で観測可能。
- **2D TUI ならではの科学可視化**：
  - `yure` / `yure lab`：30fps 同期再生・コマ送り・部品 ON/OFF・`Tab` による入力 ⇄ 図フォーカス切替・`w` による 5 ビュー切替（`SIDE PROFILE (Z-Y)` → `FRONT MESH (X-Y)` → `ORBIT FRONT (X-Y)` → `ORBIT SIDE (Z-Y)` → `PHASE (Y-Vy)`）・`l` による 4 レンズ切替・`f` による FEM 参照ケースジャンプ（ダンス ⇄ 走行）・`s` 設定モーダル（`+/-` で ±10 mL 補間・言語保存・ワンクリックローカル LLM 導入、`a` でモデル部品直開）・`?` ヘルプモーダル・19 点マップ・ピン比較・`experiment.toml` & Markdown 出力・常駐 `AI ›` 入力欄＆26枚アトミックカード生き字引パネル
    - **自由揺れモード**：60Hz リアルタイム計算でキャンバス内ドラッグによる仮想外力＆リリース後の自由減衰計測、クリック／`i` で縦衝撃、`←`/`→` で水平衝撃、`r` で静止状態へリセット可能（胸郭駆動近似であり局所接触 FEM ではありません）
  - `yure fig`：FEM 正解 / NatuPy / 線形双子の 3 列 Braille 比較（mm/dot 固定・1:1 縦横比）＋`PtP` / `vs FEM %` 差分＋上位アクティブストラップ張力帯
  - `yure fold`：上下半周期の反転重ね合わせ図 & 上下非対称指数 $AI = (U-D)/(U+D)$
  - `yure sweep`：周波数 × 加振強度 × 軸の 2D 非線形共振マップ（`Hz / BPM` 二段軸・`RUN 162–180 BPM (★168)` 帯・静止固有振動数 `f₁` マーカー）。`--compare bra --axes x,y,z` で軸別抑制率ヒートマップ（`ΔGain %`）を描画（既定 `--amps 1,5,10,15,20`）
  - `yure doctor`：モーション CSV の軸・重力（`-9.80665`）・cm/m 混同・fps 不足・角速度ゼロ（映像追跡の並進のみ入力）チェック
  - `yure ask`：ローカル `llama-server`（極小 `edama` 等）＋ GBNF 文法制約＋ 26 枚アトミックカード RAG＋確定値整合性ガード（矛盾/文字反復/幻覚フラグ検出時は Go 製決定論的サマリーへ自動フォールバック）・複数体積同時比較・範囲外体積エラー・明示モーション保持・`--lang auto|ja|en` 対応
  - `yure config`：`path` / `show` / `set <key> <value>` で言語（`auto|ja|en`）・既定体積/条件・スプラッシュ・`auto_llm`・`auto_update`・LLM 設定を永続管理
  - `yure update`：全 6 ターゲット（`darwin/{arm64,amd64}`, `linux/{amd64,arm64}`, `windows/{amd64,arm64}`）対応の検証付き自己アップデート（`--check`, `--version vX.Y.Z`）

## ビルドと実行例

```bash
go test -race ./...
go build -o yure ./cmd/yure

# 1) インタラクティブ 2D 生体力学ワークベンチ（デフォルト: 年齢確認 → NatuPy 実物理スプラッシュ → 側面断面再生）
./yure
./yure --adult --yes --no-splash --lang en --volume 743.54 --condition none

# 2) 静止 3 列側面断面比較図（デフォルト: --view profile, FEM vs NatuPy vs 線形双子）
./yure fig --adult --volume 743.54 --condition none --motion run_fitted

# 正面 19 点サーフェス格子 / 軌道ループ / 中間体積（線形補間）
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --view mesh
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --view orbit --plane front
./yure fig --adult --volume 500 --condition none --motion run_fitted

# 3) 上下反転重ね合わせ & 非対称指数 AI
./yure fold --adult --volume 400 --condition none --freq 2.7 --amp 20

# 4) 周波数 × 加振強度の 2D 非線形共振マップ（Hz/BPM + RUN 162–180 BPM + f₁）＆軸別ブラ比較
./yure sweep --adult --volume 743.54 --condition none --axis y
./yure sweep --adult --volume 743.54 --condition none --compare bra --axes x,y,z

# 5) 永続設定と言語切替（優先順位: --lang > YURE_LANG > config.toml > OS locale）
./yure config path
./yure config show
./yure config set lang en
./yure config set default_volume 500
./yure config set auto_update false

# 6) 自己アップデートの確認・適用
./yure update --check
./yure update
```

## 注意事項（科学的誠実さ）
- 本家 NatuPy と同様、成人モデル対象の確認を必須としています。
  - `yure`（`yure lab`）は起動時に **18 歳以上の年齢確認ゲート → NatuPy 実物理（`743.54 mL / none` インパルス応答）の起動アニメーション（並行して LLM ウォームアップ） → Lab 本体** の 3 ステージで起動します（確認前はアニメーションも sidecar 起動も行いません）。`--adult --yes` で確認ゲートをスキップ（`--yes` 単独はエラー）、`--no-splash` で起動アニメーションをスキップできます。
  - ワンショットコマンド（`fig`, `fold`, `sweep`, `ask`, `dataset`）は `--adult` を指定すれば非対話で実行でき、`--adult` 未指定時は対話 TTY でのみ `[y/N]` 確認プロンプトを表示します（非 TTY・パイプ・CI では即エラー終了）。
- NatuPy は有限要素法（FEM）シミュレーションとの比較で同定されたモデルであり、人体での直接実測とは未比較です。
- 画面には常に根拠レベル（`[FEM]` / `[MODEL]` / `[DOUBTFUL]` / `[INTERPOLATED]` / `[INTERP/DOUBT]`）を表示します（`sports` 条件等は本家検証でも未検証・要注意扱い、補間体積は隣接離散体積からの線形補間・FEM 未検証です）。

## ライセンス・第三者帰属
- MIT License — 詳細は [LICENSE](LICENSE) および [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) を参照してください。
- オプションのローカルモデル `edama-yure-m20-v2.gguf` は `third-intelligence/edama-petit-0.1-31b-a3b`（Third Intelligence, Apache License 2.0）からの派生モデルです。
