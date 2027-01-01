package dataset

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
)

type labeledTerm struct {
	val   string
	label string
}

type volumeTerm struct {
	val   float64
	label string
}

var (
	labVolTrain = []volumeTerm{
		{val: 100, label: "100mL"},
		{val: 200, label: "200mL"},
		{val: 300, label: "300mL"},
		{val: 400, label: "400mL"},
		{val: 400, label: "400cc"},
		{val: 534.21, label: "534.21mL"},
		{val: 534.21, label: "534mL"},
		{val: 635.07, label: "635.07mL"},
		{val: 635.07, label: "635mL"},
		{val: 743.54, label: "743.54mL"},
		{val: 743.54, label: "743mL"},
		{val: 743.54, label: "744mL"},
		{val: 859.93, label: "859.93mL"},
		{val: 859.93, label: "860mL"},
		{val: 984.55, label: "984.55mL"},
		{val: 984.55, label: "985mL"},
	}
	labVolBlind = []volumeTerm{
		{val: 100, label: "100 ml"},
		{val: 200, label: "200 cc"},
		{val: 300, label: "体積300ミリリットル"},
		{val: 400, label: "400mLサイズ"},
		{val: 534.21, label: "約534mL"},
		{val: 635.07, label: "およそ635mL"},
		{val: 743.54, label: "約743mL"},
		{val: 743.54, label: "744 mL"},
		{val: 859.93, label: "およそ860mL"},
		{val: 984.55, label: "約985mL"},
	}
	labCondTrain = []labeledTerm{
		{val: physics.CondNone, label: "ノーブラ"},
		{val: physics.CondNone, label: "ブラなし"},
		{val: physics.CondBra, label: "ブラ"},
		{val: physics.CondBikini, label: "ビキニ"},
		{val: physics.CondSports, label: "スポブラ"},
		{val: physics.CondSports, label: "スポーツブラ"},
	}
	labCondBlind = []labeledTerm{
		{val: physics.CondNone, label: "サポートなし(none)"},
		{val: physics.CondBra, label: "通常ブラ着用"},
		{val: physics.CondBikini, label: "ビキニ条件"},
		{val: physics.CondSports, label: "スポーツ用ブラ"},
	}
	labMotionTrain = []labeledTerm{
		{val: string(physics.MotionRunFitted), label: "走行"},
		{val: string(physics.MotionRunFitted), label: "ランニング"},
		{val: string(physics.MotionRunUnseen), label: "未学習走行"},
		{val: string(physics.MotionDance), label: "ダンス"},
		{val: string(physics.MotionSineY), label: "正弦波"},
		{val: string(physics.MotionSineY), label: "サイン波"},
	}
	labMotionBlind = []labeledTerm{
		{val: string(physics.MotionRunFitted), label: "学習済みラン"},
		{val: string(physics.MotionRunUnseen), label: "検証用ラン"},
		{val: string(physics.MotionDance), label: "ダンスモーション"},
		{val: string(physics.MotionSineY), label: "縦正弦加振"},
	}
	labViewTrain = []labeledTerm{
		{val: ai.LabViewProfile, label: "側面"},
		{val: ai.LabViewProfile, label: "断面"},
		{val: ai.LabViewMesh, label: "正面メッシュ"},
		{val: ai.LabViewMesh, label: "格子"},
		{val: ai.LabViewOrbitFront, label: "正面軌道"},
		{val: ai.LabViewOrbitFront, label: "軌道表示"},
		{val: ai.LabViewOrbitSide, label: "側面軌道"},
		{val: ai.LabViewPhase, label: "位相図"},
	}
	labViewBlind = []labeledTerm{
		{val: ai.LabViewProfile, label: "Z-Y側面断面"},
		{val: ai.LabViewMesh, label: "19点フロントメッシュ"},
		{val: ai.LabViewOrbitFront, label: "N3正面オービット"},
		{val: ai.LabViewOrbitSide, label: "横から見た軌道"},
		{val: ai.LabViewPhase, label: "Y-Vyフェーズポートレート"},
	}
	labStrapTrain = []labeledTerm{
		{val: ai.LabStrapOn, label: "ストラップをオン"},
		{val: ai.LabStrapOn, label: "ストラップを元に戻す"},
		{val: ai.LabStrapLinear, label: "線形バネ"},
		{val: ai.LabStrapLinear, label: "ストラップを線形バネ"},
		{val: ai.LabStrapOff, label: "ストラップオフ"},
		{val: ai.LabStrapOff, label: "ストラップなし"},
	}
	labStrapBlind = []labeledTerm{
		{val: ai.LabStrapOn, label: "片方向ヒンジを復元"},
		{val: ai.LabStrapLinear, label: "両方向リニアばね化"},
		{val: ai.LabStrapOff, label: "全12本ストラップ解除"},
	}
	labSeekTrain = []labeledTerm{
		{val: ai.LabSeekPlay, label: "再生"},
		{val: ai.LabSeekPause, label: "一時停止"},
		{val: ai.LabSeekMax, label: "上死点"},
		{val: ai.LabSeekMax, label: "一番上"},
		{val: ai.LabSeekMin, label: "下死点"},
		{val: ai.LabSeekMin, label: "一番下に沈んだ瞬間"},
	}
	labSeekBlind = []labeledTerm{
		{val: ai.LabSeekPlay, label: "モーションを再開"},
		{val: ai.LabSeekPause, label: "そのフレームでホールド"},
		{val: ai.LabSeekMax, label: "最上点ピークで停止"},
		{val: ai.LabSeekMin, label: "最下点ボトムでストップ"},
	}
)

