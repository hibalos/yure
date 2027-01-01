# 軟組織物理・関連実装集 — コア物理

> 編集注記: 本ファイル群は軟組織物理モデル・関連研究・独立実装を整理した編集分類です。NatuPy や yure を特定プロジェクトの公式傘下として扱うものではありません。具体的な変位・Gain・RMSE・非対称指数 AI・共振ピーク数値は常に Go 計算結果 `GROUNDED METRICS` を正とします。

### NatuPy v0.1.0 アーキテクチャ
<!-- aliases: natupy, mino-minomushi/natupy, @ru__ru__ru__ru, ru__ru__ru__ru, 5自由度, 19点, at_rest, 離散9体積, 蒸留, n3, 9.80665, 弦長, 皮膚ひずみ, chord-length -->
- 正規ID: mino-minomushi/NatuPy (MIT, @ru__ru__ru__ru)
- 状態: [一次資料] 基準Python実装・約1 ms/frame
- 要点: FEM蒸留の5自由度＋12本片方向ストラップ＋履歴補正。駆動AT_REST=(0,-9.80665,0,0,0,0,0,0,0)、19点2-5-5-5-2(先端N3)、離散9体積(100〜984.55mL)・4条件(none/bra/bikini/sports)。
- 注意: 3p技術報告は対FEMのみで人体実測未比較。点間距離は弦長変化で皮膚ひずみではない。

### 片方向ストラップと上下非対称性
<!-- aliases: strap, one-sided, 片方向ストラップ, 非対称, asymmetry, linear twin, strap linearized, 線形双子, 線形バネ, 履歴, history, 沈み込み, 弛緩 -->
- 正規ID: NatuPy one-sided smooth-hinge straps
- 状態: [一次資料] 上下非対称の中核機構
- 要点: 下方向は張力と減衰が急増して沈み込みを抑え、上方向は弛緩し大変位を許す。両方向線形置換(STRAP LINEARIZED/Linear Twin)では対称側へ寄りFEM誤差が拡大。ブラ等は線形側へ近づく。
- 注意: 履歴項は寄与が小さい非物理回帰補正。変位やAIはGROUNDED METRICS参照。

### 非線形共振と周波数スイープ
<!-- aliases: resonance, sweep, 非線形共振, 周波数, スイープ, ゲイン圧縮, gain compression, ピークシフト, peak shift, 軸依存, hardening -->
- 正規ID: NatuPy nonlinear resonance & sweep
- 状態: [一次資料] 振幅依存・多軸応答
- 要点: 硬化型片方向ストラップにより単一の線形共振はない。大振幅ほどピークが高周波へシフトし、Gainは低下(ゲイン圧縮)する。低次モードはx軸支配的でy軸主モードは高周波側。
- 注意: 共振ピークやGainは条件・体積・軸依存。GROUNDED METRICSの値を正とする。

### 空間モード・左右対称性・根拠レベル
<!-- aliases: pca, svd, 空間モード, 左右対称, evidence level, 根拠レベル, fem, model, doubtful, doubtful fem + model, interpolated, 補間, 弦長, chord-length, 皮膚ひずみ -->
- 正規ID: NatuPy spatial modes & Evidence Levels
- 状態: [一次資料] 解釈規約・4段階根拠
- 要点: 19点×3軸はPCA上位3モードで大部分を説明でき位相差は小さい。純鉛直加振では左右対称だが横加速度・回旋で差が出る。根拠はFEM/MODEL/DOUBTFUL/DOUBTFUL FEM + MODELの4種。
- 注意: 点間距離は弦長変化で皮膚ひずみではない。対FEM検証で人体実測未比較。
- 補間: yureは隣接離散2体積の線形補間にINTERPOLATED(FEM未検証)を付与。

### 公開前 FEM 研究と BPM 168 (2.8Hz) 固有振動数
<!-- aliases: bpm, 168, 2.8hz, 固有振動数, natural frequency, 歩調, 公開前, @ru__ru__ru__ru, 162, 180, k_rest, ブラ比較, スポブラ比較 -->
- 正規ID: @ru__ru__ru__ru pre-release FEM study
- 状態: [作者報告] 公開前FEM研究
- 要点: るー(@ru__ru__ru__ru)氏の公開前FEM研究でブラ・スポブラを比較。固有振動数約2.8Hz(≒168 BPM)が走行歩調(162〜180 BPM)と重なる。yureはK_rest固有値分解でf₁とBPMを算出。
- 注意: 実走は非線形硬化と減衰でシフトする。具体的数値はyure sweepで確認。
