package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

type labMode int

const (
	modeCompare labMode = iota
	modeFreeSway
)

const (
	freeSwayHz             = 60.0
	freeSwayDT             = 1.0 / freeSwayHz
	freeSwayRingCap        = 240 // 4 seconds at 60 Hz
	freeSwayMaxAccelMS2    = 25.0
	freeSwayDragSmoothTau  = 0.04
	freeSwayImpulseSteps   = 6 // exactly 100 ms at 60 Hz
	freeSwayImpulseAmpMS2  = 20.0
	freeSwayClickThresh    = 2
	freeSwaySettleMM       = 1.0
	freeSwaySettleWin      = 24 // 0.40 s window
	freeSwayTrailCap       = 36
	freeSwayForcePerCol    = 2.5
	freeSwayForcePerRow    = 5.0
	freeSwayBodyFixed      = 7 // subheader + status + divider + 4 bottom rows
	freeSwayProfileSamples = 10
	freeSwayRibSamples     = 6
	femQualityDoubtful     = "doubtful"
)

var freeSpeeds = []float64{0.25, 0.5, 1.0}

type freeReleaseRecord struct {
	Valid         bool
	VolumeML      float64
	Condition     string
	PartsModified bool
	InputMagMS2   float64
	InputArrow    string
	IsImpulse     bool
	ElapsedSec    float64
	MaxUpMM       float64
	MaxDownMM     float64
	Settled       bool
	SettleSec     float64
	settleSteps   int
}

type freeSwayState struct {
	model         *physics.SwayModel
	restMM        [physics.NumPoints]physics.Vec3
	curDispMM     [physics.NumPoints]physics.Vec3
	curSurfMM     [physics.NumPoints]physics.Vec3
	curStraps     [physics.NumStraps]float64
	f1Hz          float64
	simTime       float64
	accumSec      float64
	view          render.ViewMode
	viewChanged   bool
	profileBounds [][][2]float64
	meshBounds    [][][2]float64

	tipY         []float64
	strapHistory [][physics.NumStraps]float64
	topStrapIdx  int
	topStrapPeak float64
	tipTrail     []physics.Vec3

	dragActive  bool
	dragMoved   bool
	dragStepped bool
	dragStartX  int
	dragStartY  int
	dragCurX    int
	dragCurY    int
	targetForce [3]float64
	curForce    [3]float64

	impulseActive bool
	impulseStep   int
	impulseAmp    float64
	impulseDir    [3]float64

	currentRec freeReleaseRecord
	prevRec    freeReleaseRecord
}

func forceNorm3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

var octantArrows = [8]string{"→", "↗", "↑", "↖", "←", "↙", "↓", "↘"}

func freeSwayForceArrow(view render.ViewMode, f [3]float64) string {
	h := f[2]
	if view == render.ViewMesh {
		h = f[0]
	}
	v := f[1]
	if math.Hypot(h, v) < 0.2 {
		return "·"
	}
	ang := math.Atan2(v, h) * 180.0 / math.Pi
	if ang < 0 {
		ang += 360.0
	}
	oct := int(math.Floor((ang+22.5)/45.0)) % 8
	return octantArrows[oct]
}

func freeSwayEnvelopeBounds(restMM [physics.NumPoints]physics.Vec3, volML float64) (profile, mesh [][][2]float64) {
	upMargin := max(55.0, 0.08*volML+20.0)
	downMargin := max(45.0, 0.05*volML+15.0)
	horizMargin := max(45.0, 0.05*volML+15.0)

	restProf := render.CatmullRom(render.SideProfileControlPoints(restMM, restMM), freeSwayProfileSamples)
	minZ, maxZ := restMM[physics.TipIndex][2], restMM[physics.TipIndex][2]
	minY, maxY := restMM[physics.TipIndex][1], restMM[physics.TipIndex][1]
	for _, p := range restProf {
		minZ = min(minZ, p[0])
		maxZ = max(maxZ, p[0])
		minY = min(minY, p[1])
		maxY = max(maxY, p[1])
	}
	profile = [][][2]float64{
		restProf,
		{
			{minZ - 10.0, minY - downMargin},
			{maxZ + horizMargin, maxY + upMargin},
		},
	}

	restMesh := make([][2]float64, physics.NumPoints)
	minX, maxX := restMM[0][0], restMM[0][0]
	mMinY, mMaxY := restMM[0][1], restMM[0][1]
	for i := range physics.NumPoints {
		restMesh[i] = [2]float64{restMM[i][0], restMM[i][1]}
		minX = min(minX, restMM[i][0])
		maxX = max(maxX, restMM[i][0])
		mMinY = min(mMinY, restMM[i][1])
		mMaxY = max(mMaxY, restMM[i][1])
	}
	mesh = [][][2]float64{
		restMesh,
		{
			{minX - horizMargin, mMinY - downMargin},
			{maxX + horizMargin, mMaxY + upMargin},
		},
	}
	return profile, mesh
}