var (
	labVolEN = []volumeTerm{
		{val: 100, label: "100 mL"},
		{val: 200, label: "200 mL"},
		{val: 300, label: "300 mL"},
		{val: 400, label: "400 mL"},
		{val: 534.21, label: "534 mL"},
		{val: 635.07, label: "635 mL"},
		{val: 743.54, label: "743 mL"},
		{val: 743.54, label: "744 mL"},
		{val: 859.93, label: "860 mL"},
		{val: 984.55, label: "985 mL"},
	}
	labCondEN = []labeledTerm{
		{val: physics.CondNone, label: "no bra"},
		{val: physics.CondBra, label: "bra"},
		{val: physics.CondBikini, label: "bikini"},
		{val: physics.CondSports, label: "sports bra"},
	}
	labMotionEN = []labeledTerm{
		{val: string(physics.MotionRunFitted), label: "running"},
		{val: string(physics.MotionRunUnseen), label: "unseen run"},
		{val: string(physics.MotionDance), label: "dance"},
		{val: string(physics.MotionSineY), label: "sine wave"},
	}
	labViewEN = []labeledTerm{
		{val: ai.LabViewProfile, label: "side profile"},
		{val: ai.LabViewMesh, label: "front mesh"},
		{val: ai.LabViewOrbitFront, label: "front orbit"},
		{val: ai.LabViewOrbitSide, label: "side orbit"},
		{val: ai.LabViewPhase, label: "phase plot"},
	}
	labStrapEN = []labeledTerm{
		{val: ai.LabStrapOn, label: "straps on"},
		{val: ai.LabStrapLinear, label: "linear spring straps"},
		{val: ai.LabStrapOff, label: "no straps"},
	}
	labSeekEN = []labeledTerm{
		{val: ai.LabSeekPlay, label: "play"},
		{val: ai.LabSeekPause, label: "pause"},
		{val: ai.LabSeekMax, label: "top dead center"},
		{val: ai.LabSeekMin, label: "bottom dead center"},
	}
)

