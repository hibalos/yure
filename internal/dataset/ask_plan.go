package dataset

import (
	"fmt"
	"math/rand/v2"
	"strconv"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
)

var (
	planAmps  = []float64{0.5, 1, 5, 10, 12.5, 15, 20, 25, 30, 40, 50}
	planFreqs = []float64{0.5, 1, 1.5, 2, 2.5, 2.7, 3, 3.5, 4, 4.5, 5, 6, 8, 10, 12}
	planAxes  = []labeledTerm{
		{val: "x", label: "横(x)軸"},
		{val: "y", label: "縦(y)軸"},
		{val: "z", label: "前後(z)軸"},
	}
	planAxesBlind = []labeledTerm{
		{val: "x", label: "左右方向x"},
		{val: "y", label: "鉛直方向y"},
		{val: "z", label: "前後方向z"},
	}
)

//nolint:dupl // distinct task query banks (ask_plan vs lab_control) intentionally cover the same 26 cards
var (
	planExplainQueriesMain = []string{
		"NatuPy v0.1.0 アーキテクチャとは？",
		"NatuPyのライセンスと作者ハンドルは？",
		"NatuPyの5自由度と12本ストラップ構成を教えて",
		"AT_RESTの駆動ベクトル定義を教えて",
		"離散9体積の一覧は何ですか？",
		"19点ランドマークの配列構造は？",
		"N3ランドマークとはどこの点？",
		"NatuPyは人体実測で検証されていますか？",
		"点間距離変化と皮膚ひずみは同じ？",
		"NatuPyの計算速度はどれくらい？",
		"なぜ片方向ストラップだと上下非対称になるの？",
		"Linear Twinとは何を置き換えたモデル？",
		"履歴補正項の位置づけを教えてください",
		"ブラ条件で上下非対称が線形側へ寄る理由は？",
		"100%の200Hzの話題ではなく非線形共振とは？",
		"ゲイン圧縮が起きるメカニズムを説明して",
		"振幅依存ピークシフトの意味は？",
		"低次モードがx軸支配的になる特徴を教えて",
		"空間モードPCAの上位3モードが意味することは？",
		"純鉛直加振と横加速度で左右対称性は違う？",
		"FEMとMODELとDOUBTFULの根拠レベルを説明して",
		"4段階の根拠ラベルの違いを解説して",
		"公開前FEM研究の固有振動数2.8Hzとは？",
		"BPM 168と走行歩調162〜180 BPMの関係は？",
		"K_rest固有値分解でf1を求める仕組みを教えて",
		"実走でも2.8Hzの固有振動数は固定ですか？",
		"NeDOとはどんな研究プロジェクト？",
		"github.com/zhojyu/nedoの作者とエンジンは？",
		"UE5で布と軟組織の双方向接触を扱う研究は？",
		"NeDOをNatuPy 52ケースと直接比較できる？",
		"OpenOPPAI（@NyxYujin版）の現在の状態は？",
		"openoppai.comは開発休止中なの？",
		"@NyxYujin版のデモはMIT配布済みですか？",
		"OpenOPPAIの同名衝突とは何ですか？",
		"OpenOPPAI（@NyxYujin）とopenoppai（honsunrise）の違いは？",
		"@GMstudent016の独自FEM実験とは？",
		"@GMstudent016の誤差をNatuPy 52件に合算できる？",
		"evolved-braとは何を目指すプロジェクト？",
		"@Yu_muimiのevolved-braは何のアルゴリズムを使う？",
		"evolved-braのV2・21体比較は人体着用評価済み？",
		"evolved-braで過圧縮を回避する狙いを説明して",
		"NatuRustとNatuPyの違いは何ですか？",
		"takurot/NatuRustの速度と同時実行数は？",
		"@hspeeddigitalのNatuRustにPythonバインディングはある？",
		"NatuRustの約2,500人は統一ベンチマーク結果？",
		"symplect3dとはどんなエンジンですか？",
		"symplect3d v0.4.0はNVIDIA GPUが必要ですか？",
		"皆実つづみ氏のsymplect3dの二層布とギャザー機能は？",
		"symplect3dの<0.000001mmは人体実測の精度？",
		"honsunrise/openoppaiの特徴と移植元は？",
		"Rust/WASMで手ジェスチャー対応のopenoppaiとは？",
		"FORM-SoftBodyのライセンス上の注意点を教えて",
		"yuyexili/FORM-SoftBodyのコードを流用していい？",
		"Unity 6で事前計算FEMと接触を扱う実装は？",
		"ComfyUI-NatuPyは何ができますか？",
		"東氏のComfyUI-NatuPyに定量検証課題はある？",
		"yureとはどんなCLIツールですか？",
		"github.com/hibalos/yureのFEM一致精度は？",
		"yureのCompare3レンズとGBNF連携を説明して",
		"yureで--adultフラグが必須な理由は？",
		"yure doctorコマンドは何をチェックするの？",
		"CUDA RTX 5080の3万人@60fps報告とは？",
		"@PyRIN3のRTX 5080報告の検証条件は公開済み？",
		"RTX 5080とNatuRustを単純比較していい？",
		"@haribote0073のUnity組込事例を教えて",
		"@nexrushvrのVRChat PlotPhysicsとは？",
		"@kumi0708のnatupy-motionの108通り比較とは？",
		"エンジン間で座標系や重力符号が違うときの確認法は？",
		"Tawawa EngineとNatuPyの違いは？",
		"Tawawa Engineは非FEM系エンジンですか？",
		"Tawawa EngineをNatuPy RMSEと直接比較できる？",
		"@towa_aidevのスカート実装の速度報告は？",
		"@gf_t97の髪・腰布応用について教えて",
		"@myriad_gamesのMomoPhysとは何ですか？",
		"スカートやMomoPhysは胸部52件検証と同等ですか？",
		"@_clip_out_のPhysBone再現検証とは？",
		"PhysBoneで底抜けや位相遅れが起きる理由は？",
		"SpringBoneで下死点タイミングを合わせるとどうなる？",
		"@mechamacha0120のブラ効果の方向依存とは？",
		"ブラの揺れ抑制率は全方向・全周波数で一定？",
		"特定帯域でブラが増幅側に転じることはある？",
		"Silk Motion議論（@paipiange）の概要を教えて",
		"Silk MotionはNatuPyの直接出力ですか？",
		"襟元の単一点追跡で欠落する角速度ωとは？",
		"遠心力・コリオリ力・オイラー力を含まない追跡入力の問題は？",
		"yure doctorのzero_rotation警告とは？",
		"スポーツブラ走行の弱点（-38.7%）とは？",
		"400mL sports run_unseenのFEMとModelの値は？",
		"スポブラで揺れが39%減るというのは本当？",
		"-38.7%は抑制率ではなく対FEM差なの？",
		"30fps vs 60fpsで4〜12%縮小する注記とは？",
		"ComfyUI他モデルやSpringBone統一比較は未検証？",
		"30fps縮小の検証に使えるyureコマンドは？",
		"Scurr 2009年の論文で報告された8の字軌道とは？",
		"Scurr et al. (2009)の掲載誌と知見を教えて",
		"Zhou 2012の蝶形軌道について教えてください",
		"Zhou et al. (2012)の多軸連成挙動とは？",
		"Scurr 2009とZhou 2012はNatuPyの直接校正データ？",
		"NatuRustとsymplect3dとhonsunrise/openoppaiを比較して",
		"NeDOとFORM-SoftBodyと@NyxYujin OpenOPPAIを比較して",
		"スカート・髪・腰布・MomoPhysの3事例をまとめて",
		"PlotPhysics・PhysBone・Unity・natupy-motionの違いは？",
		"2.8Hz研究とevolved-braと@mechamacha0120を整理して",
		"未検証テーマ（30fps・-38.7%・SpringBone比較）を教えて",
		"関連実装集の全体像を簡潔に教えて",
		"軟組織物理エコシステムの編集注記の意味は？",
		"NatuPy・NatuRust・yureの役割分担を説明して",
		"FORM-SoftBodyとNatuPyのライセンス差は？",
		"NatuPyとTawawa Engineの系統の違いは？",
		"NeDOとNatuPyのモデルアプローチ差は？",
		"openoppai.comとhonsunrise/openoppaiは公式関係？",
		"@_clip_out_と@mechamacha0120の指摘の違いは？",
		"Scurr 2009のfigure-of-eight trajectoryとは？",
		"Zhou 2012のbutterfly-like trajectoryとは？",
		"NatuPy 3p技術報告が対FEMのみである注意点は？",
		"弦長変化と連続体皮膚ひずみの違いを解説して",
		"evolved-braの21体比較の性質を説明して",
		"スポブラ走行のdoubtful判定の意味を教えて",
		"NatuRustが約200倍速を達成した環境条件は？",
		"symplect3dがCPUのみで4K描画できる強みは？",
		"ComfyUI-NatuPyとyureはどう使い分ける？",
		"RTX 5080の条件未公開とは具体的に何が不明？",
		"natupy-motionはどのエンジンで108通り比較した？",
		"MomoPhysはどの部位への応用ですか？",
		"PhysBoneは片方向ストラップをそのまま再現できる？",
		"ブラ効果のΔGain%分布を議論したのは誰？",
		"@paipiangeが指摘した単一点追跡の限界とは？",
		"NatuPyの離散9体積以外の値が拒否される理由は？",
		"NatuPyの4条件とは何ですか？",
		"yureがPure Go移植で達成したバイナリ特徴は？",
		"yureのRAG知識ベースが26枚カード構成な理由は？",
		"OpenOPPAI関連でMITライセンスの実装はどれ？",
		"ライセンス未記載でコード流用不可なのはどれ？",
		"開発休止中だがMIT配布済みのプロジェクトは？",
		"結果のみ公開で条件未公開のCUDA報告は誰？",
		"UE5ベースの布×軟組織研究はどれ？",
		"VRChatのPlotPhysicsを作ったのは誰？",
		"Unity 6の接触実装を作ったリポジトリ名は？",
		"RustでNatuPyと差<0.000001mmの再現は？",
		"遺伝的アルゴリズムでブラ拘束探索したのは誰？",
		"独自FEM実験の自己評価を公開したのは誰？",
		"公開前FEM研究で168 BPMに言及したのは誰？",
		"NatuPyと同一数式で30人同時デモを持つ実装は？",
		"WebAssemblyブラウザデモのopenoppaiリポジトリは？",
		"NatuPyとyureを人体計測済みと考えていい？",
		"30fpsと60fpsで揺れ幅は全く同じですか？",
		"evolved-braとTawawa Engineの比較を教えて",
		"NatuPyの履歴項は物理法則に基づく項？",
	}
	planExplainQueriesBlind = []string{
		"関連実装集に載っている各プロジェクトの使い分けを教えてください",
		"Scurr 2009とZhou 2012の測定知見を比較して解説してください",
		"なぜyureではFEMと人体計測を混同してはいけないのですか？",
		"DOUBTFUL FEM + MODELという根拠ラベルの意味を教えてください",
		"FORM-SoftBodyとTawawa Engineはどんな立ち位置ですか？",
		"ComfyUI-NatuPyとsymplect3dの違いを説明してもらえますか？",
		"evolved-braが過圧縮を避けるとはどういう意味ですか？",
		"NatuRustの高速化は数式変更によるものですか？",
		"@NyxYujinのOpenOPPAIは今も開発継続中でMIT未公開ですか？",
		"スポーツブラ走行の-38.7%とは揺れ抑制率のことですか？",
		"Silk MotionをNatuPyの直接出力と断定してよいですか？",
		"@PyRIN3のRTX 5080報告の検証条件と単純比較の可否を教えて",
		"NeDOとFORM-SoftBodyの接触アプローチの違いを要約して",
		"@mechamacha0120のブラ方向依存指摘を簡単に解説して",
		"@_clip_out_が指摘するPhysBone硬化トレードオフとは？",
		"@towa_aidev・@gf_t97・@myriad_gamesの応用部位を整理して",
		"@haribote0073・@nexrushvr・@kumi0708の展開事例を要約して",
		"公開前FEMの2.8Hz（168 BPM）が実走で変化する理由を教えて",
		"30fps縮小（4〜12%）と未検証の横断比較テーマを整理して",
		"honsunrise/openoppaiと@NyxYujin版は同じプロジェクトですか？",
		"@GMstudent016の独自FEMデータを52件と合算できますか？",
		"点間距離変化は連続体皮膚ひずみと同じ概念ですか？",
		"NatuPy・NatuRust・SpringBoneの統一比較は完了していますか？",
		"yure doctorのzero_rotation警告が必要な背景を教えてください",
	}
)

