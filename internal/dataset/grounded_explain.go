package dataset

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
)

const caveatMain = "なお、本結果は FEM シミュレーションに基づく縮約モデルであり、人体での直接実測ではありません。"

const caveatAlt = "これは FEM シミュレーション結果に対するモデル検証であり、人体実測値ではない点に注意してください。"

const caveatBlind = "本解説は FEM シミュレーションを基準とした縮約モデルの結果であり、人体での直接実測ではないことにご留意ください。"

type tracePairKey struct {
	vol    float64
	cond   string
	motion physics.MotionPreset
}

type figPair struct {
	key tracePairKey
	act *physics.Trace
	tw  *physics.Trace
}

func parallelMap[In, Out any](items []In, fn func(In) (Out, error)) ([]Out, error) {
	out := make([]Out, len(items))
	if len(items) == 0 {
		return out, nil
	}
	errs := make([]error, len(items))
	workers := min(max(runtime.GOMAXPROCS(0), 1), 8)
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, item := range items {
		sem <- struct{}{}
		wg.Add(1)
		go func(idx int, in In) {
			defer wg.Done()
			defer func() { <-sem }()
			val, err := fn(in)
			if err != nil {
				errs[idx] = err
				return
			}
			out[idx] = val
		}(i, item)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func evidenceNote(ev physics.EvidenceLevel) string {
	switch ev {
	case physics.EvidenceFEM:
		return "根拠レベルは FEM で、同梱 FEM 参照データと直接比較された無改造ケースです。"
	case physics.EvidenceDoubtful:
		return "根拠レベルは DOUBTFUL で、元検証データに品質上の懸念が記録されています。"
	case physics.EvidenceDoubtfulModel:
		return "根拠レベルは DOUBTFUL FEM + MODEL で、懸念記録のある FEM 条件に対するアブレーション比較です。"
	case physics.EvidenceInterpolated:
		return "根拠レベルは INTERPOLATED で、隣接する離散 2 体積の係数から線形補間された推定予測です（FEM 未検証）。"
	case physics.EvidenceModel:
		return "根拠レベルは MODEL で、同梱 FEM 比較ペア外の縮約モデル予測です。"
	default:
		return "根拠レベルは MODEL で、同梱 FEM 比較ペア外の縮約モデル予測です。"
	}
}

func groundedMeta(submode string, ev physics.EvidenceLevel, reqNums []string, vol float64, cond string) map[string]any {
	return map[string]any{
		metaSubmode:         submode,
		metaEvidenceLevel:   string(ev),
		metaRequiredNumbers: reqNums,
		metaRequiresCaveat:  true,
		metaVolumeML:        vol,
		metaCondition:       cond,
	}
}

func asymmetrySentence(aiVal, upMM, downMM float64, prefix string) string {
	switch {
	case aiVal > 0.05:
		return fmt.Sprintf("%s上方向（%+.1fmm）が下方向（%+.1fmm）より大きく、非対称指数は AI=%+.3f です。", prefix, upMM, downMM, aiVal)
	case aiVal < -0.05:
		return fmt.Sprintf("%s下方向（%+.1fmm）が上方向（%+.1fmm）より大きく、非対称指数は AI=%+.3f です。", prefix, downMM, upMM, aiVal)
	default:
		return fmt.Sprintf("%s上下の振幅は近く（上 %+.1fmm / 下 %+.1fmm）、非対称指数は AI=%+.3f です。", prefix, upMM, downMM, aiVal)
	}
}

func chooseCaveat(idx int, isBlind bool) string {
	if isBlind {
		return caveatBlind
	}
	if idx%2 == 0 {
		return caveatMain
	}
	return caveatAlt
}

func topStrapNames(tr *physics.Trace, limit int) []string {
	topS, _ := tr.TopActiveStraps(limit)
	names := make([]string, len(topS))
	for i, idx := range topS {
		names[i] = fmt.Sprintf("S%02d", idx+1)
	}
	return names
}

func buildFigAnswer(act, tw *physics.Trace, idx int, isBlind bool) (answer string, reqNums []string) {
	aMax, aMin, _ := act.TipRangeMM()
	tMax, tMin, _ := tw.TipRangeMM()
	aAI := physics.AsymmetryIndex(aMax, aMin)
	tAI := physics.AsymmetryIndex(tMax, tMin)
	aRMSE, hasFEM := act.RMSE19MM()
	tRMSE, _ := tw.RMSE19MM()
	straps := topStrapNames(act, 3)

	s1 := fmt.Sprintf(
		"%smL・%s条件・%sでは、NatuPyの先端N3縦変位は %+.1f〜%+.1fmm（AI=%+.3f）、線形双子は %+.1f〜%+.1fmm（AI=%+.3f）です。",
		physics.FormatVolume(act.VolumeML),
		act.Condition,
		act.Motion,
		aMin,
		aMax,
		aAI,
		tMin,
		tMax,
		tAI,
	)
	reqNums = []string{
		fmt.Sprintf("%+.1f", aMax),
		fmt.Sprintf("%+.1f", aMin),
		fmt.Sprintf("%+.3f", aAI),
	}

	var s2 string
	switch {
	case hasFEM && len(straps) > 0:
		s2 = fmt.Sprintf("19点RMSEはNatuPyが %.2fmm、線形双子が %.2fmm で、主な稼働ストラップは %s です。", aRMSE, tRMSE, strings.Join(straps, ", "))
		reqNums = append(reqNums, fmt.Sprintf("%.2f", aRMSE))
	case hasFEM:
		s2 = fmt.Sprintf("19点RMSEはNatuPyが %.2fmm、線形双子が %.2fmm です。", aRMSE, tRMSE)
		reqNums = append(reqNums, fmt.Sprintf("%.2f", aRMSE))
	case len(straps) > 0:
		s2 = fmt.Sprintf("同梱FEMとの直接比較はなく、主に %s の片方向ストラップが応答に寄与しています。", strings.Join(straps, ", "))
	default:
		s2 = "同梱FEMとの直接比較はありませんが、上下変位の差を線形双子と比較できます。"
	}

	s3 := evidenceNote(act.Evidence) + chooseCaveat(idx, isBlind)
	return s1 + s2 + s3, reqNums
}

func appendFigExplain(rng *rand.Rand, main, blind []Record) ([]Record, []Record, map[tracePairKey]figPair, error) {
	motions := []physics.MotionPreset{
		physics.MotionRunFitted,
		physics.MotionRunUnseen,
		physics.MotionDance,
		physics.MotionSineY,
	}
	keys := make([]tracePairKey, 0, len(physics.VolumesML)*len(physics.Conditions)*len(motions))
	for _, vol := range physics.VolumesML {
		for _, cond := range physics.Conditions {
			for _, motion := range motions {
				keys = append(keys, tracePairKey{vol: vol, cond: cond, motion: motion})
			}
		}
	}

	pairs, err := parallelMap(keys, func(k tracePairKey) (figPair, error) {
		act, err := physics.SimulatePreset(physics.Options{
			VolumeML:  k.vol,
			Condition: k.cond,
			Adult:     true,
		}, k.motion)
		if err != nil {
			return figPair{}, err
		}
		tw, err := physics.SimulatePreset(physics.Options{
			VolumeML:  k.vol,
			Condition: k.cond,
			Adult:     true,
			Parts:     new(physics.LinearTwinParts()),
		}, k.motion)
		if err != nil {
			return figPair{}, err
		}
		return figPair{key: k, act: act, tw: tw}, nil
	})
	if err != nil {
		return nil, nil, nil, err
	}

	mainTpls := []string{
		"%smLの%s条件・%sについて実測数値を解説して",
		"%smL %s %sのNatuPyと線形双子の違いは？",
		"%smL %s条件（%s）の根拠レベルと上下変位を教えて",
	}
	blindTpls := []string{
		"%smL・%s条件における%sの結果を、数値と根拠レベル付きで要約してください",
		"%smLの%sで%sを回したときのN3変位と線形バネ比較を解説してほしい",
	}

	pairMap := make(map[tracePairKey]figPair, len(pairs))
	for idx, p := range pairs {
		pairMap[p.key] = p
		metricsJSON, err := ai.BuildFigMetricsJSON(p.act, p.tw)
		if err != nil {
			return nil, nil, nil, err
		}
		volS := physics.FormatVolume(p.key.vol)

		for k := range 3 {
			q := fmt.Sprintf(mainTpls[k], volS, p.key.cond, string(p.key.motion))
			chunks := ai.RetrieveTopK(q+" ストラップ 非対称", 2)
			userPrompt := ai.FormatAskExplainPrompt(q, metricsJSON, chunks)
			ans, reqNums := buildFigAnswer(p.act, p.tw, idx+k, false)
			main = append(main, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, userPrompt, ans, groundedMeta("fig", p.act.Evidence, reqNums, p.key.vol, p.key.cond)))
		}
		if (idx+rng.IntN(2))%3 == 0 {
			q := fmt.Sprintf(blindTpls[idx%len(blindTpls)], volS, p.key.cond, string(p.key.motion))
			chunks := ai.RetrieveTopK(q+" ストラップ 非対称", 2)
			userPrompt := ai.FormatAskExplainPrompt(q, metricsJSON, chunks)
			ans, reqNums := buildFigAnswer(p.act, p.tw, idx, true)
			blind = append(blind, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, userPrompt, ans, groundedMeta("fig", p.act.Evidence, reqNums, p.key.vol, p.key.cond)))
		}
	}
	return main, blind, pairMap, nil
}

