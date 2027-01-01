# OpenOPPAI & 胸部生体力学 ローカル知識ベース（yure）

> 数値参照の原則：具体的な実測値（変位・Gain・RMSE・非対称指数 AI・共振周波数ピーク）は固定値を暗記せず、常に Go 計算結果の `GROUNDED METRICS` を正とします。

## NatuPy v0.1.0 アーキテクチャ（mino-minomushi/NatuPy, MIT）
NatuPy（るー氏作・MIT License・論文付き）は、有限要素法（FEM / Finite Element Method）シミュレーションで得た軟組織運動を軽量な縮約モデルへ蒸留（distillation）したライブラリです（約 1 ms/frame）。
- コア物理：5 自由度（5-DOF）連成振動子＋12 本の片方向スムーズヒンジストラップ（one-sided smooth-hinge straps）＋小さな履歴回帰補正項（history regression term）。
- 入力（胸郭駆動ベクトル / thorax 9-element drive vector）：胸郭固定座標系（`x` = 左, `y` = 上, `z` = 前）における比力（specific force = 重力加速度 − 線形加速度, m/s²）、角速度（angular velocity, rad/s）、角加速度（angular acceleration, rad/s²）、および任意の腕振り（arm swing, `[-1, 1]`）。
- 静止時の駆動ベクトル：`AT_REST = (0, -9.80665, 0, 0, 0, 0, 0, 0, 0)`。
- 出力：片側 19 点の表面ランドマーク（5 行 2-5-5-5-2 配列：`T1-T2`, `U1-U5`, `M1-M5`, `N1-N5`（`N3` が先端 / tip）, `B2-B3`）の 3 次元変位。
- 離散 9 体積（片側成人モデル, mL）：`100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55`（中間値は拒否）。
- 支持条件（support conditions）：`none`（なし）、`bra`（ブラ）、`bikini`（ビキニ）、`sports`（スポーツブラ）。※走行検証での `sports` 条件は NatuPy v0.1.0 で `doubtful` 扱い（ダンス検証の `sports` は `results.csv` 上 `ok`）。

## 片方向ストラップ（One-Sided Straps）と上下非対称性（Up/Down Asymmetry）
片方向ストラップが張力のみを受け圧縮に抗わない構造が、上下方向の顕著な非対称性を生みます。
- 下方向（downward）へ動く際：特定のストラップが引き伸ばされてヒンジが立ち上がり、復元力と減衰が急増して沈み込みを抑えます。
- 上方向（upward）へ動く際：それらのストラップが弛緩（slack）し、より大きな上方向変位を許します。
- 線形化比較（`STRAP LINEARIZED` / Linear Twin）：片方向ストラップを静止接線勾配の両方向線形バネ・ダンパへ置換すると、上下対称に近づき FEM との差が大幅に広がります。
- 支持具（ブラ等）の影響：一般に振幅を抑え、応答をより線形・対称側へ近づけます。
- 履歴補正項（history term）：未学習走行への寄与は小さく、非物理的な回帰補正項として位置づけられます。
- 具体的な上下変位・非対称指数（AI = `(U - D) / (U + D)`）・19 点 RMSE は、常に `GROUNDED METRICS` の実測値を参照してください。

## 非線形共振と周波数スイープ（Nonlinear Resonance & Frequency Sweep）
12 本の片方向硬化型（hardening）ストラップが存在するため、単一の線形共振周波数は存在しません。
- 振幅依存ピークシフト（amplitude-dependent peak shift）：加振振幅が大きくなるほどストラップが強く張り、実効剛性が高まるため見かけの共振ピーク周波数は高周波側へシフトします。
- ゲイン圧縮（gain compression）：大振幅ほど入力加速度あたりの変位ゲイン（Gain, mm/(m/s²)）は低下傾向を示します。
- 軸依存性（axis dependence）：低次固有モードは横方向（`x` 軸）が支配的で、主要縦モード（`y` 軸）はより高周波側にあるため、加振軸（`x`, `y`, `z`）と振幅の双方を指定して観察する必要があります。
- 具体的な共振ピーク周波数・Gain・AI の数値は条件・体積・軸で変わるため、必ず Go 計算結果 `GROUNDED METRICS` を正としてください。

