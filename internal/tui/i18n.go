package tui

import (
	"fmt"

	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/updater"
)

const (
	colorInterp    = "177"
	hintTipOrbitEN = "Tip N3 trail"
)

func (m *LabModel) isEN() bool {
	return m.lang == config.LangEN
}

func (m *LabModel) tr(ja, en string) string {
	if m.isEN() {
		return en
	}
	return ja
}

func (m *LabModel) formatUpdateNotice(res updater.AutoUpdateResult) string {
	switch res.Status {
	case updater.AutoUpdateApplied:
		return m.tr(
			res.LatestVersion+" へ自動更新しました（次回起動から反映）",
			"Auto-updated to "+res.LatestVersion+" (restart to apply)",
		)
	case updater.AutoUpdateAvailable:
		return m.tr(
			"新バージョン "+res.LatestVersion+" あり — 'yure update' で更新",
			"New version "+res.LatestVersion+" available — run 'yure update'",
		)
	case updater.AutoUpdateNoop:
		return ""
	default:
		return ""
	}
}

func (m *LabModel) langDisplayValue() string {
	if m.isEN() {
		return "English"
	}
	return "日本語"
}

func (m *LabModel) condLabel(cond string) string {
	if !m.isEN() {
		return labCondLabel(cond)
	}
	switch cond {
	case physics.CondNone:
		return "No bra"
	case physics.CondBra:
		return "Bra"
	case physics.CondBikini:
		return "Bikini"
	case physics.CondSports:
		return "Sports bra"
	default:
		return cond
	}
}

func (m *LabModel) barCondLabel(cond string) string {
	if m.isEN() {
		switch cond {
		case physics.CondNone:
			return "None"
		case physics.CondBra:
			return "Bra"
		case physics.CondBikini:
			return "Bikini"
		case physics.CondSports:
			return "Sports"
		default:
			return cond
		}
	}
	switch cond {
	case physics.CondNone:
		return "ノーブラ"
	case physics.CondBra:
		return "ブラ"
	case physics.CondBikini:
		return "ビキニ"
	case physics.CondSports:
		return "スポブラ"
	default:
		return cond
	}
}

func (m *LabModel) barViewLabel() string {
	if m.mode == modeFreeSway {
		if m.freeSway != nil && m.freeSway.view == render.ViewMesh {
			return m.tr("正面格子", "Front Mesh")
		}
		return m.tr("側面断面", "Side Profile")
	}
	v := labViews[m.viewIdx]
	switch v.Mode {
	case render.ViewProfile:
		return m.tr("側面断面", "Side Profile")
	case render.ViewMesh:
		return m.tr("正面格子", "Front Mesh")
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return m.tr("側面軌道", "Side Orbit")
		case render.PlanePhase:
			return m.tr("位相図", "Phase Plot")
		case render.PlaneFront:
			return m.tr("正面軌道", "Front Orbit")
		default:
			return m.tr("正面軌道", "Front Orbit")
		}
	default:
		return m.tr("側面断面", "Side Profile")
	}
}

func (m *LabModel) barMotionLabel(motion physics.MotionPreset, compact bool) string {
	if !m.isEN() {
		if compact {
			switch motion {
			case physics.MotionRunFitted:
				return "走行(学)"
			case physics.MotionRunUnseen:
				return "走行(未)"
			case physics.MotionDance, physics.MotionSineY:
			}
		}
		return labMotionLabel(motion)
	}
	switch motion {
	case physics.MotionRunFitted:
		return "Run(fit)"
	case physics.MotionRunUnseen:
		return "Run(unseen)"
	case physics.MotionDance:
		return "Dance"
	case physics.MotionSineY:
		return "Sine"
	default:
		return string(motion)
	}
}

func (m *LabModel) motionLabel(motion physics.MotionPreset) string {
	if !m.isEN() {
		return labMotionLabel(motion)
	}
	switch motion {
	case physics.MotionRunFitted:
		return "Run (fitted)"
	case physics.MotionRunUnseen:
		return "Run (unseen)"
	case physics.MotionDance:
		return "Dance"
	case physics.MotionSineY:
		return "Sine wave"
	default:
		return string(motion)
	}
}