func buildLabSnapshotFromTraces(act, tw *physics.Trace, frameIdx int) ai.LabSnapshot {
	aMax, aMin, _ := act.TipRangeMM()
	aRMSE, hasFEM := act.RMSE19MM()
	tMax, tMin, _ := tw.TipRangeMM()
	tRMSE, _ := tw.RMSE19MM()
	snap := ai.LabSnapshot{
		VolumeML:       act.VolumeML,
		Condition:      act.Condition,
		Motion:         string(act.Motion),
		View:           ai.LabViewProfile,
		Parts:          act.Parts,
		Evidence:       act.Evidence,
		FEMQuality:     act.FEMQuality,
		ValidationRole: act.ValidationRole,
		N3MaxYMM:       aMax,
		N3MinYMM:       aMin,
		AI:             physics.AsymmetryIndex(aMax, aMin),
		LinearMaxYMM:   tMax,
		LinearMinYMM:   tMin,
		LinearAI:       physics.AsymmetryIndex(tMax, tMin),
		RMSEMM:         aRMSE,
		HasFEM:         hasFEM,
		LinearRMSEMM:   tRMSE,
		TopStraps:      topStrapNames(act, 3),
		FrameIndex:     frameIdx,
		TotalFrames:    len(act.Frames),
	}
	if frameIdx >= 0 && frameIdx < len(act.Frames) {
		snap.TimeSec = act.Frames[frameIdx].TimeSec
		snap.CurrentN3YMM = act.Frames[frameIdx].DispMM[physics.TipIndex][1]
	}
	return snap
}