## 空間モード（Spatial Modes）・多点相関・根拠レベル（Evidence Levels）
- 空間モード（PCA/SVD）：19 点 × 3 軸（57 成分）の変位は上位 3 空間モードで大部分の分散を説明でき、各点間の位相差は小さいため、空間的な違いは主に振幅分布として現れます。
- 左右対称性：純粋な鉛直加振では左右は対称に動きますが、横加速度や胸郭の回旋（yaw/roll）が入ると左右差が生じます。
- 点間距離変化：隣接マーカー間の距離変化は離散点間の弦長変化（chord-length change）であり、連続体皮膚ひずみ（continuum skin strain）の直接測定値ではありません。
- 根拠レベル（Evidence Levels）：
  - `FEM`：同梱 FEM データと直接比較された無改造ケース（例：`400`/`743.54` 走行、`results.csv` で `fem_quality=ok` のダンス条件）。
  - `MODEL`：同梱 FEM 比較ペア外の縮約モデル予測（正弦波スイープ、未収録の体積×条件、右側 `Side="R"`、通常ケースのアブレーション）。
  - `DOUBTFUL`：NatuPy 検証で FEM 品質に懸念が記録されたケース（例：走行 `sports` 条件、`743.54` 未学習走行の `none`/`bikini`）。
  - `DOUBTFUL FEM + MODEL`：元データ自体が `doubtful` なケースに対するアブレーション・改造比較。
- 注意：NatuPy および yure は FEM シミュレーションに対して検証されたモデルであり、人体での直接実測（in-vivo human measurement）とは未比較です。

## OpenOPPAI エコシステム（OSS 実装・ツール群）
OpenOPPAI（"Sway is free, code is free"）は、軟組織物理モデル・実装・検証を共有するオープンソースエコシステムです。
- **NatuPy**（`mino-minomushi/NatuPy`, MIT, るー氏）：FEM 蒸留による 5 自由度振動子＋12 本片方向ストラップ、19 点・離散 9 体積・4 条件・論文付き・約 1 ms/frame の基準 Python 実装。
- **NatuRust**（`takurot/NatuRust`）：NatuPy の Rust 移植版。同数式で約 200 倍速（M2 で約 3 µs/step）、Python バインディングあり、30 人同時デモを提供。
- **FORM-SoftBody**（`yuyexili/FORM-SoftBody`）：Unity 6 向け。事前計算 FEM 変形＋リアルタイム接触・押し込み・回弾に対応（※ライセンス未記載のため概要比較のみ）。
- **openoppai**（`honsunrise/openoppai`）：Rust 製 2D 軟体シミュレーション＋手ジェスチャー認識＋NatuPy 3D 統合、WebAssembly ブラウザデモあり。
- **symplect3d**（皆実つづみ氏）：NVIDIA GPU 不要の Rust 3D 物理・レンダリングエンジン。服のギャザーまで 3D 物理連動。
- **ComfyUI-NatuPy**（東氏）：ComfyUI ワークフローへ NatuPy 物理を組み込むノード群。
- **yure**（本 CLI）：Pure Go 移植。2D TUI 生体力学ワークベンチ＋部品アブレーション＋ローカル極小 LLM 連携（`llama-server` + GBNF + RAG）。
- **Evolved Bra**：過圧縮を避けつつ揺れを抑えるブラ拘束条件の進化的探索プロジェクト。
- **Tawawa Engine**：非 FEM 系のリアルタイム軟組織シミュレーションエンジン。

## 基礎生体力学の学術論文（Biomechanics Literature）
- **Scurr et al. (2009, J. Appl. Biomech.)**：トレッドミル走行中の特徴的な 8 の字軌道（figure-of-eight trajectory）を報告。
- **Zhou et al. (2012, Textile Res. J.)**：蝶形軌道（butterfly-like trajectory）と多軸成分（鉛直・内外側・前後）の連成挙動を報告。