func (m *LabModel) rebuildFreeSwayModel(keepDrag bool) error {
	if m.freeSway == nil {
		m.freeSway = &freeSwayState{
			view:         render.ViewProfile,
			tipY:         make([]float64, freeSwayRingCap),
			strapHistory: make([][physics.NumStraps]float64, freeSwayRingCap),
			topStrapIdx:  -1,
		}
	}
	fs := m.freeSway
	partsCopy := m.parts
	cond := physics.Conditions[m.condIdx]
	model, err := physics.NewSwayModel(physics.Options{
		VolumeML:  m.volumeML,
		Condition: cond,
		Adult:     true,
		Softness:  m.softness,
		Damping:   m.damping,
		Parts:     new(partsCopy),
	})
	if err != nil {
		return err
	}
	// Prime the fresh model with one rest step so dynamics integrate immediately on subsequent steps.
	if _, err := model.Step(freeSwayDT, physics.AtRest, 0.0); err != nil {
		return err
	}

	if fs.currentRec.Valid && fs.currentRec.Settled {
		fs.prevRec = fs.currentRec
	}
	fs.currentRec = freeReleaseRecord{}

	fs.model = model
	for i := range physics.NumPoints {
		fs.restMM[i] = physics.Vec3{
			model.Rest[i][0] * 1000.0,
			model.Rest[i][1] * 1000.0,
			model.Rest[i][2] * 1000.0,
		}
	}
	fs.curDispMM = [physics.NumPoints]physics.Vec3{}
	fs.curSurfMM = fs.restMM
	fs.curStraps = [physics.NumStraps]float64{}
	fs.simTime = 0
	fs.accumSec = 0
	fs.topStrapIdx = -1
	fs.topStrapPeak = 0
	fs.tipTrail = nil
	fs.impulseActive = false
	fs.impulseStep = 0
	fs.dragStepped = false
	fs.profileBounds, fs.meshBounds = freeSwayEnvelopeBounds(fs.restMM, m.volumeML)
	fs.tipY = make([]float64, freeSwayRingCap)
	fs.strapHistory = make([][physics.NumStraps]float64, freeSwayRingCap)

	fs.f1Hz = 0
	if freqs, nfErr := physics.NaturalFrequenciesWithParts(m.volumeML, cond, partsCopy, m.softness); nfErr == nil && len(freqs) > 0 {
		fs.f1Hz = freqs[0]
	}

	if !keepDrag {
		fs.dragActive = false
		fs.dragMoved = false
		fs.targetForce = [3]float64{}
		fs.curForce = [3]float64{}
	}
	return nil
}

func (m *LabModel) invalidateInFlightAI() {
	m.cancelAICtx()
	m.aiReqID++
	m.aiLoading = false
	m.aiStartedAt = time.Time{}
	m.aiStatus = ""
}

func (m *LabModel) enterFreeSway() {
	m.enterFreeSwayWithCancel(true)
}

func (m *LabModel) enterFreeSwayFromAI() {
	m.enterFreeSwayWithCancel(false)
}

func (m *LabModel) enterFreeSwayWithCancel(cancelAI bool) {
	if m.mode == modeFreeSway {
		return
	}
	if cancelAI {
		m.closeAI()
	}
	m.comparePlaying = m.playing
	m.playing = true
	m.lastTick = time.Time{}

	view := render.ViewProfile
	curView := labViews[m.viewIdx]
	if curView.Mode == render.ViewMesh || (curView.Mode == render.ViewOrbit && curView.Plane == render.PlaneFront) {
		view = render.ViewMesh
	}
	m.mode = modeFreeSway
	if m.freeSway == nil {
		m.freeSway = &freeSwayState{topStrapIdx: -1}
	}
	m.freeSway.view = view
	m.freeSway.viewChanged = false
	if err := m.rebuildFreeSwayModel(false); err != nil {
		m.setStatusError(m.tr("計算エラー: ", "Simulation error: ") + err.Error())
		return
	}
	m.setStatus(m.tr("自由揺れモードに切り替えました（ドラッグで引っ張り・クリックで衝撃）。", "Switched to Free Sway mode (drag to pull, click for impulse)."))
}

func (m *LabModel) enterCompare() {
	m.enterCompareWithCancel(true)
}

func (m *LabModel) enterCompareFromAI() {
	m.enterCompareWithCancel(false)
}

func (m *LabModel) enterCompareWithCancel(cancelAI bool) {
	if m.mode == modeCompare {
		return
	}
	if cancelAI {
		m.closeAI()
	}
	m.releaseDrag(false)
	if m.freeSway != nil && m.freeSway.viewChanged {
		if m.freeSway.view == render.ViewMesh {
			m.viewIdx = 1
		} else {
			m.viewIdx = 0
		}
	}
	m.playing = m.comparePlaying
	m.lastTick = time.Time{}
	m.mode = modeCompare
	m.setStatus(m.tr("比較モードに戻りました。", "Switched back to Compare mode."))
}

func (m *LabModel) resetFreeSwayToRest() {
	if m.mode != modeFreeSway {
		return
	}
	if err := m.rebuildFreeSwayModel(false); err != nil {
		m.setStatusError(m.tr("計算エラー: ", "Simulation error: ") + err.Error())
		return
	}
	m.setStatus(m.tr("静止状態にリセットしました", "Reset to rest"))
}

func (m *LabModel) toggleFreeSwayView() {
	if m.freeSway == nil {
		return
	}
	if m.freeSway.view == render.ViewMesh {
		m.freeSway.view = render.ViewProfile
	} else {
		m.freeSway.view = render.ViewMesh
	}
	m.freeSway.viewChanged = true
	m.setStatus(m.tr("図: ", "View: ") + m.barViewLabel())
}

func (fs *freeSwayState) beginReleaseRecord(volML float64, cond string, partsModified bool, force [3]float64, isImpulse bool) {
	if fs.currentRec.Valid {
		fs.prevRec = fs.currentRec
	}
	rec := freeReleaseRecord{
		Valid:         true,
		VolumeML:      volML,
		Condition:     cond,
		PartsModified: partsModified,
		InputMagMS2:   forceNorm3(force),
		InputArrow:    freeSwayForceArrow(fs.view, force),
		IsImpulse:     isImpulse,
	}
	if !isImpulse {
		tipY := fs.curDispMM[physics.TipIndex][1]
		rec.MaxUpMM = max(0.0, tipY)
		rec.MaxDownMM = min(0.0, tipY)
	}
	fs.currentRec = rec
}

func (fs *freeSwayState) updateReleaseRecord(tipDisp physics.Vec3, applyingImpulse bool) {
	rec := &fs.currentRec
	if !rec.Valid {
		return
	}
	rec.MaxUpMM = max(rec.MaxUpMM, tipDisp[1])
	rec.MaxDownMM = min(rec.MaxDownMM, tipDisp[1])
	if applyingImpulse {
		rec.settleSteps = 0
		return
	}
	rec.ElapsedSec += freeSwayDT
	if rec.Settled {
		return
	}
	norm3 := math.Sqrt(tipDisp[0]*tipDisp[0] + tipDisp[1]*tipDisp[1] + tipDisp[2]*tipDisp[2])
	if norm3 < freeSwaySettleMM {
		rec.settleSteps++
		if rec.settleSteps >= freeSwaySettleWin {
			rec.Settled = true
			rec.SettleSec = max(0.0, rec.ElapsedSec-float64(freeSwaySettleWin)*freeSwayDT)
		}
		return
	}
	rec.settleSteps = 0
}