func buildLabAblationAnswer(snap ai.LabSnapshot, idx int, isBlind bool) (answer string, reqNums []string) {
	s1 := fmt.Sprintf(
		"現在の %smL/%s/%s（strap=%s, t=%.3fs）では、先端N3のy変位は %+.1f〜%+.1fmm（AI=%+.3f、現在 %+.1fmm）です。",
		physics.FormatVolume(snap.VolumeML),
		snap.Condition,
		snap.Motion,
		snap.Parts.Strap.String(),
		snap.TimeSec,
		snap.N3MinYMM,
		snap.N3MaxYMM,
		snap.AI,
		snap.CurrentN3YMM,
	)
	reqNums = []string{
		fmt.Sprintf("%+.1f", snap.N3MaxYMM),
		fmt.Sprintf("%+.1f", snap.N3MinYMM),
		fmt.Sprintf("%+.3f", snap.AI),
	}

	var s2 string
	switch {
	case snap.HasFEM && len(snap.TopStraps) > 0:
		s2 = fmt.Sprintf("19点RMSEは %.2fmm（線形双子 %.2fmm）で、上位ストラップは %s です。", snap.RMSEMM, snap.LinearRMSEMM, strings.Join(snap.TopStraps, ", "))
		reqNums = append(reqNums, fmt.Sprintf("%.2f", snap.RMSEMM))
	case snap.HasFEM:
		s2 = fmt.Sprintf("19点RMSEは %.2fmm（線形双子 %.2fmm）で、現在のstrap=%s設定では片方向張力が働きません。", snap.RMSEMM, snap.LinearRMSEMM, snap.Parts.Strap.String())
		reqNums = append(reqNums, fmt.Sprintf("%.2f", snap.RMSEMM))
	case len(snap.TopStraps) > 0:
		s2 = fmt.Sprintf("主な稼働ストラップは %s で、同梱FEMの直接比較はありません。", strings.Join(snap.TopStraps, ", "))
	default:
		s2 = fmt.Sprintf("strap=%s設定のため片方向ストラップ張力はゼロで、同梱FEM比較対象外の予測です。", snap.Parts.Strap.String())
	}

	s3 := evidenceNote(snap.Evidence) + chooseCaveat(idx, isBlind)
	return s1 + s2 + s3, reqNums
}