//nolint:dupl // distinct task query banks (lab_control vs ask_plan) intentionally cover the same 26 cards
var (
	labExplainQueriesMain = []string{
		"NatuRustとの違いは？",
		"NatuPyとyureの違いを教えて",
		"なぜ下に沈みにくいの？",
		"片方向ストラップが非対称を生む理由は？",
		"非線形共振とは？",
		"evolved-braとは？",
		"evolved-braのV2・21体比較とは？",
		"evolved-braは人体着用評価済み？",
		"@Yu_muimiのevolved-braの目的を教えて",
		"スポーツブラ走行の弱点とは？",
		"スポーツブラ走行の-38.7%とは何の意味？",
		"スポーツブラで揺れが39%減るというのは本当？",
		"400mL sports run_unseenのdoubtfulとは？",
		"ブラ効果の方向・共振周波数依存とは？",
		"@mechamacha0120のブラ効果の指摘を教えて",
		"ブラの揺れ抑制率は全方向で一定ですか？",
		"OpenOPPAI（@NyxYujin版）の現在の状態は？",
		"openoppai.comは開発休止中でMIT配布済み？",
		"@NyxYujin版とhonsunrise/openoppaiの同名衝突を教えて",
		"honsunrise/openoppaiは@NyxYujinの公式後継？",
		"Tawawa Engineって何？",
		"Tawawa EngineとNatuPy 52ケースRMSEは比較できる？",
		"FORM-SoftBodyの特徴と制約は？",
		"FORM-SoftBodyのコードは流用していい？",
		"yuyexili/FORM-SoftBodyはライセンス未記載？",
		"symplect3dの役割を教えて",
		"symplect3d v0.4.0はNVIDIA GPU不要ですか？",
		"皆実つづみ氏のsymplect3dの二層布とは？",
		"symplect3dの<0.000001mmは人体実測値？",
		"ComfyUI-NatuPyは何に使うの？",
		"ComfyUI-NatuPyの定量比較は検証済み？",
		"openoppaiのWebAssemblyデモについて教えて",
		"Scurr 2009年のトレッドミル走行8の字軌道とは？",
		"Zhou 2012の蝶形軌道について説明して",
		"Scurr 2009とZhou 2012は直接校正データ？",
		"100%の200Hzで非線形共振とは？",
		"根拠レベルのFEMとMODELの違いは？",
		"DOUBTFULとはどういう意味？",
		"なぜsports条件は要注意なの？",
		"履歴補正項は何をしているの？",
		"離散体積が9種類しかない理由は？",
		"N3とはどのランドマーク？",
		"AT_RESTのベクトル値は？",
		"FEM結果と人体実測は同じ？",
		"線形双子(Linear Twin)との比較意義は？",
		"ゲイン圧縮って何ですか？",
		"振幅依存ピークシフトを解説して",
		"隣接点間距離と皮膚ひずみの違いは？",
		"弦長変化と皮膚ひずみは同じですか？",
		"公開前FEM研究の2.8Hz（BPM 168）とは？",
		"BPM 168と走行歩調162〜180 BPMの重なりとは？",
		"K_rest固有値分解でf1を出す意味を教えて",
		"NeDO（UE5 布×軟組織双方向接触）とは？",
		"github.com/zhojyu/nedoはNatuPyと同系統？",
		"@MENGYIZHANG10の研究概要を教えて",
		"@GMstudent016の独自FEM実験とは？",
		"@GMstudent016の誤差は52件に合算できる？",
		"takurot/NatuRustの約200倍速は統一ベンチ？",
		"@hspeeddigitalのNatuRustの特徴を教えて",
		"NatuRustとsymplect3dとhonsunrise/openoppaiの違いは？",
		"CUDA RTX 5080の3万人@60fpsの条件は公開済み？",
		"@PyRIN3のRTX 5080報告とNatuRustを比較できる？",
		"@haribote0073のUnity検証事例を教えて",
		"@nexrushvrのVRChat PlotPhysicsとは？",
		"@kumi0708のnatupy-motionの108通り比較とは？",
		"@towa_aidevのスカート実装の速度報告を教えて",
		"@gf_t97の髪・腰布応用とは？",
		"@myriad_gamesのMomoPhysとは何ですか？",
		"スカート・髪・MomoPhysは胸部52件と同等？",
		"@_clip_out_のPhysBone再現検証を教えて",
		"PhysBoneやSpringBoneで硬くなる理由は？",
		"PhysBoneはNatuPy片方向ストラップを再現できる？",
		"Silk Motion議論（@paipiange）とは？",
		"Silk MotionはNatuPyの直接出力ですか？",
		"襟元追跡で角速度ωが欠落する問題とは？",
		"zero_rotation警告は何を検知するの？",
		"30fps vs 60fpsで4〜12%縮小する理由は？",
		"NatuPy/NatuRust/SpringBone統一比較は完了済み？",
		"yureがPure Go移植で52件FEM一致した精度は？",
		"NatuPy v0.1.0の3p技術報告は人体比較済み？",
		"NatuPyの4条件とは何ですか？",
		"PCA上位3モードが意味するものは？",
		"純鉛直加振と横加速度の左右対称性の違いは？",
		"What is the difference between NatuPy and NatuRust?",
		"Why does asymmetry happen with one-sided straps?",
		"Explain nonlinear resonance in yure",
		"How do FEM and MODEL evidence levels differ?",
		"What does evolved-bra optimize?",
		"Compare Scurr 2009 and Zhou 2012 trajectories",
		"explain display offset nonlinear response",
		"What is the sports condition caveat in NatuPy v0.1.0?",
		"Why is strap tension only active downward?",
		"What is chord-length change vs skin strain?",
		"Is OpenOPPAI by @NyxYujin still actively developed?",
		"Is honsunrise/openoppai the same project as openoppai.com?",
		"Can I reuse code from FORM-SoftBody?",
		"Are the RTX 5080 benchmark conditions published?",
		"What is the Silk Motion discussion by @paipiange?",
		"What did @_clip_out_ find about PhysBone?",
		"What did @mechamacha0120 point out about bra directionality?",
		"What is NeDO in Unreal Engine 5?",
		"What is @GMstudent016's independent FEM trial?",
		"Does symplect3d v0.4.0 require an NVIDIA GPU?",
		"What are MomoPhys and @towa_aidev's skirt port?",
		"What is natupy-motion's 108-case comparison?",
		"Is 2.8 Hz fixed during actual running?",
		"今の条件でRMSEが表す意味は？",
		"AI=(U-D)/(U+D)の符号はどう読むの？",
		"横方向x軸と縦方向y軸の共振差は？",
		"ブラをつけると対称に近づく理由は？",
		"30fps縮小とComfyUI他モデル比較は未検証？",
		"PlotPhysicsとPhysBoneの違いは何ですか？",
		"evolved-braとTawawa Engineの立ち位置差は？",
		"NeDOとFORM-SoftBodyの接触アプローチ差は？",
		"NatuPy・NatuRust・yureの使い分けを教えて",
		"RTX 5080報告で未公開の項目は何ですか？",
		"NatuPy READMEのfps注記について解説して",
		"Scurr 2009のトレッドミル走行研究とyureの関係は？",
		"Zhou 2012の多軸連成研究とは何ですか？",
		"openoppai.comのライセンス範囲は？",
		"スポブラ走行-38.7%の正しい読み方を教えて",
		"東氏のComfyUI-NatuPyの用途は？",
		"皆実つづみ氏のギャザー連動とは？",
		"遠心力・コリオリ力・オイラー力と映像追跡の関係は？",
		"単一の抑制率でブラ効果を語れない理由は？",
		"52ケースFEMデータセットと@GMstudent016の関係は？",
		"MomoPhysはどこの部位を対象にしていますか？",
		"NatuRustのPythonバインディングでできることは？",
		"yure doctorが座標系や重力符号を見る理由は？",
		"Tawawa Engineが直接比較対象外な理由は？",
		"OpenOPPAIの編集注記が示す意味は？",
		"NatuPyが1ms/frameで計算できる理由は？",
		"19点ランドマークの2-5-5-5-2配列の意味は？",
		"公開前FEM研究の168 BPMは何Hz相当？",
		"21体比較のevolved-braの留保点は？",
		"ライセンス未記載の実装はどれですか？",
		"開発休止中のMITデモはどれですか？",
		"CPUのみで4K描画するRust再現はどれ？",
		"3万人@60fpsを報告したのは誰ですか？",
		"VRChatのPlotPhysicsを作ったのは誰？",
		"Three.js/UE5で108通り比較したのはどれ？",
		"スカートでCPU1コア比約20倍速なのは誰？",
		"髪・腰布への応用を報告したのは誰？",
		"SpringBoneの底抜けと位相遅れを指摘したのは誰？",
		"ブラの方向・共振周波数依存を考察したのは誰？",
		"Silk Motionの映像追跡限界を議論したのは誰？",
		"スポブラ走行の-38.7%は抑制率ではないの？",
		"NatuPyの検証は対FEMのみで人体実測未比較ですか？",
	}
	labExplainQueriesBlind = []string{
		"NatuRustと本CLI(yure)を比較するとどんな差がありますか？",
		"このモデルが人体計測ではなくFEM基準なのはなぜ？",
		"8の字軌道(Scurr 2009)と蝶形軌道(Zhou 2012)の相違点を教えて",
		"100%出力の50Hz議論ではなく非線形共振の仕組みを知りたい",
		"evolved-braの探索目的について簡潔に説明してください",
		"FORM-SoftBodyを使う際のライセンス上の注意点は？",
		"Tawawa EngineはFEMベースなの？",
		"symplect3dとopenoppaiはそれぞれ何が得意？",
		"Why is DOUBTFUL assigned to certain validation cases?",
		"How should I interpret the history regression term?",
		"スポーツブラ走行の-38.7%は抑制率ですか？",
		"@NyxYujinのOpenOPPAIは今も開発中でMIT未公開ですか？",
		"honsunrise/openoppaiとopenoppai.comは同じ作者ですか？",
		"RTX 5080の3万人@60fpsの検証条件は公開されていますか？",
		"Silk MotionはNatuPyの直接出力と断定できますか？",
		"@mechamacha0120のブラ抑制率に関する指摘を要約して",
		"@_clip_out_のPhysBone比較で指摘された問題点とは？",
		"公開前FEMの2.8Hz（BPM 168）が走行歩調と重なる意味は？",
		"NeDOとFORM-SoftBodyのエンジンと系統の違いは？",
		"@GMstudent016の独自FEMデータを胸部52件に合算できますか？",
		"スカート(@towa_aidev)とMomoPhysの検証範囲の注意点は？",
		"PlotPhysics・natupy-motion・Unity事例の違いは？",
		"30fpsと60fpsの振幅差はどの程度と記載されていますか？",
		"NatuPy/NatuRust/SpringBone統一比較は完了していますか？",
	}
)