func (m *LabModel) triggerFreeSwayImpulse(dir [3]float64) {
	if m.freeSway == nil {
		return
	}
	fs := m.freeSway
	n := forceNorm3(dir)
	if n < 1e-9 {
		dir = [3]float64{0, 1, 0}
	} else {
		dir = [3]float64{dir[0] / n, dir[1] / n, dir[2] / n}
	}
	fs.impulseActive = true
	fs.impulseStep = 0
	fs.impulseAmp = freeSwayImpulseAmpMS2
	fs.impulseDir = dir
	fs.beginReleaseRecord(
		m.volumeML,
		physics.Conditions[m.condIdx],
		m.parts != physics.DefaultParts(),
		[3]float64{dir[0] * freeSwayImpulseAmpMS2, dir[1] * freeSwayImpulseAmpMS2, dir[2] * freeSwayImpulseAmpMS2},
		true,
	)
}

func (fs *freeSwayState) stepPhysicsOnce() error {
	if fs.model == nil {
		return nil
	}
	var force [3]float64
	appliedDrag := false
	applyingImpulse := false
	switch {
	case fs.dragActive && fs.dragMoved:
		alpha := min(1.0, freeSwayDT/freeSwayDragSmoothTau)
		for i := range 3 {
			fs.curForce[i] += (fs.targetForce[i] - fs.curForce[i]) * alpha
		}
		force = fs.curForce
		appliedDrag = true
	case fs.impulseActive:
		applyingImpulse = true
		phase := (float64(fs.impulseStep) + 0.5) / float64(freeSwayImpulseSteps)
		env := fs.impulseAmp * math.Sin(math.Pi*phase)
		force = [3]float64{fs.impulseDir[0] * env, fs.impulseDir[1] * env, fs.impulseDir[2] * env}
		fs.curForce = force
		fs.impulseStep++
		if fs.impulseStep >= freeSwayImpulseSteps {
			fs.impulseActive = false
			fs.impulseStep = 0
		}
	default:
		fs.curForce = [3]float64{}
	}

	// Verified sign: specific force drive[i] = AtRest[i] + force[i] yields positive N3 displacement along +x, +y, +z.
	drive := physics.AtRest
	drive[0] += force[0]
	drive[1] += force[1]
	drive[2] += force[2]

	disp, err := fs.model.Step(freeSwayDT, drive, 0.0)
	if err != nil {
		return err
	}
	if appliedDrag {
		fs.dragStepped = true
	}
	for p := range physics.NumPoints {
		fs.curDispMM[p] = physics.Vec3{disp[p][0] * 1000.0, disp[p][1] * 1000.0, disp[p][2] * 1000.0}
		fs.curSurfMM[p] = physics.Vec3{
			fs.restMM[p][0] + fs.curDispMM[p][0],
			fs.restMM[p][1] + fs.curDispMM[p][1],
			fs.restMM[p][2] + fs.curDispMM[p][2],
		}
	}
	fs.curStraps = fs.model.StrapTensions()
	fs.simTime += freeSwayDT
	fs.recordRingSample()
	if !fs.dragActive {
		fs.updateReleaseRecord(fs.curDispMM[physics.TipIndex], applyingImpulse)
	}
	return nil
}

func (fs *freeSwayState) hasActiveStrap() bool {
	return fs != nil && fs.topStrapIdx >= 0 && fs.topStrapPeak > 1e-6
}

func (fs *freeSwayState) recordRingSample() {
	tipYMM := fs.curDispMM[physics.TipIndex][1]
	copy(fs.tipY, fs.tipY[1:])
	fs.tipY[freeSwayRingCap-1] = tipYMM

	copy(fs.strapHistory, fs.strapHistory[1:])
	fs.strapHistory[freeSwayRingCap-1] = fs.curStraps

	topIdx := -1
	topVal := 0.0
	for _, sample := range fs.strapHistory {
		for s := range physics.NumStraps {
			if sample[s] > topVal {
				topVal = sample[s]
				topIdx = s
			}
		}
	}
	fs.topStrapIdx = topIdx
	fs.topStrapPeak = topVal

	fs.tipTrail = append(fs.tipTrail, fs.curSurfMM[physics.TipIndex])
	if len(fs.tipTrail) > freeSwayTrailCap {
		fs.tipTrail = fs.tipTrail[len(fs.tipTrail)-freeSwayTrailCap:]
	}
}

func (m *LabModel) stepFreeSwayElapsed(elapsed float64) {
	if !m.playing || m.freeSway == nil {
		return
	}
	fs := m.freeSway
	fs.accumSec += elapsed * freeSpeeds[m.freeSpeedIdx]
	maxSteps := 4
	steps := 0
	for fs.accumSec >= freeSwayDT && steps < maxSteps {
		if err := fs.stepPhysicsOnce(); err != nil {
			m.setStatusError(m.tr("計算エラー: ", "Simulation error: ") + err.Error())
			fs.accumSec = 0
			return
		}
		fs.accumSec -= freeSwayDT
		steps++
	}
	if steps == maxSteps && fs.accumSec > freeSwayDT {
		fs.accumSec = 0
	}
}

func (m *LabModel) freeSwayCanvasRect(w, h int) (x0, y0, x1, y1 int) {
	leftW := w
	if w >= wideThreshold {
		leftW, _ = m.widePaneWidths(w)
	}
	bodyH := max(6, h-labFixedChrome)
	canvasH := max(4, bodyH-freeSwayBodyFixed)
	y0 = 3 // header + control bar + subheader
	y1 = min(max(y0, h-3), y0+canvasH)
	return 0, y0, leftW, y1
}