func appendLabAblationExplain(main, blind []Record, pairMap map[tracePairKey]figPair) ([]Record, []Record, error) {
	cases := []tracePairKey{
		// Verified FEM & doubtful validation anchors.
		{vol: 400, cond: physics.CondNone, motion: physics.MotionRunFitted},
		{vol: 400, cond: physics.CondNone, motion: physics.MotionRunUnseen},
		{vol: 400, cond: physics.CondBra, motion: physics.MotionRunFitted},
		{vol: 400, cond: physics.CondBikini, motion: physics.MotionRunFitted},
		{vol: 400, cond: physics.CondSports, motion: physics.MotionRunFitted},
		{vol: 400, cond: physics.CondSports, motion: physics.MotionRunUnseen},
		{vol: 743.54, cond: physics.CondNone, motion: physics.MotionRunFitted},
		{vol: 743.54, cond: physics.CondNone, motion: physics.MotionRunUnseen},
		{vol: 743.54, cond: physics.CondBra, motion: physics.MotionRunFitted},
		{vol: 743.54, cond: physics.CondBikini, motion: physics.MotionRunFitted},
		{vol: 743.54, cond: physics.CondBikini, motion: physics.MotionRunUnseen},
		{vol: 743.54, cond: physics.CondSports, motion: physics.MotionRunFitted},
		{vol: 743.54, cond: physics.CondSports, motion: physics.MotionRunUnseen},
		// Additional volumes & dance/sine.
		{vol: 100, cond: physics.CondNone, motion: physics.MotionDance},
		{vol: 200, cond: physics.CondBra, motion: physics.MotionDance},
		{vol: 300, cond: physics.CondSports, motion: physics.MotionDance},
		{vol: 534.21, cond: physics.CondBikini, motion: physics.MotionDance},
		{vol: 635.07, cond: physics.CondNone, motion: physics.MotionRunFitted},
		{vol: 859.93, cond: physics.CondBra, motion: physics.MotionRunFitted},
		{vol: 984.55, cond: physics.CondNone, motion: physics.MotionRunFitted},
		{vol: 534.21, cond: physics.CondNone, motion: physics.MotionSineY},
		{vol: 859.93, cond: physics.CondSports, motion: physics.MotionDance},
		{vol: 984.55, cond: physics.CondBikini, motion: physics.MotionDance},
		{vol: 635.07, cond: physics.CondSports, motion: physics.MotionDance},
	}

	offTraces, err := parallelMap(cases, func(tc tracePairKey) (*physics.Trace, error) {
		parts := physics.DefaultParts()
		parts.Strap = physics.StrapOff
		return physics.SimulatePreset(physics.Options{
			VolumeML:  tc.vol,
			Condition: tc.cond,
			Adult:     true,
			Parts:     new(parts),
		}, tc.motion)
	})
	if err != nil {
		return nil, nil, err
	}

	modes := []physics.StrapMode{physics.StrapFull, physics.StrapLinear, physics.StrapOff}
	mainTpls := []string{
		"現在の%s状態（strap=%s）を実測値ベースで解説して",
		"strap=%sのときの上下変位と根拠レベルを教えて",
		"今止めている時刻での%s（strap=%s）の挙動を説明して",
	}
	blindTpls := []string{
		"strap=%sでの現在のフレーム実測と根拠レベルを整理してください",
		"この%sアブレーション状態でRMSEやAIがどう見えるか教えてください",
	}

	idx := 0
	for ci, tc := range cases {
		pair := pairMap[tc]
		modeTraces := [3]*physics.Trace{pair.act, pair.tw, offTraces[ci]}
		for mi, mode := range modes {
			act := modeTraces[mi]
			maxIdx, minIdx, _ := act.TipExtremes()
			frameChoices := []int{maxIdx, minIdx, len(act.Frames) / 2}

			for k, fi := range frameChoices {
				snap := buildLabSnapshotFromTraces(act, pair.tw, fi)
				q := fmt.Sprintf(mainTpls[k%len(mainTpls)], tc.cond, mode.String())
				if k == 1 {
					q = fmt.Sprintf(mainTpls[1], mode.String())
				}
				chunks := ai.RetrieveTopK("ストラップ 非対称 根拠レベル "+tc.cond, 2)
				userPrompt := ai.FormatLabExplainPrompt(q, snap, chunks)
				ans, reqNums := buildLabAblationAnswer(snap, idx, false)
				main = append(main, makeRecord(TaskGroundedExplain, ai.LabExplainSystemPrompt, userPrompt, ans, groundedMeta("lab_ablation", snap.Evidence, reqNums, tc.vol, tc.cond)))
				idx++
			}

			if idx%2 == 0 {
				snap := buildLabSnapshotFromTraces(act, pair.tw, minIdx)
				q := fmt.Sprintf(blindTpls[0], mode.String())
				if (idx/2)%2 == 1 {
					q = fmt.Sprintf(blindTpls[1], tc.cond)
				}
				chunks := ai.RetrieveTopK("ストラップ 非対称 根拠レベル "+tc.cond, 2)
				userPrompt := ai.FormatLabExplainPrompt(q, snap, chunks)
				ans, reqNums := buildLabAblationAnswer(snap, idx, true)
				blind = append(blind, makeRecord(TaskGroundedExplain, ai.LabExplainSystemPrompt, userPrompt, ans, groundedMeta("lab_ablation", snap.Evidence, reqNums, tc.vol, tc.cond)))
			}
		}
	}
	return main, blind, nil
}