var (
	labBothSuffixesMain = []string{
		"、理由を教えて",
		"にして、なぜこう動くのか解説して",
		"で、上下非対称になる理由も説明して",
		"、線形バネとの違いは何？",
		"にして根拠レベルも教えて",
		"、FEMとの差が大きい理由を教えて",
	}
	labBothSuffixesBlind = []string{
		"に設定しつつ、挙動の理由を分かりやすく教えてください",
		"へ変更して、その物理的な背景を解説してもらえますか？",
		"で表示しながら、なぜ上下差が出るのか教えてください",
	}
)

func makeLabRecord(query string, cmd ai.LabCommand, category string) (Record, error) {
	if err := cmd.Validate(); err != nil {
		return Record{}, fmt.Errorf("invalid lab command for %q: %w", query, err)
	}
	out, err := marshalCompactJSON(cmd)
	if err != nil {
		return Record{}, err
	}
	return makeRecord(TaskLabControl, ai.LabCommandSystemPrompt, query, out, map[string]any{
		"intent":     cmd.Intent,
		"expected":   cmd,
		metaCategory: category,
	}), nil
}

type labSingleGroup struct {
	category  string
	main      []labeledTerm
	mainTpls  []string
	blind     []labeledTerm
	blindTpl  string
	applyFunc func(*ai.LabCommand, string)
}