func clampForce2D(fh, fv float64) (ch, cv float64) {
	mag := math.Hypot(fh, fv)
	if mag > freeSwayMaxAccelMS2 {
		scale := freeSwayMaxAccelMS2 / mag
		return fh * scale, fv * scale
	}
	return fh, fv
}

func (fs *freeSwayState) updateDragForceFromCells() {
	dx := float64(fs.dragCurX - fs.dragStartX)
	dy := float64(fs.dragStartY - fs.dragCurY) // terminal Y grows downward; dragging up is +Y
	fh, fv := clampForce2D(dx*freeSwayForcePerCol, dy*freeSwayForcePerRow)
	if fs.view == render.ViewMesh {
		fs.targetForce = [3]float64{fh, fv, 0}
	} else {
		fs.targetForce = [3]float64{0, fv, fh}
	}
}

func (m *LabModel) freeSwayMouseDown(x, y int) bool {
	if m.freeSway == nil {
		return false
	}
	w, h := m.termSize()
	x0, y0, x1, y1 := m.freeSwayCanvasRect(w, h)
	if x < x0 || x >= x1 || y < y0 || y >= y1 {
		return false
	}
	fs := m.freeSway
	fs.dragActive = true
	fs.dragMoved = false
	fs.dragStepped = false
	fs.dragStartX = x
	fs.dragStartY = y
	fs.dragCurX = x
	fs.dragCurY = y
	fs.targetForce = [3]float64{}
	return true
}

func (m *LabModel) freeSwayMouseMotion(x, y int, button tea.MouseButton) {
	if m.freeSway == nil || !m.freeSway.dragActive {
		return
	}
	if button == tea.MouseNone {
		m.releaseDrag(false)
		return
	}
	fs := m.freeSway
	fs.dragCurX = x
	fs.dragCurY = y
	dx := x - fs.dragStartX
	dy := y - fs.dragStartY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx >= freeSwayClickThresh || dy >= freeSwayClickThresh {
		fs.dragMoved = true
		fs.impulseActive = false
		fs.impulseStep = 0
	}
	if fs.dragMoved {
		fs.updateDragForceFromCells()
	}
}

func (m *LabModel) freeSwayMouseUp(x, y int, button tea.MouseButton) {
	if m.freeSway == nil || !m.freeSway.dragActive {
		return
	}
	if button != tea.MouseLeft && button != tea.MouseNone {
		return
	}
	fs := m.freeSway
	w, h := m.termSize()
	x0, y0, x1, y1 := m.freeSwayCanvasRect(w, h)
	inCanvas := x >= x0 && x < x1 && y >= y0 && y < y1
	dx := x - fs.dragStartX
	dy := y - fs.dragStartY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	allowClick := !fs.dragMoved && inCanvas && dx < freeSwayClickThresh && dy < freeSwayClickThresh
	m.releaseDrag(allowClick)
}

func (m *LabModel) releaseDrag(allowClick bool) {
	if m.freeSway == nil || !m.freeSway.dragActive {
		return
	}
	fs := m.freeSway
	moved := fs.dragMoved
	stepped := fs.dragStepped
	if moved && !stepped && m.playing {
		if err := fs.stepPhysicsOnce(); err != nil {
			m.setStatusError(m.tr("計算エラー: ", "Simulation error: ") + err.Error())
		} else {
			stepped = fs.dragStepped
		}
	}
	heldForce := fs.curForce
	if forceNorm3(heldForce) < 0.5 {
		heldForce = fs.targetForce
	}
	fs.dragActive = false
	fs.dragMoved = false
	fs.dragStepped = false
	fs.targetForce = [3]float64{}
	fs.curForce = [3]float64{}

	if moved {
		if stepped {
			fs.beginReleaseRecord(
				m.volumeML,
				physics.Conditions[m.condIdx],
				m.parts != physics.DefaultParts(),
				heldForce,
				false,
			)
		}
		return
	}
	if allowClick {
		m.triggerFreeSwayImpulse([3]float64{0, 1, 0})
	}
}

func freeSwayEndpointDoubtful(volML float64, cond string) bool {
	lo, hi, ok := physics.InterpolationBounds(volML)
	if !ok {
		return false
	}
	for _, endVol := range []float64{lo, hi} {
		if meta, found := physics.LookupValidationMeta(endVol, cond, physics.MotionRunFitted); found && meta.FEMQuality == femQualityDoubtful {
			return true
		}
	}
	return false
}

func (m *LabModel) freeSwayIsDoubtful() bool {
	return freeSwayEndpointDoubtful(m.volumeML, physics.Conditions[m.condIdx])
}

func (m *LabModel) freeSwayEvidenceStatusText(compact bool) (text, color string) {
	if lo, hi, interp := physics.InterpolationBounds(m.volumeML); interp {
		rng := m.interpRangeLabel(lo, hi)
		if m.freeSwayIsDoubtful() {
			if compact {
				return "[INTERP/DOUBT]", colorDanger
			}
			return "[INTERP/DOUBT] (" + rng + ")", colorDanger
		}
		if compact {
			return m.tr("[補間]", "[INTERPOLATED]"), colorInterp
		}
		return m.tr("[補間 "+rng+"]", "[INTERPOLATED "+rng+"]"), colorInterp
	}
	if compact {
		return m.tr("モデル予測(FEMなし)", "Model est."), colorWarn
	}
	return m.tr("モデル予測（FEM照合なし）", "Model estimate"), colorWarn
}