func (m *LabModel) viewLabel(v render.ViewSpec) string {
	if !m.isEN() {
		return labViewLabel(v)
	}
	switch v.Mode {
	case render.ViewProfile:
		return "Side Profile (Z-Y)"
	case render.ViewMesh:
		return "Front Mesh (X-Y)"
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return "Side Orbit (Z-Y)"
		case render.PlanePhase:
			return "Phase Plot (Y-Vy)"
		case render.PlaneFront:
			return "Front Orbit (X-Y)"
		default:
			return "Front Orbit (X-Y)"
		}
	default:
		return "Side Profile (Z-Y)"
	}
}

func (m *LabModel) viewOrientationHints(v render.ViewSpec) (longHint, medHint, shortHint string) {
	if !m.isEN() {
		return labViewOrientationHints(v)
	}
	switch v.Mode {
	case render.ViewProfile:
		return "Left line=chest wall | Right=+Z fwd | Up=+Y",
			"Chest wall left | +Z fwd | +Y up",
			"+Z fwd | +Y up"
	case render.ViewMesh:
		return "Front 19-pt mesh (left/right X, up/down Y)",
			"Front 19-pt mesh (X, Y)",
			"19-pt mesh (X,Y)"
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return "Tip N3 trail (+Z fwd, +Y up)", "Tip N3 (+Z,+Y)", hintTipOrbitEN
		case render.PlanePhase:
			return "Vertical Y vs Velocity Vy", "Y vs Vy", "Y x Vy"
		case render.PlaneFront:
			return "Tip N3 trail (left/right X, +Y up)", hintTipOrbitEN, hintTipOrbitEN
		default:
			return "Tip N3 trail (left/right X, +Y up)", hintTipOrbitEN, hintTipOrbitEN
		}
	default:
		return "Left line=chest wall | Right=+Z fwd | Up=+Y",
			"Chest wall left | +Z fwd | +Y up",
			"+Z fwd | +Y up"
	}
}

func (m *LabModel) lensLabel(l render.LensMode) string {
	if !m.isEN() {
		return labLensLabel(l)
	}
	switch l {
	case render.LensGarment:
		return "Garment"
	case render.LensFPS:
		return "FPS"
	case render.LensPhysBone:
		return "PhysBone"
	case render.LensAblation:
		return "Model Compare"
	default:
		return "Model Compare"
	}
}

func (m *LabModel) strapLabel(mode physics.StrapMode) string {
	if !m.isEN() {
		return labStrapLabel(mode)
	}
	switch mode {
	case physics.StrapFull:
		return "One-sided"
	case physics.StrapLinear:
		return "Linear spring"
	case physics.StrapOff:
		return "Off"
	default:
		return mode.String()
	}
}

func (m *LabModel) interpRangeLabel(lo, hi float64) string {
	return physics.FormatVolume(lo) + "–" + physics.FormatVolume(hi) + "mL"
}

func (m *LabModel) evidenceStatusText(compact bool) (text, color string) {
	ref, _ := m.compareRefTraceAndParts()
	if ref == nil {
		return m.tr("読込中", "Loading"), colorMuted
	}
	switch ref.Evidence {
	case physics.EvidenceFEM:
		if compact {
			return m.tr("FEM照合あり", "FEM Ref"), colorOK
		}
		return m.tr("FEM 照合あり", "FEM Verified"), colorOK
	case physics.EvidenceDoubtful, physics.EvidenceDoubtfulModel:
		if compact {
			return m.tr("要確認", "DOUBTFUL"), colorDanger
		}
		return m.tr("要確認（DOUBTFUL）", "DOUBTFUL"), colorDanger
	case physics.EvidenceInterpolated:
		rng := m.interpRangeLabel(ref.InterpLoML, ref.InterpHiML)
		if m.compareRefIsDoubtful(ref) {
			if compact {
				return "[INTERP/DOUBT]", colorDanger
			}
			return "[INTERP/DOUBT] (" + rng + ")", colorDanger
		}
		if compact {
			return m.tr("[補間]", "[INTERPOLATED]"), colorInterp
		}
		return m.tr("[補間 "+rng+"]", "[INTERPOLATED "+rng+"]"), colorInterp
	case physics.EvidenceModel:
		return m.modelEvidenceText(compact), colorWarn
	default:
		return m.modelEvidenceText(compact), colorWarn
	}
}

func (m *LabModel) modelEvidenceText(compact bool) string {
	if !m.hasActiveFEM() {
		if compact {
			return m.tr("モデル比較([f]FEM)", "Model([f]FEM)")
		}
		return m.tr("モデル比較中 ([f]でFEM照合へ)", "Model Compare ([f] FEM)")
	}
	if compact {
		return m.tr(labelModelCompare, "Model Compare")
	}
	return m.tr("モデル比較中（FEM 参照あり）", "Model Compare (FEM Ref avail)")
}

