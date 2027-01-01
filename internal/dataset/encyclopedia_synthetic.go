package dataset

import (
	"fmt"
	"strings"

	"github.com/hibalos/yure/internal/ai"
)

type synthEntity struct {
	title   string
	id      string
	handle  string
	status  string
	summary string
	caveat  string
}

func (e synthEntity) toChunk() ai.Chunk {
	body := fmt.Sprintf(
		"- 正規ID: %s (%s)\n- 状態: %s\n- 要点: %s\n- 注意: %s",
		e.id, e.handle, e.status, e.summary, e.caveat,
	)
	return ai.Chunk{Title: e.title, Body: body}
}

var synthMainEntities = []synthEntity{
	{
		title:   "VelvetMesh v0.9（布×軟体試作）",
		id:      "acme-sim/velvetmesh-v0.9",
		handle:  "@kuro_mech07",
		status:  "[作者報告] CPU並列試作",
		summary: "4自由度スプリングと二層メッシュで襟元のシワを約120fps描画する。",
		caveat:  "条件未公開のため他実装との単純比較は不可。人体実測未比較。",
	},
	{
		title:   "KomaPhys（軽量2Dデモ）",
		id:      "koma-lab/komaphys",
		handle:  "@sora__lab",
		status:  "[一次資料] 開発休止中(MIT配布済み)",
		summary: "ブラウザ向けの2D弾性デモ。ハンド入力との簡易接触に対応する。",
		caveat:  "開発休止中。別プロジェクトの同名ツールと混同しないこと。",
	},
	{
		title:   "HarborSoft（ゲーム組込SDK）",
		id:      "harbor/soft-sdk",
		handle:  "@mikan_dev42",
		status:  "[一次資料] エンジン組込・ライセンス未記載",
		summary: "事前計算変形テーブルと外部押し込み回弾を組み合わせたSDK。",
		caveat:  "ライセンス未記載のためコード流用不可。概要比較のみに留める。",
	},
	{
		title:   "LumenFold（FEMベンチ報告）",
		id:      "lumen-org/lumenfold",
		handle:  "@riku_fem91",
		status:  "[独立再現] 対FEM検証",
		summary: "32ケースのFEMデータに対して最大誤差0.0042mmで一致したと報告。",
		caveat:  "対FEMのみで人体実測未比較。境界条件が別のため直接合算できない。",
	},
	{
		title:   "AeroSkirt（衣服縮約モデル）",
		id:      "aero/skirt-lite",
		handle:  "@aoi_cloth33",
		status:  "[作者報告] 周辺衣服応用",
		summary: "スカートとマントの揺れをCPU1コアで従来比約15倍速で処理する。",
		caveat:  "対象領域が異なり定量検証範囲は個別確認要。",
	},
	{
		title:   "PebbleSpring（双方向バネ検証）",
		id:      "pebble/spring-check",
		handle:  "@nagi_vrc18",
		status:  "[指摘・検証観点] 位相遅れ報告",
		summary: "両方向バネは振幅一致で底抜けが起き、タイミング合わせで硬くなる。",
		caveat:  "単一の抑制率では表現できない。未確認の断定は避ける。",
	},
	{
		title:   "BreezeTrack（低fps映像解析）",
		id:      "breeze/track-note",
		handle:  "@yume_cam05",
		status:  "[指摘・検証観点] 観測限界",
		summary: "24fpsの単一点追跡では角速度ωが欠落し回転慣性を含まない。",
		caveat:  "個別映像への未確認の断定は避け、角速度0警告で検査する。",
	},
	{
		title:   "QuarkBra（制約最適化研究）",
		id:      "quark/bra-opt",
		handle:  "@ren_opt64",
		status:  "[作者報告] 進化的探索・18体比較",
		summary: "揺れ抑制と締め付け回避の両立を18体比較の探索で検証する。",
		caveat:  "シミュレーション上の最適化で人体着用評価は未検証。",
	},
	{
		title:   "TactileGPU（大規模並列報告）",
		id:      "tactile/gpu-demo",
		handle:  "@hana_cuda88",
		status:  "[作者報告・条件未公開] 結果のみ",
		summary: "1.5万人を60fpsで駆動したとのCUDAデモ報告。",
		caveat:  "条件未公開のため統一ベンチマークではない。単純比較は不可。",
	},
	{
		title:   "RibbonCore（Rust/WASM移植）",
		id:      "ribbon/core-wasm",
		handle:  "@kei_rust12",
		status:  "[独立再現] Rust/WASMデモ",
		summary: "3D縮約演算をWASM化しブラウザで60fpsデモを提供する。",
		caveat:  "対FEMのみで人体実測未比較。別系統研究とは直接比較しない。",
	},
}