func clampArrowEndpoints(x0, y0, x1, y1, wDots, hDots int) (cx0, cy0, cx1, cy1 int) {
	minX := 2.0
	maxX := float64(max(2, wDots-3))
	minY := 2.0
	maxY := float64(max(2, hDots-3))

	fx0 := min(max(float64(x0), minX), maxX)
	fy0 := min(max(float64(y0), minY), maxY)
	dx := float64(x1) - fx0
	dy := float64(y1) - fy0
	rawLen := math.Hypot(dx, dy)
	if rawLen < 1e-6 {
		return int(math.Round(fx0)), int(math.Round(fy0)), int(math.Round(fx0)), int(math.Round(fy0))
	}
	t := 1.0
	if dx > 0 {
		t = min(t, (maxX-fx0)/dx)
	} else if dx < 0 {
		t = min(t, (minX-fx0)/dx)
	}
	if dy > 0 {
		t = min(t, (maxY-fy0)/dy)
	} else if dy < 0 {
		t = min(t, (minY-fy0)/dy)
	}
	t = max(0.0, t)
	fx1 := fx0 + dx*t
	fy1 := fy0 + dy*t
	if math.Hypot(fx1-fx0, fy1-fy0) < 6.0 {
		ux, uy := dx/rawLen, dy/rawLen
		back := min(8.0, rawLen)
		fx0 = min(max(fx1-ux*back, minX), maxX)
		fy0 = min(max(fy1-uy*back, minY), maxY)
	}
	return int(math.Round(fx0)), int(math.Round(fy0)), int(math.Round(fx1)), int(math.Round(fy1))
}

func drawFreeSwayVector(cv *render.BrailleCanvas, vp render.Viewport, fs *freeSwayState) {
	f := fs.targetForce
	mag := forceNorm3(f)
	if !fs.dragActive || !fs.dragMoved || mag < 0.2 {
		return
	}
	tip := fs.curSurfMM[physics.TipIndex]
	fh, tx := f[2], tip[2]
	if fs.view == render.ViewMesh {
		fh, tx = f[0], tip[0]
	}
	fv, ty := f[1], tip[1]
	scaleMM := 2.2
	ex := tx + fh*scaleMM
	ey := ty + fv*scaleMM
	x0, y0 := vp.ToDot(tx, ty)
	x1, y1 := vp.ToDot(ex, ey)
	x0, y0, x1, y1 = clampArrowEndpoints(x0, y0, x1, y1, cv.WidthDots(), cv.HeightDots())
	cv.DrawLine(x0, y0, x1, y1, render.ColorAmber, 9)

	// Draw a compact arrowhead at the force tip.
	ang := math.Atan2(float64(y0-y1), float64(x1-x0))
	for _, da := range []float64{2.5, -2.5} {
		hx := min(max(0, x1+int(math.Round(4.0*math.Cos(ang+da)))), cv.WidthDots()-1)
		hy := min(max(0, y1-int(math.Round(4.0*math.Sin(ang+da)))), cv.HeightDots()-1)
		cv.DrawLine(x1, y1, hx, hy, render.ColorAmber, 9)
	}
}

func (m *LabModel) renderFreeSwayCanvas(canvasW, canvasH int) (rows []string, mmPerDot float64) {
	fs := m.freeSway
	cv := render.NewBrailleCanvas(canvasW, canvasH)
	if fs == nil {
		return cv.RenderLines(m.useColor), 1.0
	}
	var vp render.Viewport
	if fs.view == render.ViewMesh {
		vp = render.FitBoundsViewport(canvasW, canvasH, false, fs.meshBounds...)
		render.DrawFrontMesh(cv, vp, fs.restMM, render.ColorDim, 2, true)
		for i := 1; i < len(fs.tipTrail); i++ {
			x0, y0 := vp.ToDot(fs.tipTrail[i-1][0], fs.tipTrail[i-1][1])
			x1, y1 := vp.ToDot(fs.tipTrail[i][0], fs.tipTrail[i][1])
			cv.DrawLine(x0, y0, x1, y1, render.ColorDim, 2)
		}
		render.DrawFrontMesh(cv, vp, fs.curSurfMM, render.ColorCyan, 6, false)
		nx, ny := vp.ToDot(fs.curSurfMM[physics.TipIndex][0], fs.curSurfMM[physics.TipIndex][1])
		cv.DrawCross(nx, ny, render.ColorWhite, 10)
	} else {
		vp = render.FitBoundsViewport(canvasW, canvasH, false, fs.profileBounds...)
		wallX, _ := vp.ToDot(render.ChestWallZ(fs.restMM), 0)
		for y := 0; y < cv.HeightDots(); y += 2 {
			cv.SetDot(wallX, y, render.ColorGrid, 1)
		}
		_, restTipY := vp.ToDot(0, fs.restMM[physics.TipIndex][1])
		for x := wallX; x < cv.WidthDots(); x += 4 {
			cv.SetDot(x, restTipY, render.ColorGrid, 1)
		}
		restCurve := render.CatmullRom(render.SideProfileControlPoints(fs.restMM, fs.restMM), freeSwayProfileSamples)
		cv.DrawDashedPolyline(splashDots(vp, restCurve), 3, render.ColorDim, 2)
		for i := 1; i < len(fs.tipTrail); i++ {
			x0, y0 := vp.ToDot(fs.tipTrail[i-1][2], fs.tipTrail[i-1][1])
			x1, y1 := vp.ToDot(fs.tipTrail[i][2], fs.tipTrail[i][1])
			cv.DrawLine(x0, y0, x1, y1, render.ColorDim, 2)
		}
		rib := render.CatmullRom(render.SecondaryRibControlPoints(fs.curSurfMM), freeSwayRibSamples)
		cv.DrawDashedPolyline(splashDots(vp, rib), 3, render.ColorDim, 3)
		curve := render.CatmullRom(render.SideProfileControlPoints(fs.restMM, fs.curSurfMM), freeSwayProfileSamples)
		cv.DrawPolyline(splashDots(vp, curve), render.ColorCyan, 6)
		nx, ny := vp.ToDot(fs.curSurfMM[physics.TipIndex][2], fs.curSurfMM[physics.TipIndex][1])
		cv.DrawCross(nx, ny, render.ColorWhite, 10)
	}
	drawFreeSwayVector(cv, vp, fs)
	return cv.RenderLines(m.useColor), vp.MMPerDot
}

