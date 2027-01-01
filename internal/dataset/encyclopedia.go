package dataset

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/hibalos/yure/internal/ai"
)

const (
	encCatSingle     = "single_topic"
	encCatComparison = "comparison"
	encCatMisleading = "misleading"
	encCatSynthBase  = "synthetic_copy"

	topicNatuPy       = "NatuPy"
	topicStrap        = "片方向ストラップ"
	topicResonance    = "非線形共振"
	topicSpatial      = "空間モード・根拠レベル"
	topicBPM168       = "公開前 FEM 研究 (BPM 168)"
	topicNeDO         = "NeDO"
	topicOpenOppaiNyx = "OpenOPPAI (@NyxYujin)"
	topicGMstudent    = "@GMstudent016"
	topicEvolvedBra   = "evolved-bra"
	topicNatuRust     = "NatuRust"
	topicSymplect3d   = "symplect3d v0.4.0"
	topicOpenOppaiHon = "openoppai (honsunrise)"
	topicFORM         = "FORM-SoftBody"
	topicComfyUI      = "ComfyUI-NatuPy"
	topicYure         = "yure"
	topicRTX5080      = "CUDA RTX 5080"
	topicEnginePorts  = "PlotPhysics・natupy-motion・Unity"
	topicTawawa       = "Tawawa Engine"
	topicOtherParts   = "他部位・衣服応用"
	topicPhysBone     = "PhysBone 再現検証"
	topicBraDirection = "ブラ効果の方向依存"
	topicSilkMotion   = "Silk Motion 議論"
	topicSportsWeak   = "スポーツブラ走行の弱点"
	topicFPSOpen      = "30fps縮小と未検証テーマ"
	topicScurr        = "Scurr 2009"
	topicZhou         = "Zhou 2012"

	kwFEM         = "FEM"
	kwRust        = "Rust"
	kwMIT         = "MIT"
	kwTUI         = "TUI"
	kwUnity6      = "Unity 6"
	kwWebAsm      = "WebAssembly"
	kwEvolvedBra  = "evolved-bra"
	kwSymplect    = "symplect3d v0.4.0"
	kwNyxHandle   = "@NyxYujin"
	kwHonRepo     = "honsunrise/openoppai"
	kwRuHandle    = "@ru__ru__ru__ru"
	kwClipHandle  = "@_clip_out_"
	kwMechHandle  = "@mechamacha0120"
	kwPaiHandle   = "@paipiange"
	kwPyrin       = "@PyRIN3"
	kwSummary     = "まとめ"
	kwNatuPyRepo  = "mino-minomushi/NatuPy"
	kwNatuRustID  = "takurot/NatuRust"
	kwNeDORepo    = "github.com/zhojyu/nedo"
	kwFORMRepo    = "yuyexili/FORM-SoftBody"
	kwYureRepo    = "github.com/hibalos/yure"
	kwPureGo      = "Pure Go"
	kwOpenOPPAI   = "OpenOPPAI"
	kwDiffProject = "別プロジェクト"
	kwFreq28      = "2.8Hz"
	kwNonlinearH  = "非線形硬化"
	kwBodies21    = "21体"
	kwRTX5080     = "RTX 5080"
	kwFPS60       = "60fps"
	kwFPS30       = "30fps"
	kwPlotPhys    = "PlotPhysics"
	kwMomoPhys    = "MomoPhys"
	kwPhysBone    = "PhysBone"
	kwSpringBone  = "SpringBone"
	kwSilkMotion  = "Silk Motion"
	kwMinus387    = "-38.7%"
	kw18515mm     = "18.515mm"
	kw30206mm     = "30.206mm"
	kwOpenOppaiUI = "openoppai.com"
	kwNatupyMot   = "natupy-motion"

	cavFEMOnly        = "対FEMのみ"
	cavHumanUncomp    = "人体実測未比較"
	cavChordNotStrain = "皮膚ひずみではない"
	cavPaused         = "開発休止中"
	cavNoLicense      = "ライセンス未記載"
	cavNoCodeReuse    = "コード流用不可"
	cavUnpublished    = "条件未公開"
	cavNoSimpleCmp    = "単純比較は不可"
	cavNotUniformBM   = "統一ベンチマークではない"
	cavDiffSystem     = "別系統"
	cavDirectNoCmp    = "直接比較しない"
	cavDoubtful       = "doubtful"
	cavNotInhibition  = "抑制率ではなく対FEM差"
	cavUnverified     = "未検証"
	cavNotDirectCalib = "直接校正データではない"
	cavGroundedRef    = "GROUNDED METRICS"
	cavNoUnconfirmed  = "未確認の断定は避け"
	cavNotSingleRate  = "単一の抑制率では表現できない"
	cavDifferentScope = "対象領域が異なり"
	cavCannotMerge    = "直接合算できない"
)

type encItem struct {
	category   string
	topics     []string
	shortLabel string
	keywords   []string
	exactNouns []string
	caveats    []string
	answer     string
	mainQs     []string
	blindQs    []string
}

