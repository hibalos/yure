# yure

> **[English](README.md) | [日本語](README.ja.md)**

**TUI の 2 次元空間で、軟組織（胸部）の揺れを科学するための生体力学ワークベンチ CLI（Pure Go）**

[NatuPy](https://github.com/mino-minomushi/NatuPy)（v0.1.0, MIT License, Copyright (c) 2026 るー @ru__ru__ru__ru）の数式物理モデルを Pure Go に移植し、Python 依存ゼロの単一バイナリとして側面断面プロファイル比較・正面サーフェス格子・部品アブレーション・60Hz 自由揺れ・非線形共振スイープ・ローカル国産 LLM（`llama-server` + GBNF + RAG）による解説を統合しています。

## インストール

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

## 特徴
- **Pure Go 移植 & 数値検証済み**：NatuPy `validation/results.csv` 全 52 ケースを `0.0011 mm` 以内で再現（`go test ./internal/physics`）。
- **部品を外して解剖する（Ablation）**：12 本の片方向ストラップを両方向線形バネ（Linear Twin）に差し替えたり、二次項・速度項・外力項・履歴補正をリアルタイムに ON/OFF して、FEM との RMSE 差を mm 単位で観測可能。
- **2D TUI ならではの科学可視化**：
  - `yure` / `yure lab`：30fps 同期再生・コマ送り・部品 ON/OFF・`Tab` による入力 ⇄ 図フォーカス切替・`w` による 5 ビュー切替（`SIDE PROFILE (Z-Y)` → `FRONT MESH (X-Y)` → `ORBIT FRONT (X-Y)` → `ORBIT SIDE (Z-Y)` → `PHASE (Y-Vy)`）・`l` による 4 レンズ切替・`f` による FEM 参照ケースジャンプ（ダンス ⇄ 走行）・`s` 設定モーダル（`+/-` で ±10 mL 補間・言語保存、`a` でモデル部品直開）・`?` ヘルプモーダル・19 点マップ・ピン比較・`experiment.toml` & Markdown 出力（表示中レンズ・部品・根拠レベル・`INTERP/DOUBT` を保存）・常駐 `AI ›` 入力欄＆26枚アトミックカード生き字引パネル
    - **自由揺れモード**：60Hz リアルタイム計算でキャンバス内ドラッグによる仮想外力＆リリース後の自由減衰計測、クリック／`i` で縦衝撃、`←`/`→` で水平衝撃、`r` で静止状態へリセット可能（胸郭駆動近似であり局所接触 FEM ではありません）
  - `yure fig`：FEM 正解 / NatuPy / 線形双子の 3 列 Braille 比較（mm/dot 固定・1:1 縦横比）＋`PtP` / `vs FEM %` 差分＋上位アクティブストラップ張力帯
    - `--lens ablation|garment|fps|physbone`：アブレーション比較（デフォルト）、`NONE|BRA|SPORTS` 横並び比較、`Native|60|30 fps` 縮小比較、`PhysBone` 振幅一致 vs 位相一致比較
    - デフォルト `--view profile`：横から見た実寸断面プロファイル（胸壁 `| → +Z 前方, +Y 上`）。静止断面ゴースト・上死点 MAX・下死点 MIN をストロボ重ね描き
    - `--view mesh`：2-5-5-5-2 の 19 点正面サーフェス格子（X-Y）
    - `--view orbit --plane front|side|phase`：先端 N3 の軌道ループ / 位相図
  - `yure fold`：上下半周期の反転重ね合わせ図 & 上下非対称指数 $AI = (U-D)/(U+D)$
  - `yure sweep`：周波数 × 加振強度 × 軸の 2D 非線形共振マップ（`Hz / BPM` 二段軸・`RUN 162–180 BPM (★168)` 帯・静止固有振動数 `f₁` マーカー）。`--compare bra --axes x,y,z` で軸別抑制率ヒートマップ（`ΔGain %`）を描画（既定 `--amps 1,5,10,15,20`）
  - `yure doctor`：モーション CSV の軸・重力（`-9.80665`）・cm/m 混同・fps 不足・角速度ゼロ（映像追跡の並進のみ入力）チェック
  - `yure ask`：ローカル `llama-server`（極小 `edama` 等）＋ GBNF 文法制約＋ 26 枚アトミックカード RAG＋確定値整合性ガード（矛盾/文字反復/幻覚フラグ検出時は Go 製決定論的サマリーへ自動フォールバック）・複数体積同時比較・範囲外体積エラー・明示モーション保持（`run_unseen`/`dance`/`sine_y`）・`--lang auto|ja|en` 対応
  - `yure config`：`path` / `show` / `set <key> <value>` で言語（`auto|ja|en`）・既定体積/条件・スプラッシュ・LLM 設定を永続管理

## ビルドと実行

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

# Compare3 レンズ（FPS / PhysBone / Garment）
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens fps
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens physbone
./yure fig --adult --volume 743.54 --motion run_fitted --lens garment

# 5) 永続設定と言語切替（優先順位: --lang > YURE_LANG > config.toml > OS locale）
./yure config path
./yure config show
./yure config set lang en
./yure config set default_volume 500

# 6) ローカル国産 LLM（自動起動 Sidecar / 手動起動 llama-server）
# モデルと llama-server が検出されれば yure ask / yure が自動でバックグラウンド起動・終了します（起動タイムアウト 30s）
./yure model status
./yure model path
./yure model pull --url <https://.../edama-yure-m20-v2.gguf>  # GGUF v2/v3 ヘッダー検証＆一時ファイル原子的置換

# 自動起動（起動ログは stderr に1行だけ出力し、stdout は汚しません）
./yure ask --adult "743mLの走行で下に沈まない理由を線形バネと比較して教えて"
./yure ask --adult --lang en "Compare 400mL and 500mL when running."
./yure ask --adult --model /path/to/edama-yure-m20-v2.gguf "NatuRustとsymplect3dの違いは？"
# --no-auto-llm は自動起動を抑止します（すでに --llm-url / 127.0.0.1:8080 で応答しているサーバーはそのまま利用）
./yure ask --adult --no-auto-llm "NatuRustとは？"
./yure --adult --volume 743.54 --condition none --model /path/to/edama-yure-m20-v2.gguf

# 既存の手動起動 llama-server が http://127.0.0.1:8080 で応答していればそちらを優先利用します
llama-server -m /path/to/edama-yure-m20-v2.gguf --port 8080
```

### `yure` の常駐 `AI ›` 入力欄＆OpenOPPAI 生き字引パネル

`yure` は起動時から画面下部の常駐入力欄（`AI › `）にフォーカスを持ちます（実カーソル表示・`↑/↓` 履歴＋下書き復元・NFC 正規化貼り付け・空欄時の `Space`/`←`/`→` 再生操作）。`Tab` で入力 ⇄ 図の操作を切り替えられ、図の操作中に日本語を入力しても自動で入力欄へ移ります（`Esc` では終了せず、回答待ち中はキャンセル、80×24 狭い画面で回答パネル表示中は 1 回で回答を閉じます。終了は図操作中の `q` またはどの画面でも `Ctrl+C`）。

- **TUI 操作のみ**：`743.54mLの線形バネに変えて側面表示で下死点に止めて`
- **レンズ切替＋モデル推定値の解説**：`30fpsと60fpsを比較して` / `PhysBoneの硬さを見せて` / `ブラあり・なし・スポブラを並べて` / `スポブラ走行の-39%を見せて`
- **解説・質問のみ**：`非線形共振とは？` / `NatuRustとyureの違いを教えて`
- **操作＋解説**：`400mLのビキニにして、なぜ沈みにくいのか教えて`
- **補間体積＆整数略記**：`100.0–984.55 mL` の任意値に対応（`534 → 534.21`, `635 → 635.07`, `743/744 → 743.54`, `860 → 859.93`, `985 → 984.55` の整数略記に対応。中間体積は `INTERPOLATED` / `INTERP/DOUBT` として表示）
- **マウス操作＆統一クリックヘッダー／操作バー**：ヘッダーでモード切替（`[比較] 自由揺れ` / `[Compare] Free`）と日英切替（`[日本語] EN` / 狭幅 `[JA] EN`）をクリック（または `s` 設定）で即時適用・保存できます。1 行目の操作バーから体積（`◀`/`▶`）・着衣・図・動き／速さ・`設定 ›`（狭幅 `設定›`/`Set›`）を直接操作可能。右ペインの「試せる質問」クリックで即送信、図／入力欄クリックでフォーカス切替、ホイールで AI 回答・ヘルプをスクロールできます。
- **オフライン動作**：`llama-server` 未起動時は 2 秒以内にフォールバックし、日本語／英語ルールによるコマンド抽出＋埋め込み RAG 要約＋現在フレーム計算値を即座に表示します。

## ACP（Agent Client Protocol）連携

`yure acp` は **Agent Client Protocol（JSON-RPC 2.0 over stdio）** サーバーとして動作し、Zed・T3 Code・各種 ACP クライアントから生体力学シミュレーションと OpenOPPAI 生き字引 RAG を直接呼び出せます。

- **stdio 衛生**：`stdout` には改行区切り JSON-RPC 2.0 のみを出力します。起動ログ・エラー・sidecar 通知はすべて `stderr` に出ます。
- **非ブロッキング起動**：`initialize` は即座に応答し、ローカル `llama-server` は成人確認後の初回自然言語プロンプトで遅延起動してセッション中再利用されます（終了時に自動停止）。
- **年齢・対象範囲ゲート**：`--adult` なしで起動した場合、初回プロンプトで 18 歳以上・成人モデル範囲（NatuPy `adult=True`・FEM 縮約モデルで人体実測ではない旨）の確認を返し、`はい` / `yes` / `y` / `18歳以上` / `同意` / `/confirm-adult` で解除されます。

### クライアント設定例（Zed / T3 Code 等）

```json
{
  "agent_servers": {
    "yure": {
      "command": "/path/to/yure",
      "args": ["acp", "--adult", "--lang", "ja"]
    }
  }
}
```

任意のオプション：`--lang auto|ja|en`（`YURE_LANG` / `config.toml` / OS ロケールに対応）、`--llm-url <url>`、`--model <path>`、`--no-auto-llm`（自動起動を抑止。既存サーバーは利用可能）。

### 利用可能なスラッシュコマンド（`available_commands_update`）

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

## 注意事項（科学的誠実さ）
- 本家 NatuPy と同様、成人モデル対象の確認を必須としています。
  - `yure`（`yure lab`）は起動時に **18 歳以上の年齢確認ゲート → NatuPy 実物理（`743.54 mL / none` インパルス応答）の起動アニメーション（並行して LLM ウォームアップ） → Lab 本体** の 3 ステージで起動します（確認前はアニメーションも sidecar 起動も行いません）。`--adult --yes` で確認ゲートをスキップ（`--yes` 単独はエラー）、`--no-splash` で起動アニメーションをスキップできます。
  - ワンショットコマンド（`fig`, `fold`, `sweep`, `ask`, `dataset`）は `--adult` を指定すれば非対話で実行でき、`--adult` 未指定時は対話 TTY でのみ `[y/N]` 確認プロンプトを表示します（非 TTY・パイプ・CI では即エラー終了）。
- NatuPy は有限要素法（FEM）シミュレーションとの比較で同定されたモデルであり、人体での直接実測とは未比較です。
- 画面には常に根拠レベル（`[FEM]` / `[MODEL]` / `[DOUBTFUL]` / `[INTERPOLATED]` / `[INTERP/DOUBT]`）を表示します（`sports` 条件等は本家検証でも未検証・要注意扱い、補間体積は隣接離散体積からの線形補間・FEM 未検証です）。

## ライセンス・第三者帰属
- MIT License — 詳細は [LICENSE](LICENSE) および [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) を参照してください。