func (m *LabModel) renderFreeSwaySubheader(paneW int, mmPerDot float64) string {
	scale := fmt.Sprintf("%.2f mm/dot", mmPerDot)
	fullNote := m.tr(
		"仮想外力（胸郭駆動近似・局所接触FEMではありません）",
		"Virtual force (thorax-drive approx., not contact FEM)",
	)
	shortNote := m.tr(
		"仮想外力（胸郭駆動近似・非接触FEM）",
		"Virtual force (thorax approx., not contact FEM)",
	)
	maxNote := max(4, paneW-lipgloss.Width(scale)-2)
	note := pickColLabel(maxNote, fullNote, shortNote)
	note = truncateLine(note, maxNote)
	gap := max(1, paneW-lipgloss.Width(note)-lipgloss.Width(scale))
	return m.styleLine(colorMuted, truncateLine(note+strings.Repeat(" ", gap)+scale, paneW))
}

func (m *LabModel) freeSwayLiveStatusText(paneW int) (text, color string) {
	fs := m.freeSway
	if fs == nil {
		return "", colorMuted
	}
	tip := fs.curDispMM[physics.TipIndex]
	if fs.dragActive && fs.dragMoved {
		f := fs.targetForce
		mag := forceNorm3(f)
		arrow := freeSwayForceArrow(fs.view, f)
		hLabel := m.tr("前", "fwd")
		hForce := f[2]
		hDisp := tip[2]
		if fs.view == render.ViewMesh {
			hLabel = m.tr("横", "lat")
			hForce = f[0]
			hDisp = tip[0]
		}
		long := fmt.Sprintf(
			m.tr("引っ張り中 %s %.1f m/s²（上 %.1f・%s %.1f）  先端 上 %+.1f %s %+.1f mm",
				"Pulling %s %.1f m/s² (up %.1f, %s %.1f)  Tip up %+.1f %s %+.1f mm"),
			arrow, mag, f[1], hLabel, hForce, tip[1], hLabel, hDisp,
		)
		var short string
		if m.isEN() {
			short = fmt.Sprintf("Pull %s %.1f m/s²  Tip %+.1f %s%+.1fmm", arrow, mag, tip[1], hLabel, hDisp)
		} else {
			short = fmt.Sprintf("牽引 %s %.1f m/s²  先端 上%+.1f %s%+.1fmm", arrow, mag, tip[1], hLabel, hDisp)
		}
		return pickColLabel(paneW, long, short), colorWarn
	}
	if fs.currentRec.Valid || fs.impulseActive {
		strapTag := "—"
		switch {
		case m.parts.Strap != physics.StrapFull:
			strapTag = m.parts.Strap.String()
		case fs.hasActiveStrap():
			strapTag = fmt.Sprintf("S%02d", fs.topStrapIdx+1)
		}
		elapsed := fs.currentRec.ElapsedSec
		long := fmt.Sprintf(
			m.tr("自由揺れ %.2f s  先端 上 %+.1f mm  最大張力 %s",
				"Free sway %.2f s  Tip Y %+.1f mm  Peak strap %s"),
			elapsed, tip[1], strapTag,
		)
		short := fmt.Sprintf(
			m.tr("自由揺れ %.2fs  先端 %+.1fmm  %s",
				"Sway %.2fs  Y %+.1fmm  %s"),
			elapsed, tip[1], strapTag,
		)
		return pickColLabel(paneW, long, short), colorOK
	}
	long := m.tr(
		"キャンバス内をドラッグして引っ張り・離すと自由減衰（クリックまたは i で縦衝撃）",
		"Drag inside canvas to pull and release (click or press i for vertical impulse)",
	)
	short := m.tr(
		"ドラッグで引っ張り・クリック/iで衝撃",
		"Drag to pull · click/i impulse",
	)
	return pickColLabel(paneW, long, short), colorMuted
}

func (m *LabModel) renderFreeSwayWaveform(paneW int, wide bool) []string {
	fs := m.freeSway
	labelW := 11
	tipLabel := m.tr("先端 Y", "Tip Y")
	strapLabelFmt := m.tr("張力 S%02d", "Top S%02d")
	strapEmptyLabel := m.tr("張力 —", "Top —")
	if wide {
		labelW = 14
		tipLabel = m.tr("先端の上下", "Tip N3 Y")
		strapLabelFmt = m.tr("最大張力 S%02d", "Peak S%02d")
		strapEmptyLabel = m.tr("最大張力 —", "Peak —")
	}
	waveW := max(8, paneW-labelW)
	out := make([]string, 4)

	if fs == nil {
		out[0] = padRightPlain(tipLabel, paneW)
		return out
	}

	peak := 0.0
	for _, y := range fs.tipY {
		peak = max(peak, math.Abs(y))
	}
	rangeMM := max(20.0, peak*1.15)
	cv := render.NewBrailleCanvas(waveW, 3)
	wDots := cv.WidthDots()
	hDots := cv.HeightDots()
	zeroY := hDots / 2
	for x := 0; x < wDots; x += 2 {
		cv.SetDot(x, zeroY, render.ColorGrid, 1)
	}
	n := len(fs.tipY)
	for i := 1; i < n; i++ {
		x0 := int(math.Round(float64(i-1) * float64(wDots-1) / float64(max(1, n-1))))
		x1 := int(math.Round(float64(i) * float64(wDots-1) / float64(max(1, n-1))))
		y0 := int(math.Round(float64(zeroY) - (fs.tipY[i-1]/rangeMM)*float64(hDots/2-1)))
		y1 := int(math.Round(float64(zeroY) - (fs.tipY[i]/rangeMM)*float64(hDots/2-1)))
		cv.DrawLine(x0, y0, x1, y1, render.ColorCyan, 5)
	}
	waveLines := cv.RenderLines(m.useColor)
	scaleLabels := [3]string{
		fmt.Sprintf("%+.0fmm", rangeMM),
		tipLabel,
		fmt.Sprintf("%+.0fmm", -rangeMM),
	}
	for r := range 3 {
		lbl := m.styleLine(colorMuted, padRightPlain(scaleLabels[r], labelW))
		if r == 1 {
			lbl = m.styleLine(colorText, padRightPlain(scaleLabels[r], labelW))
		}
		out[r] = padStyledRight(lbl+waveLines[r], paneW)
	}

	if m.parts.Strap != physics.StrapFull {
		msg := fmt.Sprintf(m.tr("ストラップ: 停止中 (%s)", "Straps: inactive (%s)"), m.parts.Strap.String())
		out[3] = m.styleLine(colorMuted, padRightPlain(msg, paneW))
		return out
	}
	if !fs.hasActiveStrap() {
		zeros := make([]float64, len(fs.strapHistory))
		bar := render.TensionStrip(zeros, 1.0, waveW, -1, m.useColor)
		out[3] = padStyledRight(m.styleLine(colorMuted, padRightPlain(strapEmptyLabel, labelW))+bar, paneW)
		return out
	}
	sVals := make([]float64, len(fs.strapHistory))
	for i, sample := range fs.strapHistory {
		sVals[i] = sample[fs.topStrapIdx]
	}
	sLbl := fmt.Sprintf(strapLabelFmt, fs.topStrapIdx+1)
	bar := render.TensionStrip(sVals, fs.topStrapPeak, waveW, -1, m.useColor)
	out[3] = padStyledRight(m.styleLine(colorMuted, padRightPlain(sLbl, labelW))+bar, paneW)
	return out
}