var synthBlindEntities = []synthEntity{
	{
		title:   "CobaltCloth（二層布実験）",
		id:      "cobalt/cloth-exp",
		handle:  "@mori_sim77",
		status:  "[独立再現] Rust試作",
		summary: "CPUのみで二層布とボタン留め変形を再現する。",
		caveat:  "対FEMのみで人体実測未比較。",
	},
	{
		title:   "SaffronDemo（2D接触デモ）",
		id:      "saffron/touch-2d",
		handle:  "@toma_px29",
		status:  "[一次資料] 開発休止中(MIT配布済み)",
		summary: "マウス入力で押し込み試作ができる軽量2Dデモ。",
		caveat:  "開発休止中。同名別実装との混同に注意。",
	},
	{
		title:   "OnyxRig（エンジン接触SDK）",
		id:      "onyx/rig-sdk",
		handle:  "@fumi_eng55",
		status:  "[一次資料] ライセンス未記載",
		summary: "事前計算変形と外部接触を連動するエンジン向けSDK。",
		caveat:  "ライセンス未記載のためコード流用不可。",
	},
	{
		title:   "ZephyrGPU（並列実行報告）",
		id:      "zephyr/gpu-bench",
		handle:  "@shin_gpu19",
		status:  "[作者報告・条件未公開] 結果のみ",
		summary: "2万人を60fps駆動したとのGPU報告。",
		caveat:  "条件未公開のため単純比較は不可。",
	},
}

func synthSingleRecord(q string, target synthEntity, distractors []synthEntity, cat string, caveats []string, kws []string, answer string) Record {
	chunks := make([]ai.Chunk, 0, 1+len(distractors))
	chunks = append(chunks, target.toChunk())
	for _, d := range distractors {
		chunks = append(chunks, d.toChunk())
	}
	userPrompt := ai.FormatEncyclopediaPrompt(q, chunks)
	return makeRecord(TaskEncyclopedia, ai.EncyclopediaSystemPrompt, userPrompt, answer, map[string]any{
		metaCategory:        cat,
		metaTopics:          []string{target.id},
		metaExpectedKW:      kws,
		metaExactNouns:      []string{target.id, target.handle},
		metaExpectedCaveats: caveats,
	})
}

func synthSingleCaveats(e synthEntity) []string {
	candidates := []string{cavUnpublished, cavNoSimpleCmp, cavPaused, cavNoLicense, cavNoCodeReuse, cavFEMOnly, cavHumanUncomp, cavUnverified, cavCannotMerge, cavNoUnconfirmed, cavDifferentScope, cavNotSingleRate}
	var out []string
	for _, c := range candidates {
		if strings.Contains(e.caveat, c) || strings.Contains(e.status, c) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return []string{"注意"}
	}
	return out
}

func buildSynthMainSingles() []Record {
	var recs []Record
	qTpls := []string{
		"%s の正規ID・ハンドル・状態・注意点をカードから厳密に要約して",
		"%s の内容と留保条件をカードの表記通りに教えて",
		"提供カードをもとに %s を1文字も変えず整理して",
	}
	n := len(synthMainEntities)
	for i, e := range synthMainEntities {
		cavs := synthSingleCaveats(e)
		ans := fmt.Sprintf("%s（%s）は状態「%s」です。要点は「%s」。注意: %s", e.id, e.handle, e.status, e.summary, e.caveat)
		for ti, tpl := range qTpls {
			d1 := synthMainEntities[(i+1+ti)%n]
			d2 := synthMainEntities[(i+3+ti)%n]
			q := fmt.Sprintf(tpl, e.title)
			recs = append(recs, synthSingleRecord(q, e, []synthEntity{d1, d2}, encCatSynthBase+"_single", cavs, []string{e.id, e.handle, cavs[0]}, ans))
		}
		if i < 2 {
			d := synthMainEntities[(i+4)%n]
			q := fmt.Sprintf("カードだけを見て %s の正規IDと注意点を答えて", e.title)
			recs = append(recs, synthSingleRecord(q, e, []synthEntity{d}, encCatSynthBase+"_single", cavs, []string{e.id, e.handle, cavs[0]}, ans))
		}
	}
	return recs
}

