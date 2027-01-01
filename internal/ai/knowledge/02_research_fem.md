# 軟組織物理・関連実装集 — 別系統研究

> 編集注記: NatuPy とは別系統の FEM・布連携・進化的最適化・オリジナル物理デモを収録したカード群です。

### NeDO（UE5 布×軟組織双方向接触）
<!-- aliases: nedo, zhojyu/nedo, @mengyizhang10, mengyizhang10, ue5, 双方向接触, 布, cloth -->
- 正規ID: github.com/zhojyu/nedo (@MENGYIZHANG10)
- 状態: [一次資料] UE5 ベースの別系統研究
- 要点: Unreal Engine 5 上で衣服と軟組織の双方向接触・連成変形を扱う物理研究。NatuPy の胸郭駆動縮約モデルとは異なり、布×軟組織の相互干渉に焦点を当てる。
- 注意: NatuPy 52ケースのFEM検証やyureの縮約係数とは別系統であり直接の精度比較対象ではない。

### OpenOPPAI（@NyxYujin版・開発休止中）
<!-- aliases: openoppai, openoppai.com, @nyxyujin, nyxyujin, 開発休止中, 休止, ハンドトラッキング, オリジナル -->
- 正規ID: OpenOPPAI / openoppai.com (@NyxYujin)
- 状態: [一次資料] 開発休止中(デモMIT配布)
- 要点: オリジナル物理デモ・ハンドトラッキング接触版を公開。公式サイト(openoppai.com)は開発休止中だがデモのソースコードはMIT条件で配布済み。
- 注意: プロジェクト全体の適用範囲は別途確認要。honsunrise/openoppaiとは別プロジェクト。

### 独自 FEM 実験の自己評価（@GMstudent016）
<!-- aliases: @gmstudent016, gmstudent016, 独自fem, 自己評価, fem実験 -->
- 正規ID: @GMstudent016 independent FEM trial
- 状態: [作者報告] 独立FEM試作と自己評価
- 要点: @GMstudent016 による独自の軟組織FEM実験と、境界条件・物性仮定の妥当性に関する自己評価レポート。NatuPyとは独立したモデル化・検証アプローチの知見を提供する。
- 注意: NatuPy同梱の52ケースFEMデータセットとは別条件の実験であり、変位や誤差数値は直接合算できない。

### evolved-bra（遺伝的アルゴリズムによるブラ拘束探索）
<!-- aliases: evolved-bra, evolved bra, evolved_bra, @yu_muimi, yu_muimi, 遺伝的アルゴリズム, 進化的探索, 過圧縮, 締め付け, v2, 21体 -->
- 正規ID: evolved-bra (@Yu_muimi)
- 状態: [作者報告] 遺伝的アルゴリズム最適化・V2/21体比較あり
- 要点: 遺伝的アルゴリズムを用いて「揺れ抑制」と「過度な締め付け(過圧縮)回避」の両立を図るブラ拘束条件の探索プロジェクト。V2で21体比較まで実施し、拘束配置のトレードオフを検証している。
- 注意: シミュレーション上の拘束条件最適化であり、人体での着用評価・実測快適性とは未検証。