func (m *LabModel) labFigureOptions(colW, colH, colGap, primaryIdx int, statLabel string) render.LabFigureOptions {
	if !m.isEN() {
		return render.LabFigureOptions{
			View:         labViews[m.viewIdx],
			Cursor:       m.cursor,
			ColW:         colW,
			ColH:         colH,
			ColGap:       colGap,
			UseColor:     m.useColor,
			PrimaryIndex: primaryIdx,
			StatRowLabel: statLabel,
		}
	}
	return render.LabFigureOptions{
		View:          labViews[m.viewIdx],
		Cursor:        m.cursor,
		ColW:          colW,
		ColH:          colH,
		ColGap:        colGap,
		UseColor:      m.useColor,
		PrimaryIndex:  primaryIdx,
		RangeRowLabel: "Up / Down",
		PtPRowLabel:   "Range",
		StatRowLabel:  statLabel,
		RefTag:        "ref",
		FEMRefText:    "reference",
		AsymShortTag:  "Asym ",
	}
}

func (m *LabModel) labStripLabels(wide bool) render.LabStripLabels {
	if !m.isEN() {
		if wide {
			return render.LabStripLabels{
				TipLabel:         "先端N3の上下",
				StrapFmt:         "バネ張力 S%02d",
				InactiveStrapFmt: "ストラップ: 停止中 (%s)",
				LabelWidth:       14,
			}
		}
		return render.LabStripLabels{
			TipLabel:         "先端の上下",
			StrapFmt:         "張力 S%02d",
			InactiveStrapFmt: "ストラップ: 停止中 (%s)",
			LabelWidth:       11,
		}
	}
	if wide {
		return render.LabStripLabels{
			TipLabel:         "Tip N3 Y",
			StrapFmt:         "Strap S%02d",
			InactiveStrapFmt: "Straps: inactive (%s)",
			LabelWidth:       12,
		}
	}
	return render.LabStripLabels{
		TipLabel:         "Tip Y",
		StrapFmt:         "Strap S%02d",
		InactiveStrapFmt: "Straps: off (%s)",
		LabelWidth:       10,
	}
}

func (m *LabModel) inputPlaceholderText() string {
	return m.tr(inputPlaceholder, "Ask or control (e.g. switch to sports bra)")
}

func (m *LabModel) llmStatusBadge() (text, color string) {
	switch {
	case m.installActive:
		return m.tr("● 導入中", "● Installing"), colorInfo
	case m.llmWarming || m.aiLoading:
		return m.tr("● 読込中", "● Loading"), colorWarn
	case m.llmReady:
		return m.tr("● 準備完了", "● Ready"), colorOK
	default:
		return m.tr("● オフライン", "● Offline"), colorMuted
	}
}

func (m *LabModel) legendLines() []string {
	v := labViews[m.viewIdx]
	stripNote := m.tr(
		"白縦線 = 現在時刻 / 張力 .→#→@（赤＝強く引っ張って制動）",
		"Bar = time / Tension .→#→@ (red = strong braking)",
	)
	switch v.Mode {
	case render.ViewProfile:
		return []string{
			m.tr("点線 = 静止時の輪郭", "Dotted = rest outline"),
			m.tr("実線 = 現在の断面", "Solid  = live profile"),
			m.tr("＋   = 先端 (N3)", "+      = tip (N3)"),
			stripNote,
		}
	case render.ViewMesh:
		return []string{
			m.tr("点線 = 静止時の格子", "Dotted = rest lattice"),
			m.tr("実線 = 現在の 19 点格子", "Solid  = live 19-pt mesh"),
			m.tr("＋   = 先端 (N3)", "+      = tip (N3)"),
			stripNote,
		}
	case render.ViewOrbit:
		if v.Plane == render.PlanePhase {
			return []string{
				m.tr("横軸 = 上下変位 Y (mm)", "X-axis = disp Y (mm)"),
				m.tr("縦軸 = 上下速度 Vy (cm/s)", "Y-axis = vel Vy (cm/s)"),
				m.tr("＋   = 現在フレーム", "+      = current frame"),
				stripNote,
			}
		}
		return []string{
			m.tr("線   = 先端 (N3) の軌跡", "Line   = tip (N3) trail"),
			m.tr("濃色 = 直近の動き", "Bright = recent motion"),
			m.tr("＋   = 現在フレーム", "+      = current frame"),
			stripNote,
		}
	default:
		return []string{
			m.tr("点線 = 静止", "Dotted = rest"),
			m.tr("実線 = 現在", "Solid  = live"),
			m.tr("＋   = 先端 (N3)", "+      = tip (N3)"),
			stripNote,
		}
	}
}

