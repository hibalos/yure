# 軟組織物理・関連実装集 — 批判・考察・未検証・学術文献

> 編集注記: 実装上の限界、検証観点、未検証テーマ、基礎生体力学文献を整理したカード群です。

### PhysBone 再現検証（@_clip_out_）
<!-- aliases: physbone, springbone, @_clip_out_, clip_out, vrchat, 硬い, 硬さ, 硬化, 再現検証, タイミング -->
- 正規ID: @_clip_out_ PhysBone comparison
- 状態: [指摘・検証観点] 構造差による硬化
- 要点: 両方向バネ(PhysBone/SpringBone)は振幅合わせで底抜けと位相遅れが生じ、下死点タイミングを合わせるほどバネが過度に硬くなる。
- 注意: yure fig --lens physbone でk倍率・Δt・PtP比を比較可能。

### ブラ効果の方向・共振周波数依存（@mechamacha0120）
<!-- aliases: @mechamacha0120, mechamacha0120, ブラ効果, 方向依存, 共振周波数, 抑制率, x, y, z, sweep diff -->
- 正規ID: @mechamacha0120 garment direction critique
- 状態: [指摘・検証観点] 軸・周波数依存の抑制効果
- 要点: ブラによる揺れ抑制率は全方向・全周波数で一定ではなく、加振軸(x/y/z)と共振ピークのシフト方向によって効き方が大きく変化し、特定帯域では増幅側に転じる場合もある。
- 注意: 単一の抑制率では表現できない。yure sweep --compare bra --axes x,y,z でΔGain%分布を検証する。

### 映像追跡と物理検証の違い（Silk Motion 議論・@paipiange）
<!-- aliases: silk motion, @paipiange, paipiange, 映像追跡, 襟元追跡, 並進, 回転欠落, 低fps, 遠心力, コリオリ力, オイラー力 -->
- 正規ID: Silk Motion discussion (@paipiange)
- 状態: [指摘・検証観点] 入力観測の限界に関する議論
- 要点: 生成動画の襟元など単一点追跡は並進運動中心・低fpsで角速度ωや角加速度αが欠落しやすく、遠心力・コリオリ力・オイラー力を含まない。完全な3D駆動を用いる物理シミュレーションとは検証前提が異なる。
- 注意: 個別映像に対する未確認の断定は避け、角速度0入力の検知には yure doctor の zero_rotation 警告を用いる。

### スポーツブラ走行の弱点（-38.7% vs FEM）
<!-- aliases: sports, スポブラ, スポーツブラ, 弱点, -38.7%, 38.7, -39%, run_unseen, 400ml, doubtful, 対fem差 -->
- 正規ID: NatuPy validation: 400mL sports run_unseen
- 状態: [一次資料] doubtful・大幅過小評価
- 要点: 400mL sports run_unseenでFEM 30.206mm vs Model 18.515mm = -38.7%(doubtful)。これは抑制率ではなく対FEM差。
- 注意: yure fig --adult --volume 400 --condition sports --motion run_unseen とGROUNDED METRICSで確認する。

### 30fps vs 60fps 縮小（-4〜12%）と未検証テーマ
<!-- aliases: 30fps, 60fps, fps, 縮小, 4〜12%, 未検証, springbone, ベンチマーク, comfyui比較 -->
- 正規ID: NatuPy README fps note & open questions
- 状態: [未検証テーマ] fps低下と横断比較課題
- 要点: README記載の30fps 4〜12%縮小は yure fig --lens fps で検証可能。ComfyUI他モデル比較やNatuPy/NatuRust/SpringBone統一比較は未検証。
- 注意: ベンチマークは同一条件・同一計測定義で検証する。

### 基礎生体力学論文：Scurr et al. (2009) 8の字軌道
<!-- aliases: scurr, 2009, j. appl. biomech., 8の字, figure-of-eight, トレッドミル, 論文, 文献 -->
- 正規ID: Scurr et al. (2009, J. Appl. Biomech.)
- 状態: [一次資料] 基礎生体力学論文
- 要点: トレッドミル走行中の胸部の8の字軌道(figure-of-eight trajectory)を報告。正面軌道など多軸挙動観察の定性的背景となる。
- 注意: 人体計測研究でありFEM蒸留モデルNatuPy/yureの直接校正データではない。

### 基礎生体力学論文：Zhou et al. (2012) 蝶形軌道
<!-- aliases: zhou, 2012, textile res. j., 蝶形, butterfly-like, 多軸連成, 論文, 文献 -->
- 正規ID: Zhou et al. (2012, Textile Res. J.)
- 状態: [一次資料] 基礎生体力学論文
- 要点: 蝶形軌道(butterfly-like trajectory)と鉛直・内外側・前後の多軸連成挙動を報告。単軸振動では捉えきれない立体運動の理解を補う。
- 注意: 定性的参照でありNatuPy/yureの定量検証は対FEMのみ。