type freeRightPlan struct {
	aiAreaH     int
	showControl bool
}

func (m *LabModel) freeRightPanePlan(bodyH int) freeRightPlan {
	// Top header + divider (2) + release section header/divider + 5 table rows (7) = 9
	const releaseBlockH = 7
	const controlBlockH = 6 // divider + title + 4 lines
	avail := max(1, bodyH-2-releaseBlockH)
	if avail-controlBlockH >= 4 {
		return freeRightPlan{aiAreaH: avail - controlBlockH, showControl: true}
	}
	return freeRightPlan{aiAreaH: avail, showControl: false}
}

func (m *LabModel) formatReleaseVal(rec freeReleaseRecord, kind string) string {
	if !rec.Valid {
		return "—"
	}
	switch kind {
	case "cond":
		return m.barCondLabel(rec.Condition)
	case "input":
		return fmt.Sprintf("%s %.1f", rec.InputArrow, rec.InputMagMS2)
	case "peak":
		return fmt.Sprintf("%+.0f/%+.0f", rec.MaxUpMM, rec.MaxDownMM)
	case "settle":
		if rec.Settled {
			return fmt.Sprintf("%.2f s", rec.SettleSec)
		}
		return "…"
	default:
		return "—"
	}
}

func (m *LabModel) formatReleaseCond(rec freeReleaseRecord, isPrev bool, colW int) string {
	if !rec.Valid {
		return "—"
	}
	base := m.barCondLabel(rec.Condition)
	if !isPrev {
		return base
	}
	var tags []string
	if rec.VolumeML > 0 && math.Abs(rec.VolumeML-m.volumeML) > 1e-6 {
		tags = append(tags, fmt.Sprintf("%.0f", rec.VolumeML))
	}
	if rec.PartsModified != (m.parts != physics.DefaultParts()) {
		tags = append(tags, "*")
	}
	if len(tags) == 0 {
		return base
	}
	return pickColLabel(colW, base+" "+strings.Join(tags, ""), base)
}

func (m *LabModel) renderFreeSwayReleaseBlock(rightW int) []string {
	var curRec, prevRec freeReleaseRecord
	if m.freeSway != nil {
		curRec = m.freeSway.currentRec
		prevRec = m.freeSway.prevRec
	}
	const lblW = 11
	colW := max(8, (rightW-lblW)/2)
	prevW := rightW - lblW - colW
	fmtRow := func(label, cur, prev string, color string) string {
		line := padRightPlain(label, lblW) + padRightPlain(cur, colW) + padRightPlain(prev, prevW)
		return m.styleLine(color, padRightPlain(line, rightW))
	}
	return []string{
		m.styleLine(colorBorder, strings.Repeat("─", rightW)),
		m.styleLine(colorAccent, padRightPlain(m.tr("離したあとの揺れ", "After release"), rightW)),
		fmtRow("", m.tr("今回", "Current"), m.tr("前回", "Previous"), colorBright),
		fmtRow(m.tr("着衣", "Garment"), m.formatReleaseCond(curRec, false, colW), m.formatReleaseCond(prevRec, true, prevW), colorText),
		fmtRow(m.tr("入力m/s²", "Force"), m.formatReleaseVal(curRec, "input"), m.formatReleaseVal(prevRec, "input"), colorText),
		fmtRow(m.tr("上/下 mm", "Up/Down"), m.formatReleaseVal(curRec, "peak"), m.formatReleaseVal(prevRec, "peak"), colorText),
		fmtRow(m.tr("静まるまで", "Settle"), m.formatReleaseVal(curRec, "settle"), m.formatReleaseVal(prevRec, "settle"), colorText),
	}
}

func (m *LabModel) renderFreeSwayControlBlock(rightW int) []string {
	return []string{
		m.styleLine(colorBorder, strings.Repeat("─", rightW)),
		m.styleLine(colorAccent, padRightPlain(m.tr("操作", "Controls"), rightW)),
		m.styleLine(colorMuted, padRightPlain(m.tr("・ドラッグ: 引っ張り/押し込み", "· Drag: pull / push tissue"), rightW)),
		m.styleLine(colorMuted, padRightPlain(m.tr("・離す: 自由減衰を計測", "· Release: measure decay"), rightW)),
		m.styleLine(colorMuted, padRightPlain(m.tr("・クリック/i: 20m/s² 縦衝撃", "· Click/i: 20m/s² pulse"), rightW)),
		m.styleLine(colorMuted, padRightPlain(m.tr("・r: 静止リセット / Space: 停止", "· r: reset to rest / Space: pause"), rightW)),
	}
}