func defaultExperimentPlan(action string) ai.ExperimentPlan {
	return ai.ExperimentPlan{
		Action:    action,
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		Axis:      "y",
		AmpMS2:    20,
		FreqHz:    2.7,
	}
}

func formatCompactNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func makePlanRecord(query string, plan ai.ExperimentPlan, category string) (Record, error) {
	if err := plan.Validate(); err != nil {
		return Record{}, fmt.Errorf("invalid experiment plan for %q: %w", query, err)
	}
	out, err := marshalCompactJSON(plan)
	if err != nil {
		return Record{}, err
	}
	return makeRecord(TaskAskPlan, ai.PlannerSystemPrompt, query, out, map[string]any{
		"action":     plan.Action,
		"expected":   plan,
		metaCategory: category,
	}), nil
}

func appendPlanExplain(main, blind []Record) ([]Record, []Record, error) {
	for _, q := range planExplainQueriesMain {
		rec, err := makePlanRecord(q, defaultExperimentPlan("explain"), "explain")
		if err != nil {
			return nil, nil, err
		}
		main = append(main, rec)
	}
	for _, q := range planExplainQueriesBlind {
		rec, err := makePlanRecord(q, defaultExperimentPlan("explain"), "explain")
		if err != nil {
			return nil, nil, err
		}
		blind = append(blind, rec)
	}
	return main, blind, nil
}

