# 軟組織物理・関連実装集 — 移植・実装・応用

> 編集注記: 独立移植・エンジン統合・関連応用を整理したカード群です。性能報告は公開条件の有無を必ず確認してください。

### NatuRust（Rust 高速移植版）
<!-- aliases: naturust, takurot/naturust, @hspeeddigital, hspeeddigital, rust移植, 200倍, 2500人, 3µs, pythonバインディング -->
- 正規ID: takurot/NatuRust (@hspeeddigital)
- 状態: [独立再現] Rust移植・Pythonバインディング提供
- 要点: NatuPyと同一数式をRustへ移植し約200倍速を達成(M2で約3µs/step)。60fps同時実行数は約12人から約2,500人へ拡大し、Pythonバインディングと30人同時デモを備える。
- 注意: 実行人数は計算環境・条件依存の報告値であり、描画コストや他実装との統一ベンチマークではない。

### symplect3d v0.4.0（CPUのみ4K・二層布・NatuPy Rust再現）
<!-- aliases: symplect3d, v0.4.0, @tuzuminami, tuzuminami, 皆実つづみ, 4k, 二層布, ギャザー, nvidia gpu不要, cpuのみ -->
- 正規ID: symplect3d v0.4.0 (@tuzuminami / 皆実つづみ)
- 状態: [独立再現] Rust 3D物理・描画エンジン
- 要点: NatuPyのRust再現(Python版差<0.000001mm)に加え、二層布と服のギャザー変形を3D物理連動。CPUのみで4K描画し、NVIDIA GPU不要で動作する。
- 注意: 高精度一致はNatuPy数式に対する検証値であり、人体実測に対する精度を意味しない。

### openoppai（honsunrise/openoppai・Rust/WASM版）
<!-- aliases: openoppai, honsunrise/openoppai, honsunrise, rust/wasm, wasm, webassembly, ブラウザデモ, 手ジェスチャー -->
- 正規ID: honsunrise/openoppai
- 状態: [独立再現] Rust/WebAssembly ブラウザデモ
- 要点: Rust製2D軟体物理＋手ジェスチャー認識＋NatuPy 3D統合を組み合わせたWebAssemblyブラウザデモ。NyxYujinの2DデモとNatuPyの3Dモデルを移植元として明記する別プロジェクト。
- 注意: @NyxYujin版(openoppai.com・開発休止中)とは作者・構成とも異なる同名の別実装。

### FORM-SoftBody（Unity 6 事前計算FEM＋リアルタイム接触）
<!-- aliases: form-softbody, form softbody, yuyexili/form-softbody, yuyexili, unity 6, 事前計算fem, 接触, 押し込み, 回弾, ライセンス未記載 -->
- 正規ID: yuyexili/FORM-SoftBody
- 状態: [一次資料] Unity 6実装・ライセンス未記載
- 要点: Unity 6向けに事前計算FEM変形とリアルタイム接触・押し込み・回弾表現を組み合わせた実装。自由運動中心のNatuPyと異なり外部接触応答を重視する。
- 注意: リポジトリにライセンス未記載のためコード流用不可。本知識ベースでは概要比較のみに留める。

### ComfyUI-NatuPy（ComfyUI ワークフロー統合ノード群）
<!-- aliases: comfyui-natupy, comfyui, 東氏, ノード, ワークフロー, 生成 -->
- 正規ID: ComfyUI-NatuPy (東氏)
- 状態: [独立再現] 生成パイプライン向けカスタムノード
- 要点: 画像・動画生成ワークフローのComfyUIへNatuPy軟組織物理を組み込むノード群。生成処理内で物理挙動を連携させたい制作用途に向く。
- 注意: 生成映像との定量精度比較(他ComfyUI物理モデルとの統一検証)は未検証テーマとして残る。

### yure（Pure Go 2D TUI 生体力学ワークベンチ）
<!-- aliases: yure, pure go, go cli, tui, アブレーション, ablation, gbnf, llama-server, compare3, 生き字引 -->
- 正規ID: github.com/hibalos/yure (Pure Go CLI)
- 状態: [一次資料] 52件FEM一致(<=0.0011mm)
- 要点: NatuPyをPure Go移植した単一バイナリ。側面・正面格子・軌道の2D TUI、アブレーション、Compare3レンズ、BPM軸スイープ、極小LLM(llama-server+GBNF+RAG)を統合。
- 注意: 対FEM検証モデルで人体実測未比較。成人対象(--adult必須)。

### CUDA RTX 5080（3万人@60fps 報告）
<!-- aliases: cuda, rtx 5080, 5080, 3万人, @pyrin3, pyrin3, 条件未公開, gpu -->
- 正規ID: @PyRIN3 RTX 5080 CUDA report
- 状態: [作者報告・条件未公開] 結果のみ公開
- 要点: RTX 5080 上の CUDA 実装で3万人を60fps駆動したとの報告。GPU並列計算による大規模スケーラビリティの参考事例として言及される。
- 注意: 条件未公開(状態次元・サブステップ・描画有無・転送含む計測範囲が不明)のためNatuRust等との単純比較は不可。

### Unity 検証・PlotPhysics（VRChat）・natupy-motion
<!-- aliases: unity, plotphysics, vrchat, natupy-motion, @haribote0073, haribote0073, @nexrushvr, nexrushvr, @kumi0708, kumi0708, three.js, ue5, 108通り -->
- 正規ID: @haribote0073 / @nexrushvr / @kumi0708
- 状態: [独立再現] エンジン展開事例
- 要点: @haribote0073のUnity組込、@nexrushvrのVRChat PlotPhysics、@kumi0708のnatupy-motion(Three.js/UE5で歩く・走る・跳ぶ108通り比較)。
- 注意: エンジン間で座標系・重力符号・fpsが異なるためyure doctorで確認する。

### Tawawa Engine（非FEM系リアルタイム軟組織エンジン）
<!-- aliases: tawawa, tawawa engine, 非fem, リアルタイム -->
- 正規ID: Tawawa Engine
- 状態: [作者報告] 非FEM系リアルタイム軟組織エンジン
- 要点: FEM蒸留系(NatuPy系統)とは異なる非FEMアプローチでリアルタイム軟組織変形を実現するエンジン。表現速度や対話性を重視した系統として位置づけられる。
- 注意: 数式構成やFEM参照データが異なるため、NatuPy 52ケースのRMSEとは直接比較しない。

### 他部位・衣服への応用（スカート・髪・腰布・MomoPhys）
<!-- aliases: スカート, skirt, 髪, hair, 腰布, momophys, @towa_aidev, towa_aidev, @gf_t97, gf_t97, @myriad_games, myriad_games, お尻, 太もも, 他部位 -->
- 正規ID: @towa_aidev / @gf_t97 / @myriad_games
- 状態: [作者報告] 周辺部位・衣服応用
- 要点: @towa_aidevのスカート(CPU1コア布シム比約20倍速・GPU差なし)、@gf_t97の髪・腰布、@myriad_gamesのお尻・太ももMomoPhysへ縮約物理が応用。
- 注意: 胸部19点FEM検証52件とは対象領域が異なり定量検証範囲は個別確認要。