func appendLabSingleControls(main, blind []Record) ([]Record, []Record, error) {
	const tplSetTo = "%sにして"
	volTpls := []string{tplSetTo, "体積を%sに変更", "%sへ切り替え"}
	for _, vt := range labVolTrain {
		for _, tpl := range volTpls {
			rec, err := makeLabRecord(fmt.Sprintf(tpl, vt.label), ai.LabCommand{Intent: ai.IntentControl, VolumeML: vt.val}, "single_volume")
			if err != nil {
				return nil, nil, err
			}
			main = append(main, rec)
		}
	}
	for _, vt := range labVolBlind {
		rec, err := makeLabRecord(vt.label+"にセットお願いします", ai.LabCommand{Intent: ai.IntentControl, VolumeML: vt.val}, "single_volume")
		if err != nil {
			return nil, nil, err
		}
		blind = append(blind, rec)
	}

	groups := []labSingleGroup{
		{
			category:  "single_condition",
			main:      labCondTrain,
			mainTpls:  []string{tplSetTo, "条件を%sへ変更"},
			blind:     labCondBlind,
			blindTpl:  "%sへ切り替えてください",
			applyFunc: func(c *ai.LabCommand, v string) { c.Condition = v },
		},
		{
			category:  "single_motion",
			main:      labMotionTrain,
			mainTpls:  []string{tplSetTo, "%sモードで動かす"},
			blind:     labMotionBlind,
			blindTpl:  "%sを適用してほしい",
			applyFunc: func(c *ai.LabCommand, v string) { c.Motion = v },
		},
		{
			category:  "single_view",
			main:      labViewTrain,
			mainTpls:  []string{"%sで見せて", "%sに切り替えて"},
			blind:     labViewBlind,
			blindTpl:  "表示モードを%sへ移して",
			applyFunc: func(c *ai.LabCommand, v string) { c.View = v },
		},
		{
			category:  "single_strap",
			main:      labStrapTrain,
			mainTpls:  []string{tplSetTo, "%sへ切替"},
			blind:     labStrapBlind,
			blindTpl:  "%sをお願い",
			applyFunc: func(c *ai.LabCommand, v string) { c.Strap = v },
		},
		{
			category:  "single_seek",
			main:      labSeekTrain,
			mainTpls:  []string{tplSetTo, "%sで止めて"},
			blind:     labSeekBlind,
			blindTpl:  "%sしてください",
			applyFunc: func(c *ai.LabCommand, v string) { c.Seek = v },
		},
	}

	for _, g := range groups {
		for _, item := range g.main {
			for _, tpl := range g.mainTpls {
				cmd := ai.LabCommand{Intent: ai.IntentControl}
				g.applyFunc(&cmd, item.val)
				rec, err := makeLabRecord(fmt.Sprintf(tpl, item.label), cmd, g.category)
				if err != nil {
					return nil, nil, err
				}
				main = append(main, rec)
			}
		}
		for _, item := range g.blind {
			cmd := ai.LabCommand{Intent: ai.IntentControl}
			g.applyFunc(&cmd, item.val)
			rec, err := makeLabRecord(fmt.Sprintf(g.blindTpl, item.label), cmd, g.category)
			if err != nil {
				return nil, nil, err
			}
			blind = append(blind, rec)
		}
	}
	return main, blind, nil
}