func samplePlanFig(rng *rand.Rand, isBlind bool) (string, ai.ExperimentPlan) {
	vols, conds, motions := labVolTrain, labCondTrain, labMotionTrain
	if isBlind {
		vols, conds, motions = labVolBlind, labCondBlind, labMotionBlind
	}
	vt := vols[rng.IntN(len(vols))]
	ct := conds[rng.IntN(len(conds))]
	mt := motions[rng.IntN(len(motions))]
	plan := defaultExperimentPlan("fig")
	plan.VolumeML = vt.val
	plan.Condition = ct.val
	plan.Motion = mt.val

	if isBlind {
		tpls := []string{
			"%sの%s条件で%sを比較描画してください",
			"%s・%sにおける%sのFEMと線形双子の差を確認したいです",
		}
		return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, mt.label), plan
	}
	tpls := []string{
		"%s %sの%sを見せて",
		"%sで%sを着用した%sを比較して",
		"%sの%s・%sで下に沈まない理由を教えて",
		"%s %s %sの図とRMSEを出して",
	}
	return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, mt.label), plan
}

func samplePlanFold(rng *rand.Rand, isBlind bool) (string, ai.ExperimentPlan) {
	vols, conds, axes := labVolTrain, labCondTrain, planAxes
	if isBlind {
		vols, conds, axes = labVolBlind, labCondBlind, planAxesBlind
	}
	vt := vols[rng.IntN(len(vols))]
	ct := conds[rng.IntN(len(conds))]
	ax := axes[rng.IntN(len(axes))]
	amp := planAmps[rng.IntN(len(planAmps))]
	freq := planFreqs[rng.IntN(len(planFreqs))]

	plan := defaultExperimentPlan("fold")
	plan.VolumeML = vt.val
	plan.Condition = ct.val
	plan.Axis = ax.val
	plan.AmpMS2 = amp
	plan.FreqHz = freq

	ampS := formatCompactNum(amp)
	freqS := formatCompactNum(freq)
	if isBlind {
		tpls := []string{
			"%sの%sで%sへ%sm/s²・%sHz加振したときの半周期折り返しを解析して",
			"%s・%sにて%sに振幅%sm/s2、周波数%sHzで上下反転比較をお願い",
		}
		return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, ax.label, ampS, freqS), plan
	}
	tpls := []string{
		"%s %s %s 振幅%sm/s² %sHzの上下反転解析をして",
		"%sの%sで%sの非対称foldを%sm/s²・%sHzで確認",
		"%s %sで%sを%sm/s²・%sHz加振した非対称指数AIは？",
	}
	return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, ax.label, ampS, freqS), plan
}