func (m *LabModel) exampleQuestions() []string {
	if m.isEN() {
		return []string{
			"- switch to sports bra",
			"- set volume to 680mL",
			"- compare 30fps and 60fps",
		}
	}
	return []string{
		"・スポーツブラに替えて比較して",
		"・直線ばね版と何が違うの？",
		"・30fps と 60fps を比べて",
	}
}

func (m *LabModel) interpolatedNote() string {
	ref, _ := m.compareRefTraceAndParts()
	if ref == nil || !ref.Interpolated {
		return ""
	}
	rng := m.interpRangeLabel(ref.InterpLoML, ref.InterpHiML)
	if m.compareRefIsDoubtful(ref) {
		return m.tr(
			fmt.Sprintf("補間推定（%s から線形補間・隣接FEMに要確認[DOUBTFUL]あり）。\n[f] で最寄りの FEM 条件へ切替。", rng),
			fmt.Sprintf("Interpolated from %s\n(adjacent FEM endpoint is DOUBTFUL).\nPress [f] for a FEM case.", rng),
		)
	}
	return m.tr(
		fmt.Sprintf("補間推定（%s から線形補間・FEM 未検証）。\n[f] で最寄りの FEM 条件へ切替。", rng),
		fmt.Sprintf("Interpolated from %s\n(not FEM-verified).\nPress [f] for a FEM case.", rng),
	)
}

func (m *LabModel) noFEMHint() string {
	if m.active == nil {
		return m.tr(noFEMNote, "No FEM reference for this case; comparing models directly.")
	}
	if m.active.Interpolated {
		return m.interpolatedNote()
	}
	volStr := physics.FormatVolume(m.active.VolumeML)
	if _, hasRun := physics.LookupValidationMeta(m.active.VolumeML, m.active.Condition, physics.MotionRunFitted); hasRun {
		return m.tr(
			volStr+"mLは「ダンス」「走行」にFEM正解あり（[f]で切替）。",
			volStr+"mL has FEM refs for Dance & Run ([f] to jump).",
		)
	}
	return m.tr(
		volStr+"mLは「ダンス」にFEM正解あり（[f]で切替）。走行のFEM正解は400/743.54mL。",
		volStr+"mL has FEM ref for Dance ([f] to jump). Run FEM refs: 400/743.54mL.",
	)
}

func (m *LabModel) footerText(w int) string {
	switch m.focus {
	case focusInput:
		return m.tr(
			"Enter 送信   ↑↓ 履歴   Tab 図の操作へ   Ctrl+C 終了",
			"Enter Send  ↑↓ History  Tab Canvas  Ctrl+C Quit",
		)
	case focusCanvas:
		if m.mode == modeFreeSway {
			if w >= wideThreshold {
				return m.tr(
					"ドラッグ 引く/押す   クリック/i 衝撃   r 静止リセット   Space 停止/再開   Tab 入力へ   s 設定   ? ヘルプ   q 終了",
					"Drag Pull/Push  Click/i Pulse  r Reset  Space Pause/Run  Tab Input  s Settings  ? Help  q Quit",
				)
			}
			return m.tr(
				"ドラッグ 引く/押す  クリック/i 衝撃  r リセット  Space 停止  Tab 入力  q 終了",
				"Drag Pull/Push  Click/i Pulse  r Reset  Space Pause  Tab Input  s Set  q Quit",
			)
		}
		if w >= wideThreshold {
			return m.tr(
				"Space 再生/停止   ←→ コマ送り   Tab 入力へ   f FEM切替   s 設定   ? ヘルプ   q 終了",
				"Space Play/Pause  ←→ Step  Tab Input  f FEM  s Settings  ? Help  q Quit",
			)
		}
		return m.tr(
			"Space 再生/停止   ←→ コマ送り   Tab 入力へ   s 設定   ? ヘルプ   q 終了",
			"Space Play/Pause  ←→ Step  Tab Input  s Settings  ? Help  q Quit",
		)
	case focusSettings:
		return m.tr(
			"↑↓ 項目   ←→ 変更   +/- ±10mL   0 部品を標準へ   Esc/s 閉じる   Ctrl+C 終了",
			"↑↓ Item  ←→ Change  +/- ±10mL  0 Reset  Esc/s Close  Ctrl+C Quit",
		)
	case focusHelp:
		return m.tr("Esc / ? 閉じる   Ctrl+C 終了", "Esc / ? Close  Ctrl+C Quit")
	default:
		return ""
	}
}