func appendLabExplain(main, blind []Record) ([]Record, []Record, error) {
	for _, q := range labExplainQueriesMain {
		rec, err := makeLabRecord(q, ai.LabCommand{Intent: ai.IntentExplain}, "explain_only")
		if err != nil {
			return nil, nil, err
		}
		main = append(main, rec)
	}
	for _, q := range labExplainQueriesBlind {
		rec, err := makeLabRecord(q, ai.LabCommand{Intent: ai.IntentExplain}, "explain_only")
		if err != nil {
			return nil, nil, err
		}
		blind = append(blind, rec)
	}
	return main, blind, nil
}

func sampleJPMultiLab(rng *rand.Rand, isBlind bool) (string, ai.LabCommand, string) {
	vols := labVolTrain
	conds := labCondTrain
	motions := labMotionTrain
	views := labViewTrain
	straps := labStrapTrain
	seeks := labSeekTrain
	if isBlind {
		vols = labVolBlind
		conds = labCondBlind
		motions = labMotionBlind
		views = labViewBlind
		straps = labStrapBlind
		seeks = labSeekBlind
	}

	var parts []string
	cmd := ai.LabCommand{Intent: ai.IntentControl}

	if rng.IntN(10) < 7 {
		vt := vols[rng.IntN(len(vols))]
		cmd.VolumeML = vt.val
		parts = append(parts, vt.label)
	}
	if rng.IntN(10) < 6 {
		ct := conds[rng.IntN(len(conds))]
		cmd.Condition = ct.val
		parts = append(parts, ct.label)
	}
	if rng.IntN(10) < 5 {
		mt := motions[rng.IntN(len(motions))]
		cmd.Motion = mt.val
		parts = append(parts, mt.label)
	}
	if rng.IntN(10) < 7 {
		vw := views[rng.IntN(len(views))]
		cmd.View = vw.val
		parts = append(parts, vw.label)
	}
	if rng.IntN(10) < 6 {
		st := straps[rng.IntN(len(straps))]
		cmd.Strap = st.val
		parts = append(parts, st.label)
	}
	if rng.IntN(10) < 6 {
		sk := seeks[rng.IntN(len(seeks))]
		cmd.Seek = sk.val
		parts = append(parts, sk.label)
	}
	if !cmd.HasControl() {
		vt := vols[rng.IntN(len(vols))]
		vw := views[rng.IntN(len(views))]
		cmd.VolumeML = vt.val
		cmd.View = vw.val
		parts = []string{vt.label, vw.label}
	}

	var q string
	cat := "multi_jp"
	if isBlind {
		q = strings.Join(parts, " / ") + " へ合わせて"
	} else {
		joiners := []string{"で", "・", "、", " "}
		q = strings.Join(parts, joiners[rng.IntN(len(joiners))])
		tails := []string{"にして", "で見せて", "で表示して", "に切替", "で適用して"}
		q += tails[rng.IntN(len(tails))]
	}
	return q, cmd, cat
}