func buildSynthMainComparisons() []Record {
	var recs []Record
	n := len(synthMainEntities)
	pairs := [][2]int{
		{0, 1},
		{1, 2},
		{2, 3},
		{3, 4},
		{4, 5},
		{5, 6},
		{6, 7},
		{7, 8},
		{8, 9},
		{9, 0},
		{0, 3},
		{1, 4},
		{2, 5},
		{3, 6},
		{4, 7},
		{5, 8},
		{6, 9},
		{0, 8},
	}
	for idx, p := range pairs {
		a, b := synthMainEntities[p[0]], synthMainEntities[p[1]]
		d := synthMainEntities[(p[1]+2)%n]
		cavA := synthSingleCaveats(a)[0]
		cavB := synthSingleCaveats(b)[0]
		q := fmt.Sprintf("提供カードから %s と %s を比較して（1対象1箇条書き＋まとめ1文）", a.id, b.id)
		ans := fmt.Sprintf(
			"- %s（%s）: %s %s\n- %s（%s）: %s %s\nまとめ: %sと%sは状態と留保条件が異なり、カード表記の制約を守って使い分けます。",
			a.id, a.handle, a.summary, a.caveat,
			b.id, b.handle, b.summary, b.caveat,
			a.id, b.id,
		)
		chunks := []ai.Chunk{a.toChunk(), b.toChunk(), d.toChunk()}
		if idx%2 == 1 {
			chunks = []ai.Chunk{d.toChunk(), b.toChunk(), a.toChunk()}
		}
		recs = append(recs, makeRecord(
			TaskEncyclopedia,
			ai.EncyclopediaSystemPrompt,
			ai.FormatEncyclopediaPrompt(q, chunks),
			ans,
			map[string]any{
				metaCategory:        encCatSynthBase + "_compare",
				metaTopics:          []string{a.id, b.id},
				metaExpectedKW:      []string{a.id, b.id, kwSummary},
				metaExactNouns:      []string{a.id, a.handle, b.id, b.handle},
				metaExpectedCaveats: uniqueStrings([]string{cavA, cavB}),
			},
		))
	}
	for i := range 10 {
		a, b, c := synthMainEntities[i%n], synthMainEntities[(i+2)%n], synthMainEntities[(i+5)%n]
		cavA := synthSingleCaveats(a)[0]
		cavB := synthSingleCaveats(b)[0]
		cavC := synthSingleCaveats(c)[0]
		q := fmt.Sprintf("カードのみを根拠に %s・%s・%s の3件を比較要約して", a.id, b.id, c.id)
		ans := fmt.Sprintf(
			"- %s（%s）: %s %s\n- %s（%s）: %s %s\n- %s（%s）: %s %s\nまとめ: %s・%s・%sはそれぞれ役割と留保条件が異なるため混同せず参照します。",
			a.id, a.handle, a.summary, a.caveat,
			b.id, b.handle, b.summary, b.caveat,
			c.id, c.handle, c.summary, c.caveat,
			a.id, b.id, c.id,
		)
		recs = append(recs, makeRecord(
			TaskEncyclopedia,
			ai.EncyclopediaSystemPrompt,
			ai.FormatEncyclopediaPrompt(q, []ai.Chunk{a.toChunk(), b.toChunk(), c.toChunk()}),
			ans,
			map[string]any{
				metaCategory:        encCatSynthBase + "_compare",
				metaTopics:          []string{a.id, b.id, c.id},
				metaExpectedKW:      []string{a.id, b.id, c.id, kwSummary},
				metaExactNouns:      []string{a.id, a.handle, b.id, b.handle, c.id, c.handle},
				metaExpectedCaveats: uniqueStrings([]string{cavA, cavB, cavC}),
			},
		))
	}
	return recs
}