var encSingleItems = []encItem{
	{
		category:   encCatSingle,
		topics:     []string{topicNatuPy},
		shortLabel: "NatuPy v0.1.0 アーキテクチャ",
		keywords:   []string{topicNatuPy, kwFEM, "5自由度", "12本", "19点"},
		exactNouns: []string{kwNatuPyRepo, kwRuHandle, kwMIT},
		caveats:    []string{cavFEMOnly, cavHumanUncomp, cavChordNotStrain},
		answer:     "mino-minomushi/NatuPy（MIT, @ru__ru__ru__ru）はFEM蒸留の5自由度＋12本片方向ストラップ＋履歴補正からなる基準Python実装（約1 ms/frame）です。19点2-5-5-5-2（先端N3）・離散9体積・4条件を扱い、3p技術報告は対FEMのみで人体実測未比較、点間距離は弦長変化で皮膚ひずみではない点に注意が必要です。",
		mainQs: []string{
			"NatuPy v0.1.0 アーキテクチャとは何ですか？",
			"NatuPy の正規ID・ライセンス・モデル構成を教えて",
			"NatuPy v0.1.0 の AT_REST と19点構造・体積仕様は？",
			"NatuPy の計算速度と履歴補正の役割を説明して",
			"NatuPy 3p技術報告は人体実測と比較されていますか？",
			"NatuPy の点間距離変化は皮膚ひずみですか？",
			"mino-minomushi/NatuPy の作者ハンドルと注意点は？",
		},
		blindQs: []string{"基準Python実装 NatuPy v0.1.0 の構成・作者・留保条件を要約してください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicStrap},
		shortLabel: "片方向ストラップと上下非対称性",
		keywords:   []string{"STRAP", "非対称", "Linear Twin", "履歴項"},
		exactNouns: []string{"STRAP LINEARIZED/Linear Twin", "NatuPy one-sided smooth-hinge straps"},
		caveats:    []string{cavGroundedRef, "非物理回帰補正"},
		answer:     "NatuPy one-sided smooth-hinge straps は下方向で張力と減衰が急増して沈み込みを抑え、上方向では弛緩して大変位を許すため上下非対称性が生まれます。両方向線形置換（STRAP LINEARIZED/Linear Twin）では対称側へ寄りFEM誤差が拡大します。履歴項は寄与が小さい非物理回帰補正で、数値は GROUNDED METRICS 参照です。",
		mainQs: []string{
			"片方向ストラップと上下非対称性の仕組みを教えて",
			"なぜ片方向ストラップだと下に沈み込みにくいの？",
			"STRAP LINEARIZED/Linear Twin に替えるとどうなりますか？",
			"ブラ等の着用条件で上下非対称性はどう変わりますか？",
			"NatuPy の履歴項は物理的なバネですか？",
			"NatuPy one-sided smooth-hinge straps の動作と注意点は？",
			"上方向と下方向でストラップの効きが違う理由は？",
		},
		blindQs: []string{"片方向スムーズヒンジ構造が上下差を生む理由と Linear Twin 置換時の影響を整理して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicResonance},
		shortLabel: "非線形共振と周波数スイープ",
		keywords:   []string{"resonance", "ゲイン圧縮", "ピーク", "軸依存"},
		exactNouns: []string{"NatuPy nonlinear resonance & sweep"},
		caveats:    []string{cavGroundedRef, "条件・体積・軸依存"},
		answer:     "NatuPy nonlinear resonance & sweep は硬化型片方向ストラップのため単一の線形共振を持ちません。大振幅ほどピークが高周波へシフトしてGainは低下（ゲイン圧縮）し、低次モードはx軸支配的でy軸主モードは高周波側に出ます。ピークやGainは条件・体積・軸依存のため GROUNDED METRICS の値を正とします。",
		mainQs: []string{
			"非線形共振と周波数スイープの特徴を教えて",
			"大振幅で共振ピークがシフトする理由は？",
			"ゲイン圧縮とはどんな現象ですか？",
			"NatuPy nonlinear resonance & sweep の x軸と y軸のモード差は？",
			"片方向ストラップ系の共振は単一の線形共振ですか？",
			"共振ピークとGainを読むときの注意点は？",
			"硬化型片方向ストラップの周波数応答を要約して",
		},
		blindQs: []string{"振幅依存の周波数応答におけるピーク移動・ゲイン圧縮・軸ごとの差を説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicSpatial},
		shortLabel: "空間モード・左右対称性・根拠レベル",
		keywords:   []string{"PCA", "左右対称", "根拠", "DOUBTFUL"},
		exactNouns: []string{"NatuPy spatial modes & Evidence Levels", "FEM/MODEL/DOUBTFUL/DOUBTFUL FEM + MODEL"},
		caveats:    []string{cavChordNotStrain, cavHumanUncomp},
		answer:     "NatuPy spatial modes & Evidence Levels では19点×3軸はPCA上位3モードで大部分を説明でき位相差は小さめです。純鉛直加振は左右対称ですが横加速度・回旋で差が出ます。根拠は FEM/MODEL/DOUBTFUL/DOUBTFUL FEM + MODEL の4種です。点間距離は弦長変化で皮膚ひずみではない点と人体実測未比較に注意してください。",
		mainQs: []string{
			"空間モード・左右対称性・根拠レベルについて教えて",
			"19点×3軸の変位はPCA何モードで説明できますか？",
			"純鉛直加振と横加速度で左右対称性はどう変わりますか？",
			"FEM/MODEL/DOUBTFUL/DOUBTFUL FEM + MODEL の4段階根拠とは？",
			"NatuPy spatial modes & Evidence Levels の注意点を教えて",
			"空間モード解析で位相差は大きいですか？",
			"点間距離と皮膚ひずみ・根拠レベルの解釈規約は？",
		},
		blindQs: []string{"19点空間モード・対称性・4段階の根拠表記と解釈上の留保をまとめてください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicBPM168},
		shortLabel: "公開前 FEM 研究 BPM 168 (2.8Hz)",
		keywords:   []string{kwFreq28, "168 BPM", "162〜180 BPM", "K_rest"},
		exactNouns: []string{kwRuHandle, "pre-release FEM study", "K_rest"},
		caveats:    []string{kwNonlinearH, "シフト"},
		answer:     "@ru__ru__ru__ru の pre-release FEM study（公開前FEM研究）ではブラ・スポブラを比較し、固有振動数約2.8Hz（≒168 BPM）が走行歩調（162〜180 BPM）と重なると報告しています。yure は K_rest 固有値分解で f₁ と BPM を算出しますが、実走は非線形硬化と減衰でシフトするため yure sweep で確認します。",
		mainQs: []string{
			"公開前 FEM 研究と BPM 168 (2.8Hz) 固有振動数について教えて",
			"固有振動数 2.8Hz と走行歩調 162〜180 BPM の関係は？",
			"yure は固有振動数 f₁ と BPM をどうやって算出しますか？",
			"@ru__ru__ru__ru の公開前FEM研究では何を比較していますか？",
			"BPM 168 は実走時にも固定値のままですか？",
			"K_rest 固有値分解と実走シフトの関係を教えて",
			"走行歩調と 2.8Hz の重なりが意味することは？",
		},
		blindQs: []string{"公開前 FEM 研究での 2.8Hz ≒ 168 BPM の知見と実走時の非線形シフトを解説して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicNeDO},
		shortLabel: "NeDO UE5 布×軟組織双方向接触",
		keywords:   []string{topicNeDO, "Unreal Engine 5", "双方向接触", "布"},
		exactNouns: []string{kwNeDORepo, "@MENGYIZHANG10"},
		caveats:    []string{cavDiffSystem, "直接の精度比較対象ではない"},
		answer:     "github.com/zhojyu/nedo（@MENGYIZHANG10）は Unreal Engine 5 上で衣服と軟組織の双方向接触・連成変形を扱う別系統研究です。NatuPy の胸郭駆動縮約モデルとは異なり布×軟組織の相互干渉に焦点を当てるため、NatuPy 52ケースFEM検証や yure の縮約係数とは別系統で直接の精度比較対象ではない点に注意してください。",
		mainQs: []string{
			"NeDO（UE5 布×軟組織双方向接触）とは何ですか？",
			"github.com/zhojyu/nedo の作者ハンドルとエンジンは？",
			"NeDO と NatuPy は同じ検証アプローチですか？",
			"@MENGYIZHANG10 の双方向接触研究の特徴を教えて",
			"UE5 で布と軟組織の連成変形を扱う研究は？",
			"NeDO を NatuPy 52ケースと直接精度比較できますか？",
			"NeDO の研究焦点と位置づけを簡潔にまとめて",
		},
		blindQs: []string{"UE5 ベースの NeDO 研究が扱う対象と NatuPy との系統差を整理してください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicOpenOppaiNyx},
		shortLabel: "OpenOPPAI @NyxYujin版 開発休止中",
		keywords:   []string{kwOpenOPPAI, kwOpenOppaiUI, kwMIT, "ハンドトラッキング"},
		exactNouns: []string{kwOpenOppaiUI, kwNyxHandle, kwHonRepo},
		caveats:    []string{cavPaused, kwDiffProject},
		answer:     "OpenOPPAI / openoppai.com（@NyxYujin）はオリジナル物理デモ・ハンドトラッキング接触版を公開したプロジェクトです。公式サイト openoppai.com は開発休止中ですが、デモのソースコードは MIT 条件で配布済みです。プロジェクト全体の適用範囲は別途確認が必要で、honsunrise/openoppai とは別プロジェクトです。",
		mainQs: []string{
			"OpenOPPAI（@NyxYujin版・開発休止中）について教えて",
			"openoppai.com の現在の状態とライセンスは？",
			"@NyxYujin 版のデモソースは配布されていますか？",
			"@NyxYujin 版 OpenOPPAI はハンドトラッキングに対応していますか？",
			"OpenOPPAI（@NyxYujin）は honsunrise/openoppai と同じですか？",
			"openoppai.com の注意点を簡潔に教えて",
			"@NyxYujin によるオリジナル物理デモの状況をまとめて",
		},
		blindQs: []string{"@NyxYujin 側の OpenOPPAI の公開状況・MIT配布範囲・同名別実装との区別を述べて"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicGMstudent},
		shortLabel: "@GMstudent016 独自 FEM 実験",
		keywords:   []string{topicGMstudent, kwFEM, "自己評価", "境界条件"},
		exactNouns: []string{topicGMstudent},
		caveats:    []string{"別条件", cavCannotMerge},
		answer:     "@GMstudent016 による独自 FEM 実験の自己評価レポートは、軟組織 FEM 試作の境界条件・物性仮定の妥当性を検証した独立報告です。NatuPy 同梱の52ケース FEM データセットとは別条件の実験であるため、変位や誤差数値は直接合算できない点に注意が必要です。",
		mainQs: []string{
			"独自 FEM 実験の自己評価（@GMstudent016）とは？",
			"@GMstudent016 のレポートは何を評価していますか？",
			"@GMstudent016 の FEM 結果を NatuPy 52ケースと合算できますか？",
			"境界条件と物性仮定を自己評価した独立FEM試作は？",
			"@GMstudent016 の位置づけと注意点を教えて",
			"独自FEM実験の報告が提供する知見は何ですか？",
			"@GMstudent016 の作者報告と NatuPy のデータセットの関係は？",
		},
		blindQs: []string{"@GMstudent016 の独立 FEM 試作レポートの趣旨と NatuPy 検証値との非合算ルールを説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicEvolvedBra},
		shortLabel: "evolved-bra 遺伝的アルゴリズム ブラ拘束",
		keywords:   []string{kwEvolvedBra, "遺伝的アルゴリズム", "過圧縮", "V2", kwBodies21},
		exactNouns: []string{kwEvolvedBra, "@Yu_muimi"},
		caveats:    []string{cavUnverified, "シミュレーション上の拘束条件最適化"},
		answer:     "evolved-bra（@Yu_muimi）は遺伝的アルゴリズムで「揺れ抑制」と「過圧縮（過度な締め付け）回避」の両立を図るブラ拘束探索プロジェクトです。V2で21体比較まで実施していますが、あくまでシミュレーション上の拘束条件最適化であり人体での着用評価・実測快適性とは未検証です。",
		mainQs: []string{
			"evolved-bra（遺伝的アルゴリズムによるブラ拘束探索）とは？",
			"evolved-bra の作者ハンドルと最適化手法を教えて",
			"evolved-bra の V2 では何体の比較を行いましたか？",
			"evolved-bra は過圧縮をどう扱っていますか？",
			"evolved-bra の快適性は人体で実測済みですか？",
			"@Yu_muimi の evolved-bra のトレードオフ検証とは？",
			"ブラ拘束を遺伝的アルゴリズムで探索するプロジェクトは？",
		},
		blindQs: []string{"@Yu_muimi が手掛ける evolved-bra の探索目的・V2規模・人体評価上の留保を要約して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicNatuRust},
		shortLabel: "NatuRust Rust 高速移植版",
		keywords:   []string{topicNatuRust, kwRust, "約200倍速", "30人同時デモ"},
		exactNouns: []string{kwNatuRustID, "@hspeeddigital"},
		caveats:    []string{"条件依存", cavNotUniformBM},
		answer:     "takurot/NatuRust（@hspeeddigital）は NatuPy と同一数式を Rust へ移植した独立再現で、M2で約3µs/step・約200倍速、60fps同時実行数は約12人から約2,500人へ拡大と報告しています。Pythonバインディングと30人同時デモを備えますが、人数は条件依存で描画コスト等を含む統一ベンチマークではない点に注意してください。",
		mainQs: []string{
			"NatuRust（Rust 高速移植版）の特徴を教えて",
			"takurot/NatuRust の作者と速度報告は？",
			"NatuRust の60fps同時実行数は何人と報告されていますか？",
			"NatuRust は Python バインディングや30人同時デモがありますか？",
			"NatuRust の約2,500人は統一ベンチマークの結果ですか？",
			"@hspeeddigital による Rust 移植の留保点は？",
			"NatuPy 同一数式を M2 で約3µs/step にした実装は？",
		},
		blindQs: []string{"takurot/NatuRust の性能報告値・提供機能・ベンチマーク上の注意点を述べてください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicSymplect3d},
		shortLabel: "symplect3d v0.4.0 CPU 4K 二層布",
		keywords:   []string{kwSymplect, kwRust, "二層布", "ギャザー", "4K"},
		exactNouns: []string{kwSymplect, "@tuzuminami", "皆実つづみ"},
		caveats:    []string{"人体実測に対する精度を意味しない"},
		answer:     "symplect3d v0.4.0（@tuzuminami / 皆実つづみ）は Rust 3D物理・描画エンジンです。NatuPy の Rust 再現（Python版差<0.000001mm）に加えて二層布と服のギャザー変形を3D物理連動し、CPUのみで4K描画（NVIDIA GPU不要）します。なお高精度一致は NatuPy 数式への検証値であり人体実測に対する精度を意味しない点に注意です。",
		mainQs: []string{
			"symplect3d v0.4.0 の特徴とハードウェア要件を教えて",
			"symplect3d の Python 版との差はどのくらいですか？",
			"symplect3d v0.4.0 は NVIDIA GPU が必要ですか？",
			"@tuzuminami（皆実つづみ）氏の二層布・ギャザー機能とは？",
			"symplect3d の <0.000001mm は人体実測の精度ですか？",
			"CPUのみで4K描画する NatuPy Rust 再現エンジンは？",
			"symplect3d v0.4.0 の注意点を簡潔に教えて",
		},
		blindQs: []string{"皆実つづみ氏の symplect3d v0.4.0 の主要機能と精度数値の意味合いを整理して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicOpenOppaiHon},
		shortLabel: "honsunrise/openoppai Rust/WASM版",
		keywords:   []string{kwHonRepo, kwRust, kwWebAsm, "手ジェスチャー"},
		exactNouns: []string{kwHonRepo, "NyxYujin"},
		caveats:    []string{cavPaused, "別実装"},
		answer:     "honsunrise/openoppai は Rust 製2D軟体物理＋手ジェスチャー認識＋NatuPy 3D統合による WebAssembly ブラウザデモです。NyxYujin の2Dデモと NatuPy の3Dモデルを移植元として明記する独立再現で、@NyxYujin版（openoppai.com・開発休止中）とは作者・構成とも異なる同名の別実装です。",
		mainQs: []string{
			"openoppai（honsunrise/openoppai・Rust/WASM版）とは？",
			"honsunrise/openoppai の構成と移植元を教えて",
			"WebAssembly ブラウザデモと手ジェスチャーを持つ実装は？",
			"honsunrise/openoppai は @NyxYujin 版と同一ですか？",
			"Rust製2D軟体と NatuPy 3D統合を組み合わせたデモは？",
			"honsunrise/openoppai の位置づけと注意点を教えて",
			"ブラウザで動く WASM 版 openoppai を要約して",
		},
		blindQs: []string{"honsunrise/openoppai の技術構成・移植元明記・同名別プロジェクトとの違いを説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicFORM},
		shortLabel: "FORM-SoftBody Unity 6 接触",
		keywords:   []string{topicFORM, kwUnity6, "事前計算FEM", "押し込み"},
		exactNouns: []string{kwFORMRepo, kwUnity6},
		caveats:    []string{cavNoLicense, cavNoCodeReuse, "概要比較のみ"},
		answer:     "yuyexili/FORM-SoftBody は Unity 6 向けに事前計算FEM変形とリアルタイム接触・押し込み・回弾表現を組み合わせた実装で、外部接触応答を重視します。ただしリポジトリにライセンス未記載のためコード流用不可であり、本知識ベースでは概要比較のみに留めます。",
		mainQs: []string{
			"FORM-SoftBody（Unity 6 事前計算FEM＋リアルタイム接触）とは？",
			"yuyexili/FORM-SoftBody の特徴と NatuPy との違いは？",
			"FORM-SoftBody のライセンス状況はどうなっていますか？",
			"FORM-SoftBody のコードを流用してよいですか？",
			"Unity 6 で押し込み・回弾表現に対応する実装は？",
			"FORM-SoftBody を扱う際の法務上の制約は？",
			"事前計算FEMとリアルタイム接触を組み合わせた Unity 6 実装は？",
		},
		blindQs: []string{"yuyexili/FORM-SoftBody の接触機能とライセンス上の利用制限を要約してください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicComfyUI},
		shortLabel: "ComfyUI-NatuPy ワークフロー統合ノード",
		keywords:   []string{topicComfyUI, "ComfyUI", "東氏", "ノード"},
		exactNouns: []string{topicComfyUI, "東氏"},
		caveats:    []string{cavUnverified},
		answer:     "ComfyUI-NatuPy（東氏）は画像・動画生成ワークフローの ComfyUI へ NatuPy 軟組織物理を組み込む独立再現カスタムノード群です。生成処理内で物理挙動を連携させたい制作用途に向きますが、他 ComfyUI 物理モデルとの統一検証（定量精度比較）は未検証テーマとして残ります。",
		mainQs: []string{
			"ComfyUI-NatuPy（ComfyUI ワークフロー統合ノード群）とは？",
			"ComfyUI-NatuPy の作者と想定用途を教えて",
			"東氏の ComfyUI カスタムノードは何を連携しますか？",
			"ComfyUI-NatuPy は他物理モデルと定量比較済みですか？",
			"画像・動画生成ワークフローに NatuPy を組み込むノード群は？",
			"ComfyUI-NatuPy の注意点・未検証課題を教えて",
			"生成処理内で軟組織物理を使うツールを要約して",
		},
		blindQs: []string{"東氏の ComfyUI-NatuPy の役割と残っている定量比較課題を説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicYure},
		shortLabel: "yure Pure Go 2D TUI ワークベンチ",
		keywords:   []string{topicYure, kwPureGo, kwTUI, "Compare3", "GBNF"},
		exactNouns: []string{kwYureRepo, kwPureGo, "<=0.0011mm"},
		caveats:    []string{cavHumanUncomp, "--adult必須"},
		answer:     "github.com/hibalos/yure（Pure Go CLI）は NatuPy を移植し52件FEM一致（<=0.0011mm）を確認した単一バイナリの2D TUI生体力学ワークベンチです。アブレーション・Compare3レンズ・BPM軸スイープ・極小LLM（llama-server+GBNF+RAG）を統合しますが、対FEM検証モデルで人体実測未比較かつ --adult必須です。",
		mainQs: []string{
			"yure（Pure Go 2D TUI 生体力学ワークベンチ）とは？",
			"github.com/hibalos/yure の FEM 一致精度と主要機能は？",
			"yure の Compare3レンズとローカルLLM連携方式を教えて",
			"yure は人体実測で検証されたツールですか？",
			"yure を実行する際の必須フラグと根拠前提は？",
			"Pure Go で NatuPy を移植した単一バイナリCLIの特徴は？",
			"BPM軸スイープと GBNF+RAG を備えるワークベンチは？",
		},
		blindQs: []string{"github.com/hibalos/yure の実装構成・FEM精度・利用前提と注意点を整理して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicRTX5080},
		shortLabel: "CUDA RTX 5080 3万人@60fps 報告",
		keywords:   []string{kwRTX5080, "CUDA", "3万人", kwFPS60},
		exactNouns: []string{kwPyrin, kwRTX5080, "CUDA"},
		caveats:    []string{cavUnpublished, cavNoSimpleCmp},
		answer:     "@PyRIN3 の RTX 5080 CUDA report は、GPU並列計算で3万人を60fps駆動したとの作者報告です。ただし状態次元・サブステップ・描画有無・転送含む計測範囲がすべて条件未公開のため、NatuRust 等との単純比較は不可である点に注意してください。",
		mainQs: []string{
			"CUDA RTX 5080（3万人@60fps 報告）とは何ですか？",
			"@PyRIN3 の RTX 5080 報告はどこまで公開されていますか？",
			"RTX 5080 の3万人@60fps を NatuRust と直接比べられますか？",
			"CUDA 3万人60fps報告で未公開の検証条件は何ですか？",
			"大規模GPU並列報告の @PyRIN3 について注意点を教えて",
			"結果のみ公開されている RTX 5080 報告の評価は？",
			"GPU 並列計算の参考事例 RTX 5080 の概要をまとめて",
		},
		blindQs: []string{"@PyRIN3 の RTX 5080 CUDA 報告の内容と単純比較できない具体的理由を述べて"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicEnginePorts},
		shortLabel: "Unity・PlotPhysics・natupy-motion",
		keywords:   []string{kwPlotPhys, "VRChat", kwNatupyMot, "108通り"},
		exactNouns: []string{"@haribote0073", "@nexrushvr", "@kumi0708", kwPlotPhys, kwNatupyMot},
		caveats:    []string{"座標系・重力符号・fpsが異なる", "yure doctor"},
		answer:     "エンジン展開事例として @haribote0073 の Unity 組込、@nexrushvr の VRChat PlotPhysics、@kumi0708 の natupy-motion（Three.js/UE5 で歩く・走る・跳ぶ108通り比較）があります。エンジン間で座標系・重力符号・fpsが異なるため yure doctor で確認してください。",
		mainQs: []string{
			"Unity 検証・PlotPhysics（VRChat）・natupy-motion の事例を教えて",
			"@kumi0708 の natupy-motion はどんな比較をしていますか？",
			"@nexrushvr の PlotPhysics はどのプラットフォーム向けですか？",
			"@haribote0073 の事例とゲームエンジン展開時の注意点は？",
			"Three.js/UE5 で108通り比較したプロジェクトは何ですか？",
			"エンジン間で座標系や重力符号が違うとき何を使いますか？",
			"VRChat と Unity の NatuPy 関連実装事例をまとめて",
		},
		blindQs: []string{"@haribote0073・@nexrushvr・@kumi0708 の展開事例と検証時チェック手段を要約して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicTawawa},
		shortLabel: "Tawawa Engine 非FEM系エンジン",
		keywords:   []string{topicTawawa, "非FEM", "リアルタイム"},
		exactNouns: []string{topicTawawa},
		caveats:    []string{cavDirectNoCmp},
		answer:     "Tawawa Engine は FEM 蒸留系（NatuPy 系統）とは異なる非FEMアプローチのリアルタイム軟組織エンジンです。表現速度や対話性を重視した作者報告の系統であり、数式構成や FEM 参照データが異なるため NatuPy 52ケースの RMSE とは直接比較しない点に注意してください。",
		mainQs: []string{
			"Tawawa Engine（非FEM系リアルタイム軟組織エンジン）とは？",
			"Tawawa Engine は NatuPy と同じ FEM 蒸留系ですか？",
			"Tawawa Engine と NatuPy 52ケースの RMSE を比較できますか？",
			"表現速度や対話性を重視する非FEM系エンジンは？",
			"Tawawa Engine の位置づけと注意点を教えて",
			"非FEMアプローチの軟組織エンジンの概要をまとめて",
			"Tawawa Engine が直接比較対象外である理由は？",
		},
		blindQs: []string{"Tawawa Engine の分類上の特徴と NatuPy RMSE と比べない理由を説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicOtherParts},
		shortLabel: "他部位・衣服応用 スカート・髪・MomoPhys",
		keywords:   []string{"スカート", "腰布", kwMomoPhys, "約20倍速"},
		exactNouns: []string{"@towa_aidev", "@gf_t97", "@myriad_games", kwMomoPhys},
		caveats:    []string{cavDifferentScope, "定量検証範囲は個別確認要"},
		answer:     "縮約物理の周辺部位・衣服応用として、@towa_aidev のスカート（CPU1コア布シム比約20倍速・GPU差なし）、@gf_t97 の髪・腰布、@myriad_games のお尻・太もも MomoPhys があります。胸部19点FEM検証52件とは対象領域が異なり定量検証範囲は個別確認要です。",
		mainQs: []string{
			"他部位・衣服への応用（スカート・髪・腰布・MomoPhys）を教えて",
			"@towa_aidev のスカート実装の速度報告は？",
			"@gf_t97 と @myriad_games はそれぞれどの部位に応用していますか？",
			"お尻・太ももの MomoPhys は胸部52件と同等に検証済みですか？",
			"スカート・髪・腰布への縮約物理応用をまとめて",
			"@towa_aidev / @gf_t97 / @myriad_games の注意点は？",
			"CPU1コア布シム比約20倍速と報告された応用部位は？",
		},
		blindQs: []string{"胸部以外の部位・衣服への3つの応用例と胸部52件検証とのスコープ差を整理して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicPhysBone},
		shortLabel: "PhysBone 再現検証 @_clip_out_",
		keywords:   []string{kwPhysBone, kwSpringBone, "底抜け", "位相遅れ"},
		exactNouns: []string{kwClipHandle, kwPhysBone, kwSpringBone},
		caveats:    []string{"過度に硬くなる", "yure fig --lens physbone"},
		answer:     "@_clip_out_ の PhysBone comparison では、両方向バネ（PhysBone/SpringBone）は振幅合わせで底抜けと位相遅れが生じ、下死点タイミングを合わせるほどバネが過度に硬くなる構造差を指摘しています。yure fig --lens physbone でk倍率・Δt・PtP比を比較可能です。",
		mainQs: []string{
			"PhysBone 再現検証（@_clip_out_）の内容を教えて",
			"両方向バネ PhysBone/SpringBone で振幅を合わせると何が起きますか？",
			"下死点タイミングを合わせると PhysBone はどうなりますか？",
			"@_clip_out_ の指摘を確認する yure コマンドは？",
			"PhysBone が過度に硬くなる構造的な原因は？",
			"SpringBone 再現検証で観察される底抜けと位相遅れとは？",
			"PhysBone 再現検証の要点を3行以内で教えて",
		},
		blindQs: []string{"@_clip_out_ が報告した PhysBone/SpringBone の硬化トレードオフと検証コマンドを説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicBraDirection},
		shortLabel: "ブラ効果の方向・共振周波数依存 @mechamacha0120",
		keywords:   []string{kwMechHandle, "加振軸", "増幅側", "ΔGain%"},
		exactNouns: []string{kwMechHandle, "yure sweep --compare bra --axes x,y,z"},
		caveats:    []string{cavNotSingleRate},
		answer:     "@mechamacha0120 の指摘によれば、ブラによる揺れ抑制率は全方向・全周波数で一定ではなく、加振軸(x/y/z)と共振ピークのシフト方向で大きく変わり、特定帯域では増幅側に転じる場合もあります。単一の抑制率では表現できないため yure sweep --compare bra --axes x,y,z でΔGain%分布を検証します。",
		mainQs: []string{
			"ブラ効果の方向・共振周波数依存（@mechamacha0120）を教えて",
			"ブラの揺れ抑制率は全周波数で一定ですか？",
			"加振軸によってブラが特定帯域で増幅側に転じることはありますか？",
			"@mechamacha0120 の指摘を検証する yure コマンドは？",
			"なぜブラ効果を単一の抑制率で表現できないのですか？",
			"ΔGain% 分布を確認する方法と背景の指摘は？",
			"@mechamacha0120 の方向依存の考察を要約して",
		},
		blindQs: []string{"@mechamacha0120 によるブラ抑制率の方向・周波数依存の指摘と検証手順を述べて"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicSilkMotion},
		shortLabel: "Silk Motion 映像追跡議論 @paipiange",
		keywords:   []string{kwSilkMotion, "襟元", "角速度ω", "遠心力"},
		exactNouns: []string{kwSilkMotion, kwPaiHandle, "zero_rotation"},
		caveats:    []string{cavNoUnconfirmed},
		answer:     "Silk Motion discussion（@paipiange）は生成動画の襟元など単一点追跡の限界を議論しています。並進運動中心・低fpsで角速度ωや角加速度αが欠落しやすく、遠心力・コリオリ力・オイラー力を含まないため3D物理とは検証前提が異なります。個別映像への未確認の断定は避け、角速度0検知は yure doctor の zero_rotation 警告を使います。",
		mainQs: []string{
			"映像追跡と物理検証の違い（Silk Motion 議論・@paipiange）を教えて",
			"単一点の襟元追跡ではどの回転要素が欠落しやすいですか？",
			"遠心力・コリオリ力・オイラー力を含まない入力の問題は？",
			"角速度0入力を yure で検知する警告名は何ですか？",
			"@paipiange の Silk Motion 議論で注意すべき態度は？",
			"生成動画の追跡と3D駆動物理シミュレーションの前提差は？",
			"Silk Motion 議論の要点を簡潔にまとめて",
		},
		blindQs: []string{"@paipiange の Silk Motion 議論における観察欠落要素・断定回避・doctor警告を整理して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicSportsWeak},
		shortLabel: "スポーツブラ走行の弱点 -38.7%",
		keywords:   []string{kwMinus387, kw30206mm, kw18515mm, "run_unseen"},
		exactNouns: []string{"400mL sports run_unseen", kw30206mm, kw18515mm, kwMinus387},
		caveats:    []string{cavDoubtful, cavNotInhibition},
		answer:     "NatuPy validation の 400mL sports run_unseen では FEM 30.206mm vs Model 18.515mm = -38.7%（doubtful）と大幅過小評価が見られます。これは揺れ抑制率ではなく対FEM差です。yure fig --adult --volume 400 --condition sports --motion run_unseen と GROUNDED METRICS で確認します。",
		mainQs: []string{
			"スポーツブラ走行の弱点（-38.7% vs FEM）について教えて",
			"400mL sports run_unseen の FEM と Model の数値を教えて",
			"-38.7% はスポーツブラによる揺れ抑制率ですか？",
			"doubtful かつ大幅過小評価になる条件は何ですか？",
			"30.206mm と 18.515mm の差を確認する yure コマンドは？",
			"スポブラ走行の -38.7% の正しい解釈を説明して",
			"NatuPy 検証で最も注意すべきスポブラの弱点は？",
		},
		blindQs: []string{"400mL sports run_unseen における -38.7% の実測値と抑制率ではない理由を説明して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicFPSOpen},
		shortLabel: "30fps vs 60fps 縮小と未検証テーマ",
		keywords:   []string{kwFPS30, kwFPS60, "4〜12%", "未検証テーマ"},
		exactNouns: []string{kwFPS30, kwFPS60, "yure fig --lens fps", kwSpringBone},
		caveats:    []string{cavUnverified, "同一条件・同一計測定義で検証"},
		answer:     "NatuPy README 記載の 30fps vs 60fps における 4〜12% 縮小は yure fig --lens fps で検証可能です。一方で ComfyUI 他モデル比較や NatuPy/NatuRust/SpringBone 統一比較は未検証テーマです。ベンチマークは同一条件・同一計測定義で検証する必要があります。",
		mainQs: []string{
			"30fps vs 60fps 縮小（-4〜12%）と未検証テーマについて教えて",
			"30fps での縮小率を yure で検証するコマンドは？",
			"まだ未検証の横断比較テーマには何がありますか？",
			"NatuPy/NatuRust/SpringBone の統一ベンチマークは完了していますか？",
			"ComfyUI 他モデル比較は検証済みですか？",
			"fps 縮小や横断ベンチマークを評価する際の注意点は？",
			"NatuPy README の fps 注記とオープン課題を要約して",
		},
		blindQs: []string{"30fps 縮小の検証方法と未検証のまま残る横断比較課題を整理してください"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicScurr},
		shortLabel: "Scurr 2009 8の字軌道論文",
		keywords:   []string{"Scurr", "2009", "8の字軌道", "トレッドミル"},
		exactNouns: []string{"Scurr et al. (2009, J. Appl. Biomech.)", "figure-of-eight trajectory"},
		caveats:    []string{cavNotDirectCalib},
		answer:     "Scurr et al. (2009, J. Appl. Biomech.) はトレッドミル走行中の胸部の8の字軌道（figure-of-eight trajectory）を報告した基礎生体力学論文です。正面軌道など多軸観察の定性的背景となりますが、人体計測研究であり FEM 蒸留モデル NatuPy/yure の直接校正データではない点に注意してください。",
		mainQs: []string{
			"基礎生体力学論文 Scurr et al. (2009) の内容を教えて",
			"8の字軌道（figure-of-eight trajectory）を報告した論文は？",
			"Scurr 2009 の掲載誌と観察条件は？",
			"Scurr 2009 は NatuPy/yure の直接校正データですか？",
			"トレッドミル走行時の軌道を記述した2009年論文の役割は？",
			"J. Appl. Biomech. の胸部軌道論文を簡潔にまとめて",
			"Scurr 2009 の知見と利用時の留保を教えて",
		},
		blindQs: []string{"Scurr et al. (2009) の軌道知見とモデル校正における位置づけを要約して"},
	},
	{
		category:   encCatSingle,
		topics:     []string{topicZhou},
		shortLabel: "Zhou 2012 蝶形軌道論文",
		keywords:   []string{"Zhou", "2012", "蝶形軌道", "多軸連成"},
		exactNouns: []string{"Zhou et al. (2012, Textile Res. J.)", "butterfly-like trajectory"},
		caveats:    []string{cavFEMOnly, "定性的参照"},
		answer:     "Zhou et al. (2012, Textile Res. J.) は蝶形軌道（butterfly-like trajectory）と鉛直・内外側・前後の多軸連成挙動を報告した基礎生体力学論文です。単軸振動では捉えきれない立体運動理解を補いますが、あくまで定性的参照であり NatuPy/yure の定量検証は対FEMのみです。",
		mainQs: []string{
			"基礎生体力学論文 Zhou et al. (2012) の内容を教えて",
			"蝶形軌道（butterfly-like trajectory）を報告した論文は？",
			"Zhou 2012 の掲載誌と多軸挙動のポイントは？",
			"Zhou 2012 は NatuPy/yure の定量検証データですか？",
			"単軸振動の限界を補う2012年の基礎生体力学論文とは？",
			"Textile Res. J. の蝶形軌道研究を簡潔にまとめて",
			"Zhou 2012 の知見と留保点を教えて",
		},
		blindQs: []string{"Zhou et al. (2012) が示した蝶形軌道・多軸連成と定量検証上の注意を説明して"},
	},
}

func buildEncMeta(item encItem, category string) map[string]any {
	return map[string]any{
		metaCategory:        category,
		metaTopics:          item.topics,
		metaExpectedKW:      item.keywords,
		metaExactNouns:      item.exactNouns,
		metaExpectedCaveats: item.caveats,
	}
}

func verifyAndMakeEncRecord(q string, item encItem, category string) (Record, error) {
	chunks := ai.RetrieveTopK(q, ai.EncyclopediaTopK(q))
	if len(chunks) == 0 {
		return Record{}, fmt.Errorf("no RAG chunk matched encyclopedia query %q", q)
	}
	userPrompt := ai.FormatEncyclopediaPrompt(q, chunks)
	for _, noun := range item.exactNouns {
		if !strings.Contains(userPrompt, noun) {
			return Record{}, fmt.Errorf("encyclopedia query %q missing exact_noun %q in retrieved RAG prompt", q, noun)
		}
		if !strings.Contains(item.answer, noun) {
			return Record{}, fmt.Errorf("encyclopedia answer for %q missing exact_noun %q", q, noun)
		}
	}
	for _, cav := range item.caveats {
		if !strings.Contains(item.answer, cav) {
			return Record{}, fmt.Errorf("encyclopedia answer for %q missing caveat %q", q, cav)
		}
	}
	for _, kw := range item.keywords {
		if !strings.Contains(strings.ToLower(item.answer), strings.ToLower(kw)) {
			return Record{}, fmt.Errorf("encyclopedia answer for %q missing keyword %q", q, kw)
		}
	}
	return makeRecord(TaskEncyclopedia, ai.EncyclopediaSystemPrompt, userPrompt, item.answer, buildEncMeta(item, category)), nil
}

func appendSingleGroup(rng *rand.Rand, main, blind []Record) ([]Record, []Record, error) {
	extraTpls := []string{
		"要点を整理して: %s",
		"%s の正規IDと注意点を簡潔に教えて",
		"技術メモ用に %s を要約して",
		"確認ですが、%s の状態ラベルと留保は何ですか？",
		"%s の概要と根拠の限界を教えて",
	}
	for _, item := range encSingleItems {
		for _, q := range item.mainQs {
			rec, err := verifyAndMakeEncRecord(q, item, encCatSingle)
			if err != nil {
				return nil, nil, err
			}
			main = append(main, rec)
		}
		for i, tpl := range extraTpls {
			q := fmt.Sprintf(tpl, item.shortLabel)
			if i%2 == 1 && rng.IntN(2) == 0 {
				q = "教えて: " + item.shortLabel + " の特徴・留保"
				if i == 3 {
					q = "短く解説: " + item.shortLabel + " の状態と注意"
				}
			}
			rec, err := verifyAndMakeEncRecord(q, item, encCatSingle+"_paraphrase")
			if err != nil {
				return nil, nil, err
			}
			main = append(main, rec)
		}
		for _, q := range item.blindQs {
			rec, err := verifyAndMakeEncRecord(q, item, encCatSingle)
			if err != nil {
				return nil, nil, err
			}
			blind = append(blind, rec)
		}
	}
	return main, blind, nil
}

func appendRealEncGroup(main, blind []Record, items []encItem) ([]Record, []Record, error) {
	for _, item := range items {
		for _, q := range item.mainQs {
			rec, err := verifyAndMakeEncRecord(q, item, item.category)
			if err != nil {
				return nil, nil, err
			}
			main = append(main, rec)
		}
		for _, q := range item.blindQs {
			rec, err := verifyAndMakeEncRecord(q, item, item.category)
			if err != nil {
				return nil, nil, err
			}
			blind = append(blind, rec)
		}
	}
	return main, blind, nil
}

func buildEncyclopedia(rng *rand.Rand) (main, blind []Record, err error) {
	main = []Record{}
	blind = []Record{}

	main, blind, err = appendSingleGroup(rng, main, blind)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendRealEncGroup(main, blind, encCompareItems)
	if err != nil {
		return nil, nil, err
	}
	main, blind, err = appendRealEncGroup(main, blind, encMisleadingItems)
	if err != nil {
		return nil, nil, err
	}
	return appendSyntheticCopyGroup(main, blind)
}