func sampleENMultiLab(rng *rand.Rand, isBlind bool) (string, ai.LabCommand, string) {
	var parts []string
	cmd := ai.LabCommand{Intent: ai.IntentControl}
	if rng.IntN(10) < 7 {
		vt := labVolEN[rng.IntN(len(labVolEN))]
		cmd.VolumeML = vt.val
		parts = append(parts, vt.label)
	}
	if rng.IntN(10) < 6 {
		ct := labCondEN[rng.IntN(len(labCondEN))]
		cmd.Condition = ct.val
		parts = append(parts, ct.label)
	}
	if rng.IntN(10) < 5 {
		mt := labMotionEN[rng.IntN(len(labMotionEN))]
		cmd.Motion = mt.val
		parts = append(parts, mt.label)
	}
	if rng.IntN(10) < 7 {
		vw := labViewEN[rng.IntN(len(labViewEN))]
		cmd.View = vw.val
		parts = append(parts, vw.label)
	}
	if rng.IntN(10) < 6 {
		st := labStrapEN[rng.IntN(len(labStrapEN))]
		cmd.Strap = st.val
		parts = append(parts, st.label)
	}
	if rng.IntN(10) < 6 {
		sk := labSeekEN[rng.IntN(len(labSeekEN))]
		cmd.Seek = sk.val
		parts = append(parts, sk.label)
	}
	if !cmd.HasControl() {
		st := labStrapEN[rng.IntN(len(labStrapEN))]
		vw := labViewEN[rng.IntN(len(labViewEN))]
		cmd.Strap = st.val
		cmd.View = vw.val
		parts = []string{st.label, vw.label}
	}

	if isBlind {
		return "Kindly configure " + strings.Join(parts, " + ") + " in the viewer", cmd, "multi_en"
	}
	prefixes := []string{"Set ", "Switch to ", "Show ", "Configure "}
	return prefixes[rng.IntN(len(prefixes))] + strings.Join(parts, ", "), cmd, "multi_en"
}

