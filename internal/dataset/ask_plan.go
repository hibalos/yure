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

var (
	planExplainQueriesMain = []string{
		"NatuPyとNatuRustの違いは何ですか？",
		"Scurr 2009年の論文で報告された8の字軌道とは？",
		"Zhou 2012の蝶形軌道について教えてください",
		"FORM-SoftBodyのライセンス上の注意点を教えて",
		"symplect3dとはどんなエンジンですか？",
		"ComfyUI-NatuPyは何ができますか？",
		"openoppaiとyureの違いを解説して",
		"Evolved Braとは何を目指すプロジェクト？",
		"Tawawa EngineとNatuPyの違いは？",
		"FEMとMODELとDOUBTFULの根拠レベルを説明して",
		"100%の200Hzの話題ではなく非線形共振とは？",
		"なぜ片方向ストラップだと上下非対称になるの？",
		"AT_RESTの駆動ベクトル定義を教えて",
		"離散9体積の一覧は何ですか？",
		"N3ランドマークとはどこの点？",
		"ゲイン圧縮が起きるメカニズムを説明して",
		"振幅依存ピークシフトの意味は？",
		"履歴補正項の位置づけを教えてください",
		"点間距離変化と皮膚ひずみは同じ？",
		"NatuPyは人体実測で検証されていますか？",
		"OpenOPPAIエコシステムの概要を教えて",
		"空間モードPCAの上位3モードが意味することは？",
		"19点ランドマークの配列構造は？",
		"yure doctorコマンドは何をチェックするの？",
	}
	planExplainQueriesBlind = []string{
		"OpenOPPAIに属する各実装の使い分けを教えてください",
		"Scurr 2009とZhou 2012の測定知見を比較して解説してください",
		"なぜyureではFEMと人体計測を混同してはいけないのですか？",
		"DOUBTFUL FEM + MODELという根拠ラベルの意味を教えてください",
		"FORM-SoftBodyとTawawa Engineはどんな立ち位置ですか？",
		"ComfyUI-NatuPyとsymplect3dの違いを説明してもらえますか？",
		"Evolved Braが過圧縮を避けるとはどういう意味ですか？",
		"NatuRustの高速化は数式変更によるものですか？",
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

	main, err = appendPlanSamples(rng, main, 310, "fig", false, samplePlanFig)
	if err != nil {
		return nil, nil, err
	}
	main, err = appendPlanSamples(rng, main, 240, "fold", false, samplePlanFold)
	if err != nil {
		return nil, nil, err
	}
	main, err = appendPlanSamples(rng, main, 150, "sweep", false, samplePlanSweep)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 30, "fig", true, samplePlanFig)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 26, "fold", true, samplePlanFold)
	if err != nil {
		return nil, nil, err
	}
	blind, err = appendPlanSamples(rng, blind, 18, "sweep", true, samplePlanSweep)
	if err != nil {
		return nil, nil, err
	}
	return main, blind, nil
}