func samplePlanSweep(rng *rand.Rand, isBlind bool) (string, ai.ExperimentPlan) {
	vols, conds, axes := labVolTrain, labCondTrain, planAxes
	if isBlind {
		vols, conds, axes = labVolBlind, labCondBlind, planAxesBlind
	}
	vt := vols[rng.IntN(len(vols))]
	ct := conds[rng.IntN(len(conds))]
	ax := axes[rng.IntN(len(axes))]
	plan := defaultExperimentPlan("sweep")
	plan.VolumeML = vt.val
	plan.Condition = ct.val
	plan.Axis = ax.val

	if isBlind {
		tpls := []string{
			"%s・%sにおける%s加振の共振マップを掃引してください",
			"%sの%s条件で%sの周波数応答ピークシフトを調べたい",
		}
		return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, ax.label), plan
	}
	tpls := []string{
		"%s %sの%s共振ピークをスイープして",
		"%sで%sの%s周波数掃引マップを出して",
		"%s %s %sの非線形共振を解析して",
	}
	return fmt.Sprintf(tpls[rng.IntN(len(tpls))], vt.label, ct.label, ax.label), plan
}

func appendPlanDefaultVariants(main []Record) ([]Record, error) {
	defaults := []struct {
		q    string
		plan ai.ExperimentPlan
	}{
		{q: "走行の比較図を見せて", plan: defaultExperimentPlan("fig")},
		{q: "上下反転の非対称を確認したい", plan: defaultExperimentPlan("fold")},
		{q: "共振周波数をスイープして", plan: defaultExperimentPlan("sweep")},
		{q: "ブラの走行結果を比較して", plan: func() ai.ExperimentPlan { p := defaultExperimentPlan("fig"); p.Condition = physics.CondBra; return p }()},
		{q: "横方向の共振マップを出して", plan: func() ai.ExperimentPlan { p := defaultExperimentPlan("sweep"); p.Axis = "x"; return p }()},
		{q: "400mLの非対称foldを解析して", plan: func() ai.ExperimentPlan { p := defaultExperimentPlan("fold"); p.VolumeML = 400; return p }()},
		{q: "744mLのビキニでダンスを比較して", plan: func() ai.ExperimentPlan {
			p := defaultExperimentPlan("fig")
			p.VolumeML = 743.54
			p.Condition = physics.CondBikini
			p.Motion = string(physics.MotionDance)
			return p
		}()},
		{q: "860mLのスポブラで未学習走行を見せて", plan: func() ai.ExperimentPlan {
			p := defaultExperimentPlan("fig")
			p.VolumeML = 859.93
			p.Condition = physics.CondSports
			p.Motion = string(physics.MotionRunUnseen)
			return p
		}()},
		{q: "985mLの共振を前後(z)軸で調べて", plan: func() ai.ExperimentPlan {
			p := defaultExperimentPlan("sweep")
			p.VolumeML = 984.55
			p.Axis = "z"
			return p
		}()},
		{q: "635mLのサイン波を見せて", plan: func() ai.ExperimentPlan {
			p := defaultExperimentPlan("fig")
			p.VolumeML = 635.07
			p.Motion = string(physics.MotionSineY)
			return p
		}()},
		{q: "534mLの横揺れ共振を掃引して", plan: func() ai.ExperimentPlan {
			p := defaultExperimentPlan("sweep")
			p.VolumeML = 534.21
			p.Axis = "x"
			return p
		}()},
	}
	for _, d := range defaults {
		rec, err := makePlanRecord(d.q, d.plan, "default_variant")
		if err != nil {
			return nil, err
		}
		main = append(main, rec)
	}
	return main, nil
}