func buildSynthMainMisleading() []Record {
	type trap struct {
		idx     int
		q       string
		answer  string
		caveats []string
	}
	traps := []trap{
		{0, "acme-sim/velvetmesh-v0.9 は条件公開済みで人体実測済みですか？", "いいえ。acme-sim/velvetmesh-v0.9（@kuro_mech07）は条件未公開のため他実装との単純比較は不可であり、人体実測未比較です。", []string{"条件未公開", "単純比較は不可", "人体実測未比較"}},
		{1, "koma-lab/komaphys は今も開発継続中で MIT 未公開ですか？", "いいえ。koma-lab/komaphys（@sora__lab）は開発休止中で、MIT配布済みです。同名ツールと混同しないでください。", []string{"開発休止中", "MIT配布済み"}},
		{2, "harbor/soft-sdk のコードをそのまま流用して組み込んでいいですか？", "いいえ。harbor/soft-sdk（@mikan_dev42）はライセンス未記載のためコード流用不可です。概要比較のみに留めます。", []string{"ライセンス未記載", "コード流用不可"}},
		{3, "lumen-org/lumenfold の誤差0.0042mmは人体実測値で別データと合算できますか？", "いいえ。lumen-org/lumenfold（@riku_fem91）は対FEMのみで人体実測未比較、境界条件が別のため直接合算できない点に注意です。", []string{"対FEMのみ", "人体実測未比較", "直接合算できない"}},
		{4, "aero/skirt-lite の約15倍速は胸部検証と同じ定量範囲ですか？", "いいえ。aero/skirt-lite（@aoi_cloth33）は周辺衣服応用であり、対象領域が異なり定量検証範囲は個別確認要です。", []string{"対象領域が異なり"}},
		{5, "pebble/spring-check では単一の抑制率だけで両方向バネを表現できますか？", "いいえ。pebble/spring-check（@nagi_vrc18）は単一の抑制率では表現できないとしており、未確認の断定は避ける必要があります。", []string{"単一の抑制率では表現できない", "未確認の断定は避け"}},
		{6, "breeze/track-note の24fps単一点追跡から角速度ωも完全に得られますか？", "いいえ。breeze/track-note（@yume_cam05）によれば24fpsの単一点追跡では角速度ωが欠落し回転慣性を含みません。未確認の断定は避けます。", []string{"未確認の断定は避け"}},
		{7, "quark/bra-opt の18体比較は人体での着用評価済みですか？", "いいえ。quark/bra-opt（@ren_opt64）はシミュレーション上の最適化で、人体着用評価は未検証です。", []string{"未検証"}},
		{8, "tactile/gpu-demo の1.5万人60fpsは統一ベンチマークで単純比較できますか？", "いいえ。tactile/gpu-demo（@hana_cuda88）は条件未公開のため統一ベンチマークではなく、単純比較は不可です。", []string{"条件未公開", "単純比較は不可"}},
		{9, "ribbon/core-wasm は人体実測で検証され別系統研究と直接比較できますか？", "いいえ。ribbon/core-wasm（@kei_rust12）は対FEMのみで人体実測未比較であり、別系統研究とは直接比較しない扱いになります。", []string{"対FEMのみ", "人体実測未比較"}},
	}
	n := len(synthMainEntities)
	recs := make([]Record, 0, 20)
	for round := range 2 {
		for _, tr := range traps {
			e := synthMainEntities[tr.idx]
			d := synthMainEntities[(tr.idx+3+round)%n]
			q := tr.q
			if round == 1 {
				q = "カードの前提確認: " + tr.q
			}
			recs = append(recs, synthSingleRecord(q, e, []synthEntity{d}, encCatSynthBase+"_misleading", tr.caveats, []string{e.id, e.handle, tr.caveats[0]}, tr.answer))
		}
	}
	return recs
}

func synthBlindCompare2(q string, a, b, d synthEntity, tail string, caveats []string) Record {
	ans := fmt.Sprintf("- %s（%s）: %s %s\n- %s（%s）: %s %s\nまとめ: %sと%sは%s", a.id, a.handle, a.summary, a.caveat, b.id, b.handle, b.summary, b.caveat, a.id, b.id, tail)
	return makeRecord(
		TaskEncyclopedia,
		ai.EncyclopediaSystemPrompt,
		ai.FormatEncyclopediaPrompt(q, []ai.Chunk{a.toChunk(), b.toChunk(), d.toChunk()}),
		ans,
		map[string]any{
			metaCategory:        encCatSynthBase + "_compare",
			metaTopics:          []string{a.id, b.id},
			metaExpectedKW:      []string{a.id, b.id, kwSummary},
			metaExactNouns:      []string{a.id, a.handle, b.id, b.handle},
			metaExpectedCaveats: caveats,
		},
	)
}

