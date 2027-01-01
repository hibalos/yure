package dataset

import (
	"fmt"
	"math/rand/v2"

	"github.com/hibalos/yure/internal/ai"
)

const (
	encCatSingle     = "single_topic"
	encCatComparison = "comparison"
	encCatConstraint = "constraint"

	topicNatuPy     = "NatuPy"
	topicNatuRust   = "NatuRust"
	topicFORM       = "FORM-SoftBody"
	topicOpenOppai  = "openoppai"
	topicSymplect3d = "symplect3d"
	topicComfyUI    = "ComfyUI-NatuPy"
	topicYure       = "yure"
	topicEvolvedBra = "Evolved Bra"
	topicTawawa     = "Tawawa Engine"

	kwFEM         = "FEM"
	kwRust        = "Rust"
	kwWebAssembly = "WebAssembly"
	kwTUI         = "TUI"
	kwAblation    = "アブレーション"
)

type encItem struct {
	category string
	topics   []string
	keywords []string
	ragHint  string
	answer   string
	mainQs   []string
	blindQs  []string
}

var encBaseItems = []encItem{
	{
		category: encCatSingle,
		topics:   []string{topicNatuPy},
		keywords: []string{topicNatuPy, kwFEM, "5自由度", "12本", "19点"},
		ragHint:  "NatuPy アーキテクチャ",
		answer:   "NatuPy（mino-minomushi/NatuPy, MIT, るー氏作）は、FEMシミュレーションで得た軟組織運動を軽量縮約モデルへ蒸留した基準Python実装です。5自由度連成振動子と12本の片方向スムーズヒンジストラップ、小さな履歴回帰補正項から成り、19点ランドマークを約1 ms/frameで計算します。",
		mainQs: []string{
			"NatuPyとはどんなライブラリですか？",
			"NatuPy v0.1.0の物理モデル構成を教えて",
			"NatuPyの特徴と計算速度は？",
			"NatuPyは何のライセンスで公開されていますか？",
			"NatuPyの入力と出力の仕様を説明して",
			"NatuPyの作者と位置づけを教えて",
			"NatuPyが蒸留ベースである意味は？",
			"NatuPyは人体計測と直接比較されていますか？",
		},
		blindQs: []string{
			"基準実装としてのNatuPyの概要を簡潔にまとめてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicNatuRust},
		keywords: []string{topicNatuRust, kwRust, "200倍", "Python"},
		ragHint:  "NatuRust OpenOPPAI エコシステム",
		answer:   "NatuRust（takurot/NatuRust）は、NatuPyと同一の数式をRustへ移植した高速実装です。M2環境で約3 µs/stepと約200倍速で動作し、Pythonバインディングや30人同時デモも提供しています。",
		mainQs: []string{
			"NatuRustとは何ですか？",
			"NatuRustの性能と機能の特徴を教えて",
			"NatuRustはPythonから呼べますか？",
			"NatuRustは何人同時のデモに対応していますか？",
			"NatuRustの高速化は数式の簡略化によるものですか？",
			"NatuRustの役割をOpenOPPAIの中で説明して",
			"大量キャラ同時シミュレーションに向くRust実装は？",
			"NatuRustのリポジトリ作者を教えて",
		},
		blindQs: []string{
			"高速なRust移植であるNatuRustの要点と利点を教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicFORM},
		keywords: []string{topicFORM, "Unity 6", "接触", "ライセンス未記載"},
		ragHint:  "FORM-SoftBody OpenOPPAI エコシステム",
		answer:   "FORM-SoftBody（yuyexili/FORM-SoftBody）はUnity 6向けの実装で、事前計算したFEM変形に加えてリアルタイムの接触・押し込み・回弾に対応します。ただしライセンス未記載のため、コード利用ではなく概要比較のみに留める必要があります。",
		mainQs: []string{
			"FORM-SoftBodyとはどんなプロジェクトですか？",
			"FORM-SoftBodyが対応するエンジンと表現を教えて",
			"FORM-SoftBodyを使う際のライセンス上の注意点は？",
			"リアルタイムの押し込みや接触に対応するOpenOPPAI実装は？",
			"Unity 6で事前計算FEM変形を使うツールは？",
			"FORM-SoftBodyのコード流用が避けられる理由は？",
			"FORM-SoftBodyは回弾表現に対応していますか？",
			"FORM-SoftBodyの制約を要約して",
		},
		blindQs: []string{
			"FORM-SoftBodyの機能面と法務上の注意点をまとめてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicOpenOppai},
		keywords: []string{topicOpenOppai, kwRust, kwWebAssembly, "ジェスチャー"},
		ragHint:  "openoppai OpenOPPAI エコシステム",
		answer:   "openoppai（honsunrise/openoppai）はRust製の2D軟体シミュレーションに手ジェスチャー認識とNatuPy 3D統合を組み合わせた実装です。WebAssemblyによるブラウザデモが提供されています。",
		mainQs: []string{
			"openoppaiリポジトリの特徴を教えて",
			"openoppaiはブラウザで動きますか？",
			"手ジェスチャー認識と連動する実装はどれ？",
			"openoppaiの2Dと3Dの統合構成を説明して",
			"WebAssemblyデモを持つ軟体シミュレーションは？",
			"honsunrise/openoppaiの実装言語は何ですか？",
			"openoppaiとOpenOPPAIエコシステムの全体像は？",
			"ブラウザ上で触って試せるプロジェクトを教えて",
		},
		blindQs: []string{
			"honsunrise/openoppaiが提供する機能とデモ形態を教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicSymplect3d},
		keywords: []string{topicSymplect3d, kwRust, "NVIDIA GPU", "ギャザー"},
		ragHint:  "symplect3d OpenOPPAI エコシステム",
		answer:   "symplect3d（皆実つづみ氏）はNVIDIA GPU不要で動作するRust製3D物理・レンダリングエンジンです。服のギャザー変形まで含めて3D物理で連動できる点が特徴です。",
		mainQs: []string{
			"symplect3dとはどんなエンジンですか？",
			"symplect3dのGPU要件と特徴を教えて",
			"服のギャザーまで3D物理連動するツールは？",
			"NVIDIA GPUが無くても動く3D物理エンジンは？",
			"symplect3dの実装言語と作者を教えて",
			"symplect3dの用途をOpenOPPAIの中で説明して",
			"衣服変形と連動するOpenOPPAI関連ツールは？",
			"symplect3dの強みを3行以内で教えて",
		},
		blindQs: []string{
			"symplect3dの主な特徴とハードウェア前提を教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicComfyUI},
		keywords: []string{topicComfyUI, "ComfyUI", topicNatuPy, "ノード"},
		ragHint:  "ComfyUI-NatuPy OpenOPPAI エコシステム",
		answer:   "ComfyUI-NatuPy（東氏）は、画像・動画生成ワークフローのComfyUIへNatuPyの軟組織物理シミュレーションを組み込むノード群です。生成パイプライン内で物理挙動を連携させたい用途に向いています。",
		mainQs: []string{
			"ComfyUI-NatuPyとは何ですか？",
			"ComfyUIに軟組織物理を組み込むノード群は？",
			"ComfyUI-NatuPyの役割を教えて",
			"東氏によるNatuPy連携ツールは何ですか？",
			"画像生成ワークフローとNatuPyを繋ぐ方法は？",
			"ComfyUI-NatuPyの用途を簡潔に説明して",
			"ComfyUIノードとしてNatuPyを使う利点は？",
			"ComfyUI-NatuPyの特徴をまとめて",
		},
		blindQs: []string{
			"ワークフロー統合向けのComfyUI-NatuPyとはどんなツールですか？",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicYure},
		keywords: []string{topicYure, "Go", kwTUI, kwAblation, "GBNF"},
		ragHint:  "yure OpenOPPAI エコシステム",
		answer:   "yureはNatuPyをPure Goへ移植した単一バイナリの2D TUI生体力学ワークベンチです。部品アブレーション、非線形共振スイープ、さらにローカルllama-server＋GBNF＋RAGによる実測連動解説を統合しています。",
		mainQs: []string{
			"yureとはどんなCLIツールですか？",
			"yureがPython依存ゼロで動く理由は？",
			"yureに搭載されている主要サブコマンドや機能は？",
			"yureで使えるアブレーションとは何ですか？",
			"yureのローカルLLM連携方式を教えて",
			"yureでGBNFとRAGを併用する目的は？",
			"2D TUIで側面断面や共振マップを見るツールは？",
			"yureの位置づけをOpenOPPAIの中で説明して",
		},
		blindQs: []string{
			"本CLIであるyureの技術構成と検証機能を要約してください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicEvolvedBra},
		keywords: []string{topicEvolvedBra, "過圧縮", "ブラ", "進化的探索"},
		ragHint:  "Evolved Bra OpenOPPAI エコシステム",
		answer:   "Evolved Braは、過度な圧縮（過圧縮）を避けながら揺れを効果的に抑えるブラ拘束条件を、進化的探索によって見つけ出すプロジェクトです。",
		mainQs: []string{
			"Evolved Braとはどんなプロジェクトですか？",
			"Evolved Braの最適化目標を教えて",
			"過圧縮を避けるブラ設計を探索する取り組みは？",
			"Evolved Braはどんな手法を使っていますか？",
			"Evolved Braにおける揺れ抑制と快適性のバランスは？",
			"Evolved Braの目的を簡潔に説明して",
			"支持具条件の進化的探索プロジェクト名は？",
			"Evolved BraをOpenOPPAIの文脈で紹介して",
		},
		blindQs: []string{
			"進化的アプローチを用いるEvolved Braの狙いを教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{topicTawawa},
		keywords: []string{topicTawawa, "非FEM", "リアルタイム"},
		ragHint:  "Tawawa Engine OpenOPPAI エコシステム",
		answer:   "Tawawa Engineは、有限要素法（FEM）蒸留系ではない非FEM系のリアルタイム軟組織シミュレーションエンジンです。",
		mainQs: []string{
			"Tawawa Engineとは何ですか？",
			"Tawawa EngineはFEMベースのモデルですか？",
			"非FEM系のリアルタイム軟組織エンジンを教えて",
			"Tawawa Engineの分類と特徴を説明して",
			"OpenOPPAIに含まれる非FEM系エンジンは？",
			"Tawawa EngineとFEM蒸留系モデルの立ち位置の違いは？",
			"Tawawa Engineの概要を短く教えて",
			"リアルタイム重視の非FEM実装を教えて",
		},
		blindQs: []string{
			"Tawawa EngineがFEM系実装とどう分類上異なるか教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{"Scurr 2009"},
		keywords: []string{"Scurr", "2009", "8の字", "トレッドミル"},
		ragHint:  "Scurr 2009 8の字",
		answer:   "Scurr et al. (2009, J. Appl. Biomech.)は、トレッドミル走行中における胸部の特徴的な8の字軌道（figure-of-eight trajectory）を報告した基礎生体力学論文です。",
		mainQs: []string{
			"Scurr 2009年の論文は何を報告していますか？",
			"8の字軌道を報告した学術論文を教えて",
			"Scurr et al. (2009)の掲載誌と知見は？",
			"トレッドミル走行時の軌道特徴を示した文献は？",
			"figure-of-eight trajectoryとはどの論文の知見？",
			"Scurr 2009はyureのどの可視化と関係しますか？",
			"走行中の胸部軌道を記述した2009年論文を説明して",
			"Scurr 2009の要点を簡潔に教えて",
		},
		blindQs: []string{
			"Scurr et al. (2009)が示した走行時軌道のポイントを教えてください",
		},
	},
	{
		category: encCatSingle,
		topics:   []string{"Zhou 2012"},
		keywords: []string{"Zhou", "2012", "蝶形", "多軸"},
		ragHint:  "Zhou 2012 蝶形",
		answer:   "Zhou et al. (2012, Textile Res. J.)は、蝶形軌道（butterfly-like trajectory）と、鉛直・内外側・前後の多軸成分が連成する挙動を報告した学術論文です。",
		mainQs: []string{
			"Zhou 2012年の論文は何を報告していますか？",
			"蝶形軌道を示した基礎生体力学文献は？",
			"Zhou et al. (2012)の掲載誌と内容は？",
			"多軸成分の連成挙動を報告した2012年論文を教えて",
			"butterfly-like trajectoryとはどの研究の知見？",
			"鉛直・内外側・前後の連成を議論した論文は？",
			"Zhou 2012の要点を簡潔にまとめて",
			"Zhou 2012年の研究成果を説明して",
		},
		blindQs: []string{
			"Zhou et al. (2012)の軌道研究で押さえるべき特徴を教えてください",
		},
	},
}

var encCompareItems = []encItem{
	{
		category: encCatComparison,
		topics:   []string{topicNatuPy, topicNatuRust},
		keywords: []string{topicNatuPy, topicNatuRust, kwRust, "200倍", "Python"},
		ragHint:  "NatuPy NatuRust 比較",
		answer:   "NatuPyはPython製の基準実装（約1 ms/frame・論文付き・MIT）で、NatuRustは同数式をRust移植して約200倍速（M2で約3 µs/step）に高速化した実装です。NatuRustにはPythonバインディングもあり、30人同時デモのような高負荷用途に向きます。",
		mainQs: []string{
			"NatuPyとNatuRustの違いを比較して",
			"NatuRustはNatuPyと数式が違うのですか？",
			"NatuPyとNatuRustは速度がどれくらい違いますか？",
			"基準実装と高速Rust移植の使い分けを教えて",
			"Python版とRust版のNatuPy系の差を説明して",
			"NatuPyからNatuRustへ切り替えるメリットは？",
		},
		blindQs: []string{
			"NatuPyとNatuRustの性能面・用途面の相違点を整理してください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicNatuPy, topicYure},
		keywords: []string{topicNatuPy, topicYure, "Go", kwTUI, kwAblation},
		ragHint:  "NatuPy yure 比較",
		answer:   "NatuPyがPythonの数値ライブラリ基準実装であるのに対し、yureは同数式をPure Goへ移植した単一バイナリの2D TUI生体力学ワークベンチです。yureでは部品アブレーション・共振スイープ・ローカルLLM解説をPython不要で実行できます。",
		mainQs: []string{
			"NatuPyとyureの違いを教えて",
			"yureをPure Goで作る意義は何ですか？",
			"PythonのNatuPyとGoのyureの役割分担は？",
			"yureはNatuPyより何が観察しやすいですか？",
			"NatuPyとyureの比較を簡潔にまとめて",
			"研究検証の観点でNatuPyとyureはどう違う？",
		},
		blindQs: []string{
			"NatuPyとyureの実装言語とワークフロー上の差を説明してください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicNatuRust, topicYure},
		keywords: []string{topicNatuRust, topicYure, "200倍", kwTUI, kwAblation},
		ragHint:  "NatuRust yure 比較",
		answer:   "NatuRustは30人同時デモもこなす約200倍速のRust計算ライブラリで、yureは2D TUI上での可視化・部品アブレーション・共振解析・ローカルLLM解説に特化したGo製CLIです。大量実行速度ならNatuRust、対話的な科学解剖ならyureが適しています。",
		mainQs: []string{
			"NatuRustとyureの違いを教えて",
			"NatuRustとyureはどちらを選ぶべきですか？",
			"高速計算のNatuRustとワークベンチのyureの比較は？",
			"NatuRustとyureの目的の違いを説明して",
			"GoのyureとRustのNatuRustの特徴を比較して",
			"NatuRustとyureをどう使い分けますか？",
		},
		blindQs: []string{
			"用途選定の視点からNatuRustとyureの違いを解説してください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicNatuRust, topicOpenOppai},
		keywords: []string{topicNatuRust, topicOpenOppai, kwWebAssembly, "ジェスチャー", "30人"},
		ragHint:  "NatuRust openoppai",
		answer:   "どちらもRustを活用しますが、NatuRustはNatuPy同数式の超高速エンジン（約3 µs/step・Python連携・30人同時デモ）です。一方openoppaiは2D軟体物理と手ジェスチャー認識、NatuPy 3D統合、WebAssemblyブラウザデモを特徴とします。",
		mainQs: []string{
			"NatuRustとopenoppaiの違いは？",
			"同じRust実装でもNatuRustとopenoppaiはどう違う？",
			"openoppaiとNatuRustの用途比較を教えて",
			"ブラウザデモ向きなのはNatuRustとopenoppaiのどちら？",
			"手ジェスチャーと30人同時デモの対応実装を整理して",
			"NatuRustとopenoppaiの特徴を並べて説明して",
		},
		blindQs: []string{
			"同じRust系であるNatuRustとopenoppaiの差別化点を教えてください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicFORM, topicNatuPy},
		keywords: []string{topicFORM, topicNatuPy, "Unity 6", "接触", "ライセンス未記載"},
		ragHint:  "FORM-SoftBody NatuPy",
		answer:   "NatuPyはMITライセンスのPython縮約モデルで自由運動の蒸留シミュレーションに特化しています。FORM-SoftBodyはUnity 6向けで事前計算FEM変形に加えて接触・押し込み・回弾に対応しますが、ライセンス未記載のため概要比較のみに留めます。",
		mainQs: []string{
			"FORM-SoftBodyとNatuPyの違いを比較して",
			"接触や押し込みが必要なときNatuPyとFORM-SoftBodyの差は？",
			"FORM-SoftBodyとNatuPyのライセンス条件の違いは？",
			"Unity向けとPython基準実装の違いを説明して",
			"NatuPyにないFORM-SoftBodyの特徴と制約は？",
			"FORM-SoftBodyとNatuPyのどちらをコード参照すべき？",
		},
		blindQs: []string{
			"NatuPyとFORM-SoftBodyの機能差およびライセンス上の差を教えてください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicSymplect3d, topicOpenOppai},
		keywords: []string{topicSymplect3d, topicOpenOppai, "NVIDIA GPU", "ギャザー", kwWebAssembly},
		ragHint:  "symplect3d openoppai",
		answer:   "symplect3dはNVIDIA GPU不要のRust 3D物理・レンダリングエンジンで、服のギャザーまで3D物理連動します。openoppaiは2D軟体＋手ジェスチャー認識＋NatuPy 3D統合とWebAssemblyブラウザデモを備える点が異なります。",
		mainQs: []string{
			"symplect3dとopenoppaiの違いを教えて",
			"服のギャザー連動とブラウザデモのどちらを重視すべき？",
			"symplect3dとopenoppaiの使い分けは？",
			"Rust製ツールとしてsymplect3dとopenoppaiを比較して",
			"GPU不要の3D描画と手ジェスチャー2D軟体の違いは？",
			"symplect3dとopenoppaiの得意領域を説明して",
		},
		blindQs: []string{
			"symplect3dとopenoppaiの設計方針の違いをまとめてください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicComfyUI, topicYure},
		keywords: []string{topicComfyUI, topicYure, "ノード", kwTUI, kwAblation},
		ragHint:  "ComfyUI-NatuPy yure",
		answer:   "ComfyUI-NatuPyは生成AIワークフローのComfyUIにNatuPy物理を組み込むノード群です。yureは2D TUIでFEM誤差・ストラップ張力・部品アブレーション・共振スイープを対話的に検証する科学ワークベンチです。",
		mainQs: []string{
			"ComfyUI-NatuPyとyureの違いは？",
			"生成ワークフロー用と解析TUI用の違いを教えて",
			"ComfyUI-NatuPyとyureはどう使い分けますか？",
			"ノード連携のComfyUI-NatuPyとGo CLIのyureを比較して",
			"物理学の検証に向くのはyureとComfyUI-NatuPyのどちら？",
			"ComfyUI-NatuPyとyureの役割分担を説明して",
		},
		blindQs: []string{
			"ComfyUI-NatuPyとyureの想定ユーザーと機能差を教えてください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{topicEvolvedBra, topicTawawa},
		keywords: []string{topicEvolvedBra, topicTawawa, "過圧縮", "進化的探索", "非FEM"},
		ragHint:  "Evolved Bra Tawawa Engine",
		answer:   "Evolved Braは過圧縮を避けつつ揺れを抑えるブラ拘束条件の進化的探索プロジェクトです。Tawawa Engineは非FEM系のリアルタイム軟組織シミュレーションエンジンであり、アプローチと目的が異なります。",
		mainQs: []string{
			"Evolved BraとTawawa Engineの違いを教えて",
			"拘束条件の探索と非FEMエンジンの比較をして",
			"Evolved BraとTawawa Engineの役割を整理して",
			"Tawawa EngineとEvolved Braは同じ系統ですか？",
			"Evolved BraとTawawa Engineの目的の違いは？",
			"ブラ設計最適化とリアルタイムエンジンの差を説明して",
		},
		blindQs: []string{
			"Evolved BraとTawawa Engineが解決しようとする課題の差を教えてください",
		},
	},
	{
		category: encCatComparison,
		topics:   []string{"Scurr 2009", "Zhou 2012"},
		keywords: []string{"Scurr", "2009", "Zhou", "2012", "8の字", "蝶形"},
		ragHint:  "Scurr 2009 Zhou 2012",
		answer:   "Scurr et al. (2009)はトレッドミル走行中の8の字軌道（figure-of-eight trajectory）を報告しました。Zhou et al. (2012)は蝶形軌道（butterfly-like trajectory）と鉛直・内外側・前後の多軸連成挙動を報告しており、多軸軌道理解を補完し合います。",
		mainQs: []string{
			"Scurr 2009とZhou 2012の軌道報告の違いは？",
			"8の字軌道と蝶形軌道はそれぞれ誰の論文ですか？",
			"Scurr 2009年とZhou 2012年の比較を教えて",
			"トレッドミル走行軌道と多軸連成研究の差を説明して",
			"Scurr et al. (2009)とZhou et al. (2012)を並べて解説して",
			"2つの基礎生体力学論文の特徴を比較して",
		},
		blindQs: []string{
			"Scurr 2009年論文とZhou 2012年論文の主な相違点を要約してください",
		},
	},
}

var encUseCaseItems = []encItem{
	{
		category: "use_case",
		topics:   []string{topicNatuRust, topicOpenOppai, topicFORM},
		keywords: []string{topicNatuRust, topicOpenOppai, topicFORM, "30人", kwWebAssembly, "Unity 6"},
		ragHint:  "NatuRust openoppai FORM-SoftBody",
		answer:   "30人規模の高速演算ならNatuRust、ブラウザのWebAssemblyデモ＋手ジェスチャー連携ならopenoppaiが適しています。Unity 6での接触・押し込み表現はFORM-SoftBodyが該当しますが、ライセンス未記載のため概要比較のみに留めます。",
		mainQs: []string{
			"30人同時・ブラウザデモ・Unity接触ではそれぞれ何を選ぶべき？",
			"用途別にNatuRust・openoppai・FORM-SoftBodyを選んで",
			"リアルタイムデモ制作に合うOpenOPPAI実装の選定基準は？",
			"多人数シミュレーションとWebデモで使うツールを教えて",
		},
		blindQs: []string{
			"実行環境（多人数/Web/Unity 6）に応じたOpenOPPAI実装の選び方を教えてください",
		},
	},
	{
		category: "use_case",
		topics:   []string{topicSymplect3d, topicComfyUI, topicYure},
		keywords: []string{topicSymplect3d, topicComfyUI, topicYure, "NVIDIA GPU", "ノード", kwTUI},
		ragHint:  "symplect3d ComfyUI-NatuPy yure",
		answer:   "NVIDIA GPU不要で服のギャザーまで3D連動するならsymplect3d、ComfyUIのワークフローへノードとして組み込むならComfyUI-NatuPy、Python不要の2D TUIでアブレーションやローカルLLM解説を行うならyureが最適です。",
		mainQs: []string{
			"GPU不要3D・ComfyUI連携・TUI物理検証のおすすめツールは？",
			"symplect3d・ComfyUI-NatuPy・yureの選定指針を教えて",
			"服のギャザー連動とノード連携と部品解剖の担当ツールは？",
			"OpenOPPAIの中で制作・検証用途別にツールを分類して",
		},
		blindQs: []string{
			"制作ワークフローと科学検証でsymplect3d/ComfyUI-NatuPy/yureをどう選びますか？",
		},
	},
	{
		category: "use_case",
		topics:   []string{topicNatuPy, topicEvolvedBra, topicTawawa},
		keywords: []string{topicNatuPy, topicEvolvedBra, topicTawawa, kwFEM, "過圧縮", "非FEM"},
		ragHint:  "NatuPy Evolved Bra Tawawa Engine",
		answer:   "論文付きのFEM蒸留基準モデルを検証するならNatuPy、過圧縮を避けるブラ設計を探索するならEvolved Bra、非FEMのリアルタイム表現を参照するならTawawa Engineが対応します。",
		mainQs: []string{
			"基準FEMモデル・ブラ設計探索・非FEMエンジンをそれぞれ教えて",
			"NatuPy・Evolved Bra・Tawawa Engineの用途の違いは？",
			"研究目的別にFEM蒸留系と進化的探索と非FEM系を使い分けるには？",
			"ブラ拘束の最適化と非FEMシミュレーションのプロジェクト名は？",
		},
		blindQs: []string{
			"FEM基準・拘束最適化・非FEM実行それぞれの該当プロジェクトを教えてください",
		},
	},
}

var encConstraintItems = []encItem{
	{
		category: encCatConstraint,
		topics:   []string{topicNatuPy, topicYure},
		keywords: []string{"100", "984.55", "sports", "DOUBTFUL", kwFEM},
		ragHint:  "離散 9 体積 sports doubtful",
		answer:   "NatuPy v0.1.0とyureは片側成人モデルの離散9体積（100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55 mL）のみを受け付け中間値は拒否します。また走行検証のsports条件はDOUBTFUL扱いであり、FEM検証結果は人体実測ではありません。",
		mainQs: []string{
			"離散9体積の一覧とスポーツブラ条件の注意点を教えて",
			"なぜ450mLなどの中間体積はエラーになるのですか？",
			"NatuPy v0.1.0でsports条件が要注意扱いなのはなぜ？",
			"対応体積の範囲と根拠レベル上の制約をまとめて",
		},
		blindQs: []string{
			"モデルが許容する体積制約とsports条件検証の注意点を教えてください",
		},
	},
	{
		category: encCatConstraint,
		topics:   []string{topicNatuPy, topicYure},
		keywords: []string{"AT_REST", "9.80665", "N3", "19点", "弦長"},
		ragHint:  "AT_REST N3 弦長 皮膚ひずみ",
		answer:   "静止時の胸郭駆動ベクトルはAT_REST = (0, -9.80665, 0, 0, 0, 0, 0, 0, 0)で、出力は2-5-5-5-2配列の19点（先端はN3）です。隣接マーカー間の距離変化は弦長変化であり、連続体皮膚ひずみの直接測定値ではありません。",
		mainQs: []string{
			"AT_RESTの値と19点ランドマーク構造を教えて",
			"点間距離変化はそのまま皮膚ひずみと呼べますか？",
			"静止時の駆動ベクトル定義と先端N3の意味を説明して",
			"yureで扱う弦長変化と連続体皮膚ひずみの違いは？",
		},
		blindQs: []string{
			"座標駆動の静止定義AT_RESTと19点距離指標の解釈注意点を教えてください",
		},
	},
	{
		category: encCatConstraint,
		topics:   []string{topicNatuPy, topicYure},
		keywords: []string{"PCA", "空間モード", "履歴", kwFEM, "人体"},
		ragHint:  "空間モード PCA 履歴 FEM",
		answer:   "19点×3軸の変位はPCA/SVDの上位3空間モードで大部分が説明でき、点間の位相差は小さいため差は主に振幅分布に現れます。履歴補正項は未学習走行への寄与が小さい非物理的回帰項で、全体の検証もFEM基準であり人体実測とは未比較です。",
		mainQs: []string{
			"空間モードPCAと履歴補正項の位置づけを教えて",
			"19点の動きに位相差は大きいですか？",
			"履歴回帰補正項は物理的なバネですか？",
			"FEM検証とin-vivo人体計測の境界について説明して",
		},
		blindQs: []string{
			"PCAモード構造と履歴補正項の性質、さらに人体計測未比較の前提を教えてください",
		},
	},
	{
		category: encCatConstraint,
		topics:   []string{topicNatuPy, topicYure},
		keywords: []string{kwFEM, "MODEL", "DOUBTFUL", "DOUBTFUL FEM + MODEL"},
		ragHint:  "Evidence Levels FEM MODEL DOUBTFUL",
		answer:   "根拠レベルは4種類あり、無改造で同梱FEMと比較されたケースがFEM、比較ペア外の予測や通常アブレーションがMODELです。元FEM品質に懸念があるケースはDOUBTFUL、さらにその改造比較はDOUBTFUL FEM + MODELと表示されます。",
		mainQs: []string{
			"FEM・MODEL・DOUBTFUL・DOUBTFUL FEM + MODELの4分類を教えて",
			"アブレーション時の根拠レベルはどう変わりますか？",
			"yureの根拠レベル定義を一覧で説明して",
			"DOUBTFUL FEM + MODELになる条件は何ですか？",
		},
		blindQs: []string{
			"4つのEvidence Levelがどの実験条件に付与されるか整理してください",
		},
	},
}

func encMeta(category string, item encItem) map[string]any {
	return map[string]any{
		metaCategory:   category,
		metaTopics:     item.topics,
		metaExpectedKW: item.keywords,
	}
}

func appendEncItems(items []encItem, main, blind []Record) ([]Record, []Record, error) {
	for _, item := range items {
		for _, q := range item.mainQs {
			chunks := ai.RetrieveTopK(q+" "+item.ragHint, 2)
			if len(chunks) == 0 {
				return nil, nil, fmt.Errorf("no RAG chunk matched encyclopedia query %q", q)
			}
			userPrompt := ai.FormatAskExplainPrompt(q, "", chunks)
			main = append(main, makeRecord(TaskEncyclopedia, ai.AskExplainSystemPrompt, userPrompt, item.answer, encMeta(item.category, item)))
		}
		for _, q := range item.blindQs {
			chunks := ai.RetrieveTopK(q+" "+item.ragHint, 2)
			if len(chunks) == 0 {
				return nil, nil, fmt.Errorf("no RAG chunk matched blind encyclopedia query %q", q)
			}
			userPrompt := ai.FormatAskExplainPrompt(q, "", chunks)
			blind = append(blind, makeRecord(TaskEncyclopedia, ai.AskExplainSystemPrompt, userPrompt, item.answer, encMeta(item.category, item)))
		}
	}
	return main, blind, nil
}

func appendEncParaphrases(rng *rand.Rand, main, blind []Record) ([]Record, []Record, error) {
	mainPrefixes := []string{"教えてください: ", "簡単に整理すると、", "初心者向けに、", "技術メモとして、", "要点を絞って、"}
	blindPrefixes := []string{"確認したいのですが、", "参考のため、"}

	allItems := make([]encItem, 0, len(encBaseItems)+len(encCompareItems)+len(encUseCaseItems)+len(encConstraintItems))
	allItems = append(allItems, encBaseItems...)
	allItems = append(allItems, encCompareItems...)
	allItems = append(allItems, encUseCaseItems...)
	allItems = append(allItems, encConstraintItems...)

	for _, item := range allItems {
		for k := range 7 {
			baseQ := item.mainQs[k%len(item.mainQs)]
			p := mainPrefixes[(k+rng.IntN(len(mainPrefixes)))%len(mainPrefixes)]
			q := p + baseQ
			chunks := ai.RetrieveTopK(q+" "+item.ragHint, 2)
			if len(chunks) == 0 {
				return nil, nil, fmt.Errorf("no RAG chunk matched paraphrase query %q", q)
			}
			main = append(main, makeRecord(TaskEncyclopedia, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(q, "", chunks), item.answer, encMeta(item.category+"_paraphrase", item)))
		}
		bp := blindPrefixes[rng.IntN(len(blindPrefixes))]
		qBlind := bp + item.blindQs[0]
		chunks := ai.RetrieveTopK(qBlind+" "+item.ragHint, 2)
		if len(chunks) == 0 {
			return nil, nil, fmt.Errorf("no RAG chunk matched blind paraphrase query %q", qBlind)
		}
		blind = append(blind, makeRecord(TaskEncyclopedia, ai.AskExplainSystemPrompt, ai.FormatAskExplainPrompt(qBlind, "", chunks), item.answer, encMeta(item.category+"_paraphrase", item)))
	}
	return main, blind, nil
}

func buildEncyclopedia(rng *rand.Rand) (main, blind []Record, err error) {
	main = []Record{}
	blind = []Record{}

	for _, group := range [][]encItem{encBaseItems, encCompareItems, encUseCaseItems, encConstraintItems} {
		main, blind, err = appendEncItems(group, main, blind)
		if err != nil {
			return nil, nil, err
		}
	}
	return appendEncParaphrases(rng, main, blind)
}