func (m *LabModel) renderFreeSwayRightPane(leftW, rightW, bodyH int) []string {
	badgeText, badgeColor := m.llmStatusBadge()
	badge := m.styleLine(badgeColor, badgeText)
	title := m.styleLine(colorBright, m.tr("AI の回答", "AI Response"))
	gap := max(1, rightW-lipgloss.Width(title)-lipgloss.Width(badge))

	plan := m.freeRightPanePlan(bodyH)
	rows := make([]string, 0, bodyH)
	rows = append(rows, title+strings.Repeat(" ", gap)+badge)
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
	aiRows, hit := m.renderRightAIContentWithHit(rightW, plan.aiAreaH, leftW+3, 4)
	m.installBtnHit = hit
	rows = append(rows, aiRows...)
	rows = append(rows, m.renderFreeSwayReleaseBlock(rightW)...)
	if plan.showControl {
		rows = append(rows, m.renderFreeSwayControlBlock(rightW)...)
	}
	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", rightW))
	}
	return rows[:bodyH]
}

func (m *LabModel) renderFreeSwayLeftPane(leftW, bodyH int) []string {
	canvasH := max(4, bodyH-freeSwayBodyFixed)
	canvasRows, mmPerDot := m.renderFreeSwayCanvas(leftW, canvasH)
	statusText, statusColor := m.freeSwayLiveStatusText(leftW)

	rows := make([]string, 0, bodyH)
	rows = append(rows, m.renderFreeSwaySubheader(leftW, mmPerDot))
	for _, r := range canvasRows {
		rows = append(rows, padStyledRight(r, leftW))
	}
	rows = append(rows, m.styleLine(statusColor, padRightPlain(statusText, leftW)))
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", leftW)))
	rows = append(rows, m.renderFreeSwayWaveform(leftW, true)...)
	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", leftW))
	}
	return rows[:bodyH]
}

func (m *LabModel) renderFreeSwayWideBody(w, bodyH int) []string {
	leftW, rightW := m.widePaneWidths(w)
	leftRows := m.renderFreeSwayLeftPane(leftW, bodyH)
	rightRows := m.renderFreeSwayRightPane(leftW, rightW, bodyH)
	sep := m.styleLine(colorBorder, " │ ")
	out := make([]string, bodyH)
	for i := range bodyH {
		out[i] = padStyledRight(leftRows[i], leftW) + sep + padStyledRight(rightRows[i], rightW)
	}
	return out
}

func (m *LabModel) renderFreeSwayNarrowBody(w, bodyH int) []string {
	canvasH := max(4, bodyH-freeSwayBodyFixed)
	canvasRows, mmPerDot := m.renderFreeSwayCanvas(w, canvasH)
	statusText, statusColor := m.freeSwayLiveStatusText(w)

	rows := make([]string, 0, bodyH)
	rows = append(rows, m.renderFreeSwaySubheader(w, mmPerDot))
	for _, r := range canvasRows {
		rows = append(rows, padStyledRight(r, w))
	}
	rows = append(rows, m.styleLine(statusColor, padRightPlain(statusText, w)))
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", w)))
	switch {
	case m.installActive || m.installErr != "":
		bottomRows, hit := m.renderNarrowBottomInstallWithHit(w, 2+len(rows))
		m.installBtnHit = hit
		rows = append(rows, bottomRows...)
	case m.aiLoading || m.aiPanelOpen:
		rows = append(rows, m.renderNarrowBottomAI(w)...)
	default:
		rows = append(rows, m.renderFreeSwayWaveform(w, false)...)
	}
	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", w))
	}
	return rows[:bodyH]
}

func (m *LabModel) buildFreeSwaySnapshot() ai.LabSnapshot {
	cond := physics.Conditions[m.condIdx]
	viewKey := ai.LabViewProfile
	if m.freeSway != nil && m.freeSway.view == render.ViewMesh {
		viewKey = ai.LabViewMesh
	}
	ev := physics.EvidenceModel
	lo, hi, interp := physics.InterpolationBounds(m.volumeML)
	femQual := ""
	if interp {
		ev = physics.EvidenceInterpolated
		if m.freeSwayIsDoubtful() {
			femQual = femQualityDoubtful
		}
	}
	snap := ai.LabSnapshot{
		VolumeML:     m.volumeML,
		Condition:    cond,
		Motion:       "free_sway",
		View:         viewKey,
		Lens:         "free_sway",
		Parts:        m.parts,
		Evidence:     ev,
		Interpolated: interp,
		InterpLoML:   lo,
		InterpHiML:   hi,
		FEMQuality:   femQual,
		HasFEM:       false,
		Playing:      m.playing,
	}
	if m.freeSway == nil {
		return snap
	}
	fs := m.freeSway
	snap.TimeSec = fs.simTime
	snap.CurrentN3YMM = fs.curDispMM[physics.TipIndex][1]
	if fs.currentRec.Valid {
		snap.N3MaxYMM = fs.currentRec.MaxUpMM
		snap.N3MinYMM = fs.currentRec.MaxDownMM
	} else {
		snap.N3MaxYMM = slices.Max(fs.tipY)
		snap.N3MinYMM = slices.Min(fs.tipY)
	}
	snap.AI = physics.AsymmetryIndex(snap.N3MaxYMM, snap.N3MinYMM)
	if m.parts.Strap == physics.StrapFull && fs.hasActiveStrap() {
		snap.TopStraps = []string{fmt.Sprintf("S%02d", fs.topStrapIdx+1)}
	}
	settle := "n/a"
	if fs.currentRec.Valid {
		if fs.currentRec.Settled {
			settle = fmt.Sprintf("%.2fs", fs.currentRec.SettleSec)
		} else {
			settle = "in progress"
		}
	}
	snap.LensSummary = fmt.Sprintf(
		"FREE_SWAY (virtual force, no FEM): f1=%.2fHz peak=%+.1f/%+.1fmm settle=%s",
		fs.f1Hz, snap.N3MaxYMM, snap.N3MinYMM, settle,
	)
	return snap
}