func appendFoldExplain(main, blind []Record) ([]Record, []Record, error) {
	type foldCase struct {
		vol  float64
		cond string
		axis string
		amp  float64
		freq float64
	}
	cases := []foldCase{
		{vol: 400, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
		{vol: 400, cond: physics.CondBra, axis: "y", amp: 20, freq: 2.7},
		{vol: 400, cond: physics.CondBikini, axis: "y", amp: 15, freq: 3.0},
		{vol: 400, cond: physics.CondSports, axis: "y", amp: 20, freq: 2.5},
		{vol: 400, cond: physics.CondNone, axis: "x", amp: 10, freq: 2.0},
		{vol: 400, cond: physics.CondNone, axis: "z", amp: 15, freq: 2.7},
		{vol: 743.54, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
		{vol: 743.54, cond: physics.CondBra, axis: "y", amp: 20, freq: 2.7},
		{vol: 743.54, cond: physics.CondNone, axis: "x", amp: 10, freq: 2.0},
		{vol: 743.54, cond: physics.CondNone, axis: "z", amp: 10, freq: 2.5},
		{vol: 100, cond: physics.CondNone, axis: "y", amp: 20, freq: 3.0},
		{vol: 200, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
		{vol: 300, cond: physics.CondBra, axis: "y", amp: 15, freq: 2.5},
		{vol: 534.21, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
		{vol: 635.07, cond: physics.CondBikini, axis: "y", amp: 20, freq: 2.7},
		{vol: 859.93, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
		{vol: 984.55, cond: physics.CondNone, axis: "y", amp: 20, freq: 2.7},
	}

	results, err := parallelMap(cases, func(tc foldCase) (*physics.FoldResult, error) {
		return physics.RunFoldExperiment(tc.vol, tc.cond, true, tc.axis, tc.amp, tc.freq)
	})
	if err != nil {
		return nil, nil, err
	}

	for i, tc := range cases {
		res := results[i]
		metricsJSON, err := ai.BuildFoldMetricsJSON(res)
		if err != nil {
			return nil, nil, err
		}
		volS := physics.FormatVolume(tc.vol)
		s1 := asymmetrySentence(res.AI, res.MaxUpMM, -res.MaxDownMM, fmt.Sprintf("%smL/%s・%s軸(%.1fHz, %.0fm/s²)のfoldでは、", volS, tc.cond, tc.axis, tc.freq, tc.amp))
		s2 := fmt.Sprintf("線形双子は上 %+.1fmm / 下 %+.1fmm（AI=%+.3f）です。", res.LinearUpMM, -res.LinearDown, res.LinearAI)
		reqNums := []string{
			fmt.Sprintf("%+.1f", res.MaxUpMM),
			fmt.Sprintf("%+.1f", -res.MaxDownMM),
			fmt.Sprintf("%+.3f", res.AI),
		}

		qMain := fmt.Sprintf("%smL %s %s軸 %.1fHz %.0fm/s²のfold非対称結果を解説して", volS, tc.cond, tc.axis, tc.freq, tc.amp)
		chunks := ai.RetrieveTopK("ストラップ 非対称 "+qMain, 2)
		ansMain := s1 + s2 + evidenceNote(physics.EvidenceModel) + chooseCaveat(i, false)
		main = append(main, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(qMain, metricsJSON, chunks), ansMain, groundedMeta("fold", physics.EvidenceModel, reqNums, tc.vol, tc.cond)))

		if i%2 == 0 {
			qAlt := fmt.Sprintf("%smL・%s条件（%s軸, %gHz, %gm/s²）の上下反転差は？", volS, tc.cond, tc.axis, tc.freq, tc.amp)
			ansAlt := s1 + s2 + evidenceNote(physics.EvidenceModel) + chooseCaveat(i+1, false)
			main = append(main, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(qAlt, metricsJSON, chunks), ansAlt, groundedMeta("fold", physics.EvidenceModel, reqNums, tc.vol, tc.cond)))
		}
		if i%3 == 0 {
			qBlind := fmt.Sprintf("%smLの%sにて%s軸を%gHz・%gm/s²で加振した半周期対称性を要約してください", volS, tc.cond, tc.axis, tc.freq, tc.amp)
			ansBlind := s1 + s2 + evidenceNote(physics.EvidenceModel) + chooseCaveat(i, true)
			blind = append(blind, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(qBlind, metricsJSON, chunks), ansBlind, groundedMeta("fold", physics.EvidenceModel, reqNums, tc.vol, tc.cond)))
		}
	}
	return main, blind, nil
}

func buildSweepAnswer(sm *physics.SweepMap, idx int, isBlind bool) (answer string, reqNums []string) {
	lowCell := sm.Grid[0][sm.RidgeIdx[0]]
	highIdx := len(sm.Amps) - 1
	highCell := sm.Grid[highIdx][sm.RidgeIdx[highIdx]]
	volS := physics.FormatVolume(sm.VolumeML)

	s1 := fmt.Sprintf(
		"%smL/%s・%s軸の共振スイープでは、最小振幅 %.0fm/s² のピークは %.2fHz（Gain=%.2f, AI=%+.3f）、最大振幅 %.0fm/s² のピークは %.2fHz（Gain=%.2f, AI=%+.3f）です。",
		volS,
		sm.Condition,
		sm.Axis,
		lowCell.AmpMS2,
		lowCell.FreqHz,
		lowCell.Gain,
		lowCell.AI,
		highCell.AmpMS2,
		highCell.FreqHz,
		highCell.Gain,
		highCell.AI,
	)
	var shift string
	switch {
	case highCell.FreqHz > lowCell.FreqHz:
		shift = "大振幅側でピーク周波数が高周波へシフトしています。"
	case highCell.FreqHz < lowCell.FreqHz:
		shift = "大振幅側でピーク周波数が低周波側へ寄っています。"
	default:
		shift = "この周波数グリッドでは最小・最大振幅でピーク周波数は同一です。"
	}
	var gainNote string
	switch {
	case highCell.Gain < lowCell.Gain:
		gainNote = "Gainは低下しており、ゲイン圧縮が確認できます。"
	case highCell.Gain > lowCell.Gain:
		gainNote = "Gainは大振幅側で上昇しています。"
	default:
		gainNote = "Gainはほぼ同水準です。"
	}
	s3 := evidenceNote(physics.EvidenceModel) + chooseCaveat(idx, isBlind)
	reqNums = []string{
		fmt.Sprintf("%.2f", lowCell.FreqHz),
		fmt.Sprintf("%.2f", highCell.FreqHz),
		fmt.Sprintf("%.2f", lowCell.Gain),
		fmt.Sprintf("%.2f", highCell.Gain),
	}
	return s1 + shift + gainNote + s3, reqNums
}

func appendSweepExplain(main, blind []Record) ([]Record, []Record, error) {
	type sweepCase struct {
		vol  float64
		cond string
		axis string
	}
	cases := []sweepCase{
		{vol: 400, cond: physics.CondNone, axis: "y"},
		{vol: 400, cond: physics.CondBra, axis: "y"},
		{vol: 400, cond: physics.CondNone, axis: "x"},
		{vol: 743.54, cond: physics.CondNone, axis: "y"},
		{vol: 743.54, cond: physics.CondBikini, axis: "y"},
		{vol: 743.54, cond: physics.CondSports, axis: "y"},
		{vol: 743.54, cond: physics.CondNone, axis: "z"},
		{vol: 984.55, cond: physics.CondNone, axis: "y"},
	}
	freqs := ai.DefaultSweepFreqs()
	amps := ai.DefaultSweepAmps()

	maps, err := parallelMap(cases, func(tc sweepCase) (*physics.SweepMap, error) {
		return physics.RunSweepMap(tc.vol, tc.cond, true, tc.axis, freqs, amps)
	})
	if err != nil {
		return nil, nil, err
	}

	mainTpls := []string{
		"%smL %s %s軸の共振周波数スイープ結果を解説して",
		"%smL・%s条件（%s軸）の振幅依存ピークシフトとGain変化は？",
		"%smL %sの%s軸スイープにおける最小・最大振幅ピークを比較して",
	}
	for i, tc := range cases {
		sm := maps[i]
		metricsJSON, err := ai.BuildSweepMetricsJSON(sm)
		if err != nil {
			return nil, nil, err
		}
		volS := physics.FormatVolume(tc.vol)
		chunks := ai.RetrieveTopK("共振 周波数 スイープ "+tc.axis, 2)
		for k, tpl := range mainTpls {
			q := fmt.Sprintf(tpl, volS, tc.cond, tc.axis)
			ans, reqNums := buildSweepAnswer(sm, i+k, false)
			main = append(main, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(q, metricsJSON, chunks), ans, groundedMeta("sweep", physics.EvidenceModel, reqNums, tc.vol, tc.cond)))
		}
		if i%2 == 0 {
			qBlind := fmt.Sprintf("%smL %sの%s方向における共振ピーク推移を数値で要約してください", volS, tc.cond, tc.axis)
			ansBlind, reqBlind := buildSweepAnswer(sm, i, true)
			blind = append(blind, makeRecord(TaskGroundedExplain, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(qBlind, metricsJSON, chunks), ansBlind, groundedMeta("sweep", physics.EvidenceModel, reqBlind, tc.vol, tc.cond)))
		}
	}
	return main, blind, nil
}

func buildGroundedExplain(rng *rand.Rand) (main, blind []Record, err error) {
	main = []Record{}
	blind = []Record{}

	var pairMap map[tracePairKey]figPair
	main, blind, pairMap, err = appendFigExplain(rng, main, blind)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendLabAblationExplain(main, blind, pairMap)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendFoldExplain(main, blind)
	if err != nil {
		return nil, nil, err
	}
	return appendSweepExplain(main, blind)
}