func appendPlanSamples(
	rng *rand.Rand,
	dst []Record,
	count int,
	category string,
	isBlind bool,
	fn func(*rand.Rand, bool) (string, ai.ExperimentPlan),
) ([]Record, error) {
	for range count {
		q, plan := fn(rng, isBlind)
		rec, err := makePlanRecord(q, plan, category)
		if err != nil {
			return nil, err
		}
		dst = append(dst, rec)
	}
	return dst, nil
}

func buildAskPlan(rng *rand.Rand) (main, blind []Record, err error) {
	main = []Record{}
	blind = []Record{}

	main, err = appendPlanDefaultVariants(main)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendPlanExplain(main, blind)
	if err != nil {
		return nil, nil, err
	}

	main, err = appendPlanSamples(rng, main, 290, "fig", false, samplePlanFig)
	if err != nil {
		return nil, nil, err
	}
	main, err = appendPlanSamples(rng, main, 230, "fold", false, samplePlanFold)
	if err != nil {
		return nil, nil, err
	}
	main, err = appendPlanSamples(rng, main, 150, "sweep", false, samplePlanSweep)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 28, "fig", true, samplePlanFig)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 24, "fold", true, samplePlanFold)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 18, "sweep", true, samplePlanSweep)
	if err != nil {
		return nil, nil, err
	}
	return main, blind, nil
}