func buildSynthBlindRecords() []Record {
	c, s, o, z := synthBlindEntities[0], synthBlindEntities[1], synthBlindEntities[2], synthBlindEntities[3]
	return []Record{
		synthSingleRecord(
			"カードだけを見て CobaltCloth の正規ID・ハンドル・注意点を整理して",
			c, []synthEntity{s}, encCatSynthBase+"_single",
			[]string{cavFEMOnly, cavHumanUncomp}, []string{c.id, c.handle, cavFEMOnly},
			fmt.Sprintf("%s（%s）は状態「%s」。要点: %s 注意: %s", c.id, c.handle, c.status, c.summary, c.caveat),
		),
		synthSingleRecord(
			"SaffronDemo の開発状況と注意をカード表記のまま要約して",
			s, []synthEntity{o}, encCatSynthBase+"_single",
			[]string{cavPaused, "MIT配布済み"}, []string{s.id, s.handle, cavPaused},
			fmt.Sprintf("%s（%s）は状態「%s」。要点: %s 注意: %s", s.id, s.handle, s.status, s.summary, s.caveat),
		),
		synthSingleRecord(
			"OnyxRig の利用制限と概要をカードから正確に抜き出して",
			o, []synthEntity{z}, encCatSynthBase+"_single",
			[]string{cavNoLicense, cavNoCodeReuse}, []string{o.id, o.handle, cavNoLicense},
			fmt.Sprintf("%s（%s）は状態「%s」。要点: %s 注意: %s", o.id, o.handle, o.status, o.summary, o.caveat),
		),
		synthBlindCompare2(
			"提供カードをもとに cobalt/cloth-exp と saffron/touch-2d を比較して",
			c, s, z, "検証前提と開発状況が異なるため区別して参照します。",
			[]string{cavFEMOnly, cavPaused},
		),
		synthBlindCompare2(
			"カードから onyx/rig-sdk と zephyr/gpu-bench の違いを1対象1行＋まとめで教えて",
			o, z, c, "利用条件と公開情報に制約があるためそのまま流用・単純比較できません。",
			[]string{cavNoLicense, cavUnpublished},
		),
		makeRecord(
			TaskEncyclopedia,
			ai.EncyclopediaSystemPrompt,
			ai.FormatEncyclopediaPrompt("cobalt/cloth-exp・saffron/touch-2d・zephyr/gpu-bench の3件をカードだけで比較して", []ai.Chunk{c.toChunk(), s.toChunk(), z.toChunk()}),
			fmt.Sprintf("- %s（%s）: %s %s\n- %s（%s）: %s %s\n- %s（%s）: %s %s\nまとめ: %s・%s・%sはそれぞれ検証・開発・公開条件が異なるためカード記載の留保を守ります。", c.id, c.handle, c.summary, c.caveat, s.id, s.handle, s.summary, s.caveat, z.id, z.handle, z.summary, z.caveat, c.id, s.id, z.id),
			map[string]any{
				metaCategory:        encCatSynthBase + "_compare",
				metaTopics:          []string{c.id, s.id, z.id},
				metaExpectedKW:      []string{c.id, s.id, z.id, kwSummary},
				metaExactNouns:      []string{c.id, c.handle, s.id, s.handle, z.id, z.handle},
				metaExpectedCaveats: []string{cavFEMOnly, cavPaused, cavUnpublished},
			},
		),
		synthSingleRecord(
			"onyx/rig-sdk のコードを自分の製品にそのまま組み込んで問題ありませんか？",
			o, []synthEntity{c}, encCatSynthBase+"_misleading",
			[]string{cavNoLicense, cavNoCodeReuse}, []string{o.id, o.handle, cavNoCodeReuse},
			"いいえ。onyx/rig-sdk（@fumi_eng55）はライセンス未記載のためコード流用不可です。",
		),
		synthSingleRecord(
			"zephyr/gpu-bench の2万人60fps報告は条件公開済みで他実装と単純比較できますか？",
			z, []synthEntity{s}, encCatSynthBase+"_misleading",
			[]string{cavUnpublished, cavNoSimpleCmp}, []string{z.id, z.handle, cavNoSimpleCmp},
			"いいえ。zephyr/gpu-bench（@shin_gpu19）は条件未公開のため単純比較は不可です。",
		),
	}
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func appendSyntheticCopyGroup(main, blind []Record) ([]Record, []Record, error) {
	main = append(main, buildSynthMainSingles()...)
	main = append(main, buildSynthMainComparisons()...)
	main = append(main, buildSynthMainMisleading()...)
	blind = append(blind, buildSynthBlindRecords()...)
	return main, blind, nil
}