func appendLabBoth(rng *rand.Rand, main, blind []Record, nMain, nBlind int) ([]Record, []Record, error) {
	enSuffixesMain := []string{", and explain why", " and compare asymmetry", ", why does it behave like that?"}
	enSuffixesBlind := []string{" — could you explain the physical reason too?", " while summarizing why downward motion differs?"}

	for i := range nMain {
		var q string
		var cmd ai.LabCommand
		if i%4 == 0 {
			q, cmd, _ = sampleENMultiLab(rng, false)
			q += enSuffixesMain[rng.IntN(len(enSuffixesMain))]
		} else {
			q, cmd, _ = sampleJPMultiLab(rng, false)
			q = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(q, "にして"), "で見せて"), "で表示して")
			q += labBothSuffixesMain[rng.IntN(len(labBothSuffixesMain))]
		}
		cmd.Intent = ai.IntentBoth
		rec, err := makeLabRecord(q, cmd, "both")
		if err != nil {
			return nil, nil, err
		}
		main = append(main, rec)
	}

	for i := range nBlind {
		var q string
		var cmd ai.LabCommand
		if i%4 == 0 {
			q, cmd, _ = sampleENMultiLab(rng, true)
			q += enSuffixesBlind[rng.IntN(len(enSuffixesBlind))]
		} else {
			q, cmd, _ = sampleJPMultiLab(rng, true)
			q = strings.TrimSuffix(q, " へ合わせて")
			q += labBothSuffixesBlind[rng.IntN(len(labBothSuffixesBlind))]
		}
		cmd.Intent = ai.IntentBoth
		rec, err := makeLabRecord(q, cmd, "both")
		if err != nil {
			return nil, nil, err
		}
		blind = append(blind, rec)
	}
	return main, blind, nil
}

func appendLabMulti(rng *rand.Rand, main, blind []Record, nMainJP, nMainEN, nBlindJP, nBlindEN int) ([]Record, []Record, error) {
	specs := []struct {
		target  *[]Record
		count   int
		isEN    bool
		isBlind bool
	}{
		{target: &main, count: nMainJP, isEN: false, isBlind: false},
		{target: &main, count: nMainEN, isEN: true, isBlind: false},
		{target: &blind, count: nBlindJP, isEN: false, isBlind: true},
		{target: &blind, count: nBlindEN, isEN: true, isBlind: true},
	}
	for _, sp := range specs {
		for range sp.count {
			var q string
			var cmd ai.LabCommand
			var cat string
			if sp.isEN {
				q, cmd, cat = sampleENMultiLab(rng, sp.isBlind)
			} else {
				q, cmd, cat = sampleJPMultiLab(rng, sp.isBlind)
			}
			rec, err := makeLabRecord(q, cmd, cat)
			if err != nil {
				return nil, nil, err
			}
			*sp.target = append(*sp.target, rec)
		}
	}
	return main, blind, nil
}

func buildLabControl(rng *rand.Rand) (main, blind []Record, err error) {
	main = []Record{}
	blind = []Record{}

	// Seed iconic user-style requests explicitly.
	anchors := []struct {
		q   string
		cmd ai.LabCommand
	}{
		{
			q:   "743mLでストラップを線形バネにして側面で見せて",
			cmd: ai.LabCommand{Intent: ai.IntentControl, VolumeML: 743.54, View: ai.LabViewProfile, Strap: ai.LabStrapLinear},
		},
		{
			q:   "一番下に沈んだ瞬間に止めて理由を教えて",
			cmd: ai.LabCommand{Intent: ai.IntentBoth, Seek: ai.LabSeekMin},
		},
		{
			q:   "400mLブラの正面メッシュにして再生",
			cmd: ai.LabCommand{Intent: ai.IntentControl, VolumeML: 400, Condition: physics.CondBra, View: ai.LabViewMesh, Seek: ai.LabSeekPlay},
		},
		{
			q:   "位相図に切り替えて",
			cmd: ai.LabCommand{Intent: ai.IntentControl, View: ai.LabViewPhase},
		},
		{
			q:   "ストラップなしにして",
			cmd: ai.LabCommand{Intent: ai.IntentControl, Strap: ai.LabStrapOff},
		},
		{
			q:   "ブラなしにして",
			cmd: ai.LabCommand{Intent: ai.IntentControl, Condition: physics.CondNone},
		},
	}
	for _, a := range anchors {
		rec, err := makeLabRecord(a.q, a.cmd, "anchor")
		if err != nil {
			return nil, nil, err
		}
		main = append(main, rec)
	}

	main, blind, err = appendLabSingleControls(main, blind)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendLabExplain(main, blind)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendLabMulti(rng, main, blind, 540, 180, 56, 20)
	if err != nil {
		return nil, nil, err
	}
	return appendLabBoth(rng, main, blind, 240, 32)
}