func (m *LabModel) volumeBadgeSuffix(hasFEM bool) string {
	if m.mode == modeFreeSway {
		if _, _, interp := physics.InterpolationBounds(m.volumeML); interp {
			if m.freeSwayIsDoubtful() {
				return " [INTERP/DOUBT]"
			}
			return m.tr(" [補間]", " [INTERPOLATED]")
		}
		return ""
	}
	ref, _ := m.compareRefTraceAndParts()
	if ref != nil && ref.Interpolated {
		if m.compareRefIsDoubtful(ref) {
			return " [INTERP/DOUBT]"
		}
		return m.tr(" [補間]", " [INTERPOLATED]")
	}
	if _, ok := physics.IsDiscreteVolume(m.volumeML); !ok {
		return m.tr(" [補間]", " [INTERPOLATED]")
	}
	return femBadgeSuffix(hasFEM)
}

func (m *LabModel) helpOverlayLines() (title string, sections [][]string, tip string) {
	if !m.isEN() {
		return "yure lab ヘルプ・ショートカット一覧",
			[][]string{
				{
					"AI 入力欄フォーカス時（起動時デフォルト）",
					"  Enter 送信（入力欄に留まる）   ↑/↓ 履歴（下書き復元）",
					"  Tab   図の操作へ切替           Esc 回答待ち中止 / 図操作へ",
					"  空欄時: Space 再生/停止  ←/→ コマ送り（q でも終了しません）",
				},
				{
					"図の操作フォーカス時（基本 6 操作）",
					"  Space 再生/停止  ←/→ コマ送り  Tab 入力欄へ（Enter / : 可）",
					"  s 設定  ? ヘルプ  q 終了（Ctrl+C はどこでも終了）",
					"近道キー（図操作中）",
					"  w 図の種類   l 比べかた   v/V 体積   c 衣服   m 動き",
					"  g 19点マップ p ピン(P 解除) e 出力   [/] 速度  ,/. コマ送り",
					"  1-5 部品切替 0 標準リセット  a 設定の「モデルの部品」を開く",
					"  [f] FEM 正解データあり条件へ切替（ダンス ⇄ 走行）",
					"  PgUp/PgDn AI 回答スクロール  x / Esc 回答を閉じる",
					"  マウス: ヘッダー右上 [日本語] EN  クリック（または s 設定）で日英切替",
					"  自由揺れ: ドラッグで引っ張り・クリック/iで縦衝撃・←/→で水平衝撃・rで静止リセット",
				},
			},
			"日本語の質問は図操作中に入力しても自動で入力欄へ移ります"
	}
	return "yure lab Help & Shortcuts",
		[][]string{
			{
				"AI Input Focus (default on startup)",
				"  Enter Send (stays in input)   Up/Down History & draft",
				"  Tab   Switch to Canvas        Esc     Cancel AI / Canvas",
				"  Empty: Space Play/Pause  Left/Right Step ('q' types q)",
			},
			{
				"Canvas Focus (core controls)",
				"  Space Play/Pause  Left/Right Step  Tab Input (Enter/:)",
				"  s Settings  ? Help  q Quit (Ctrl+C quits anywhere)",
				"Shortcuts (on Canvas)",
				"  w View  l Lens  v/V Volume  c Condition  m Motion",
				"  g 19-pt map  p Pin (P clear)  e Export  [/] Speed  ,/. Step",
				"  1-5 Toggle parts  0 Reset  a Open model parts in Settings",
				"  [f] Jump to FEM-verified case (Dance <-> Run)",
				"  PgUp/PgDn Scroll AI  x / Esc Close AI response",
				"  Mouse: click [JA] EN  top-right (or s Settings) to switch lang",
				"  Free Sway: drag to pull, click/i pulse, Left/Right horiz., r reset to rest",
			},
		},
		"Setting volume uses +/- in Settings (s) for +/-10 mL interpolation"
}
