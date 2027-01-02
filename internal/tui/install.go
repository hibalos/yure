package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/render"
)

type rectHit struct {
	x0, x1 int
	y      int
	valid  bool
}

func (r rectHit) contains(x, y int) bool {
	return r.valid && y == r.y && x >= r.x0 && x < r.x1
}

type installLocalLLMFunc func(
	context.Context,
	ai.InstallLocalLLMOptions,
	func(ai.InstallProgress),
) (*ai.Client, func(), string, error)

type installSession struct {
	mu       sync.Mutex
	canceled bool
	cancel   context.CancelFunc
	cleanup  func()
	claimed  bool
	done     chan struct{}
}

func (s *installSession) setCleanupOrClose(fn func(), ctxErr error) bool {
	if s == nil {
		if fn != nil {
			fn()
		}
		return false
	}
	s.mu.Lock()
	if s.canceled || ctxErr != nil {
		s.mu.Unlock()
		if fn != nil {
			fn()
		}
		return false
	}
	s.cleanup = fn
	s.mu.Unlock()
	return true
}

func (s *installSession) claimCleanup() (func(), bool) {
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.canceled || s.claimed {
		return nil, false
	}
	s.claimed = true
	fn := s.cleanup
	s.cleanup = nil
	return fn, true
}

func (s *installSession) cancelAndClose() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.canceled = true
	cancel := s.cancel
	fn := s.cleanup
	s.cancel = nil
	s.cleanup = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if fn != nil {
		fn()
	}
}

func (s *installSession) cancelAndWait(timeout time.Duration) {
	if s == nil {
		return
	}
	s.cancelAndClose()
	if s.done == nil {
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-timer.C:
	}
}

type installProgressMsg struct {
	id       int
	progress ai.InstallProgress
}

type installDoneMsg struct {
	id     int
	client *ai.Client
	note   string
	err    error
	sess   *installSession
}

func (m *LabModel) canOfferLocalLLMInstall() bool {
	return !m.llmReady && !m.llmWarming
}

func (m *LabModel) canTriggerLocalLLMInstall() bool {
	return m.canOfferLocalLLMInstall() && !m.installActive
}

func (m *LabModel) installButtonLabel(availW int) string {
	var wide, narrow string
	switch {
	case m.installModelFound && !m.installServerFound:
		wide = m.tr("[llama-serverを導入 (~20MB)]", "[Install llama-server (~20MB)]")
		narrow = m.tr("[LLM導入 (~20MB)]", "[Install LLM]")
	case m.installModelFound && m.installServerFound:
		wide = m.tr("[ローカルLLMを起動]", "[Start Local LLM]")
		narrow = m.tr("[LLM起動]", "[Start LLM]")
	default:
		wide = m.tr("[ローカルLLMを導入 (約500MB)]", "[Install Local LLM (~500MB)]")
		narrow = m.tr("[LLM導入 (~500MB)]", "[Install LLM]")
	}
	return truncateLine(pickColLabel(availW, wide, narrow), max(1, availW))
}

func (m *LabModel) installRetryLabel(availW int) string {
	return truncateLine(m.tr("[再試行]", "[Retry]"), max(1, availW))
}

func (m *LabModel) settingsLocalLLMValue() string {
	switch {
	case m.llmReady:
		return m.tr("準備完了", "Ready")
	case m.installActive:
		return m.tr("導入中...", "Installing...")
	case m.llmWarming:
		return m.tr("読込中...", "Loading...")
	case m.installModelFound && !m.installServerFound:
		return m.tr("導入する (~20MB)", "Install (~20MB)")
	case m.installModelFound && m.installServerFound:
		return m.tr("起動する", "Start")
	default:
		return m.tr("導入する (約500MB)", "Install (~500MB)")
	}
}

func (m *LabModel) installPhaseLabel() string {
	switch m.installPhase {
	case ai.InstallPhaseChecking:
		return m.tr("環境を確認中...", "Checking environment...")
	case ai.InstallPhaseRuntime:
		return m.tr("llama-server を取得中...", "Downloading llama-server...")
	case ai.InstallPhaseExtract:
		return m.tr("llama-server を展開中...", "Extracting llama-server...")
	case ai.InstallPhaseModel:
		return m.tr("モデルを取得中...", "Downloading model...")
	case ai.InstallPhaseStarting:
		return m.tr("ローカル LLM を起動中...", "Starting local LLM...")
	case ai.InstallPhaseReady:
		return m.tr("準備完了", "Ready")
	default:
		return m.tr("ローカル LLM を導入中...", "Installing local LLM...")
	}
}

func formatInstallProgressBar(pct int, doneBytes, totalBytes int64, maxW int) string {
	pct = min(100, max(0, pct))
	const mib = 1024.0 * 1024.0
	var suffix string
	switch {
	case totalBytes > 0:
		suffix = fmt.Sprintf(" %d%% (%.0f/%.0f MB)", pct, float64(doneBytes)/mib, float64(totalBytes)/mib)
	case doneBytes > 0:
		suffix = fmt.Sprintf(" (%.0f MB)", float64(doneBytes)/mib)
	default:
		suffix = fmt.Sprintf(" %d%%", pct)
	}
	barW := min(16, maxW-lipgloss.Width(suffix)-2)
	if barW < 4 {
		return truncateLine(strings.TrimSpace(suffix), max(1, maxW))
	}
	filled := min(barW, max(0, (pct*barW+50)/100))
	bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barW-filled) + "]"
	return truncateLine(bar+suffix, max(1, maxW))
}

func (m *LabModel) renderInstallProgressLines(availW, maxRows int) []string {
	if maxRows <= 0 {
		return nil
	}
	phase := padRightPlain(m.installPhaseLabel(), availW)
	lines := make([]string, 0, maxRows)
	lines = append(lines, m.styleLine(colorInfo, phase))
	if maxRows >= 2 {
		var bar string
		switch m.installPhase {
		case ai.InstallPhaseRuntime, ai.InstallPhaseModel:
			bar = formatInstallProgressBar(m.installPercent, m.installDoneBytes, m.installTotalBytes, availW)
		case ai.InstallPhaseExtract, ai.InstallPhaseStarting:
			bar = m.tr("しばらくお待ちください...", "Please wait...")
		case ai.InstallPhaseChecking, ai.InstallPhaseReady:
			bar = formatInstallProgressBar(m.installPercent, 0, 0, availW)
		default:
			bar = formatInstallProgressBar(m.installPercent, m.installDoneBytes, m.installTotalBytes, availW)
		}
		lines = append(lines, m.styleLine(colorAccent, padRightPlain(bar, availW)))
	}
	if maxRows >= 3 {
		cancelHint := m.tr("Esc でキャンセル", "Esc to cancel")
		lines = append(lines, m.styleLine(colorMuted, padRightPlain(cancelHint, availW)))
	}
	for len(lines) < maxRows {
		lines = append(lines, strings.Repeat(" ", availW))
	}
	return lines[:maxRows]
}

func (m *LabModel) renderInstallErrorLines(availW, maxRows, originX, originY int) ([]string, rectHit) {
	if maxRows <= 0 {
		return nil, rectHit{}
	}
	retryLbl := m.installRetryLabel(availW)
	retryHit := rectHit{x0: originX, x1: originX + lipgloss.Width(retryLbl), y: originY, valid: true}
	retryLine := m.styleLine(colorAccent, padRightPlain(retryLbl, availW))
	if maxRows == 1 {
		return []string{retryLine}, retryHit
	}
	title := m.tr("導入に失敗しました", "Install failed")
	if maxRows == 2 {
		retryHit.y = originY + 1
		return []string{
			m.styleLine(colorDanger, padRightPlain(title, availW)),
			retryLine,
		}, retryHit
	}
	wrappedErr := wrapJapanese(m.installErr, max(12, availW-1))
	errSlots := maxRows - 2
	lines := make([]string, 0, maxRows)
	lines = append(lines, m.styleLine(colorDanger, padRightPlain(title, availW)))
	for i := range min(errSlots, len(wrappedErr)) {
		lines = append(lines, m.styleLine(colorText, padRightPlain(wrappedErr[i], availW)))
	}
	retryHit.y = originY + len(lines)
	escHint := m.tr("  Esc で閉じる", "  Esc close")
	retryRowText := retryLbl
	if lipgloss.Width(retryLbl)+lipgloss.Width(escHint) <= availW {
		retryRowText += escHint
	}
	lines = append(lines, m.styleLine(colorAccent, padRightPlain(retryRowText, availW)))
	for len(lines) < maxRows {
		lines = append(lines, strings.Repeat(" ", availW))
	}
	return lines[:maxRows], retryHit
}

func (m *LabModel) renderNarrowBottomInstallWithHit(w, originY int) ([]string, rectHit) {
	if m.installActive {
		rows := m.renderInstallProgressLines(w, 4)
		return rows, rectHit{}
	}
	return m.renderInstallErrorLines(w, 4, 0, originY)
}

func waitInstallEventCmd(ch <-chan tea.Msg) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func drainInstallProgress(ch <-chan tea.Msg) {
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (m *LabModel) startLocalLLMInstall() tea.Cmd {
	if !m.canTriggerLocalLLMInstall() {
		return nil
	}
	m.cancelInstallSession()
	m.installID++
	reqID := m.installID
	ctx, cancel := context.WithCancel(context.Background())
	sess := &installSession{cancel: cancel, done: make(chan struct{})}
	ch := make(chan tea.Msg, 32)

	m.installActive = true
	m.installSess = sess
	m.installCh = ch
	m.installPhase = ai.InstallPhaseChecking
	m.installMsg = ""
	m.installDoneBytes = 0
	m.installTotalBytes = 0
	m.installPercent = 0
	m.installErr = ""

	var autoOpts ai.AutoClientOptions
	if m.autoClientOpts != nil {
		autoOpts = *m.autoClientOpts
	}
	autoOpts.NoAutoLLM = false
	fn := m.installFn
	if fn == nil {
		fn = ai.InstallLocalLLM
	}

	go func() {
		defer close(sess.done)
		defer close(ch)
		client, cleanup, note, err := fn(ctx, ai.InstallLocalLLMOptions{
			AutoClientOpts: autoOpts,
			StartSidecar:   true,
		}, func(p ai.InstallProgress) {
			select {
			case ch <- installProgressMsg{id: reqID, progress: p}:
			default:
			}
		})
		if err != nil {
			if cleanup != nil {
				cleanup()
			}
		} else if !sess.setCleanupOrClose(cleanup, ctx.Err()) {
			err = context.Canceled
			client = nil
			note = ""
		}
		drainInstallProgress(ch)
		ch <- installDoneMsg{
			id:     reqID,
			client: client,
			note:   note,
			err:    err,
			sess:   sess,
		}
	}()

	return waitInstallEventCmd(ch)
}

func (m *LabModel) handleInstallProgress(msg installProgressMsg) tea.Cmd {
	if msg.id != m.installID || !m.installActive {
		return nil
	}
	m.installPhase = msg.progress.Phase
	m.installMsg = msg.progress.Message
	m.installDoneBytes = msg.progress.DoneBytes
	m.installTotalBytes = msg.progress.TotalBytes
	m.installPercent = msg.progress.Percent
	return waitInstallEventCmd(m.installCh)
}

func (m *LabModel) handleInstallDone(msg installDoneMsg) tea.Cmd {
	if msg.id != m.installID {
		if msg.sess != nil {
			msg.sess.cancelAndClose()
		}
		return nil
	}
	m.installActive = false
	m.installCh = nil
	m.installSess = nil

	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
			m.installErr = ""
			return nil
		}
		m.installErr = msg.err.Error()
		m.setStatusError(m.tr("ローカルLLMの導入に失敗しました: ", "Local LLM install failed: ") + msg.err.Error())
		return nil
	}

	cleanup, ok := msg.sess.claimCleanup()
	if !ok {
		return nil
	}
	if m.llmGuard != nil && !m.llmGuard.registerCleanup(cleanup) {
		return nil
	}
	m.llm = msg.client
	m.cleanup = cleanup
	m.llmReady = true
	m.llmWarming = false
	m.installErr = ""
	m.installModelFound = true
	m.installServerFound = true
	m.setStatus(m.tr("ローカルLLMの準備が完了しました。そのまま質問できます。", "Local LLM is ready. You can ask questions now."))
	return nil
}

func (m *LabModel) cancelInstallSession() {
	sess := m.installSess
	m.installSess = nil
	m.installCh = nil
	m.installActive = false
	if sess != nil {
		sess.cancelAndClose()
	}
}

func (m *LabModel) cancelInstallSessionAndWait() {
	sess := m.installSess
	m.installSess = nil
	m.installCh = nil
	m.installActive = false
	if sess != nil {
		sess.cancelAndWait(4 * time.Second)
	}
}

func (m *LabModel) cancelLocalLLMInstall() {
	m.installID++
	m.cancelInstallSession()
	m.installErr = ""
	m.setStatus(m.tr("ローカルLLMの導入をキャンセルしました。", "Cancelled local LLM install."))
}

func (m *LabModel) triggerInstallFromSettings() tea.Cmd {
	if !m.canTriggerLocalLLMInstall() {
		return nil
	}
	closeCmd := m.closeModal()
	return batchNonNil(closeCmd, m.startLocalLLMInstall())
}

func (m *LabModel) computeInstallBtnHit(w, h int) rectHit {
	if m.stage != stageLab || m.focus == focusSettings || m.focus == focusHelp {
		return rectHit{}
	}
	bodyH := max(6, h-labFixedChrome)
	if w >= wideThreshold {
		leftW, rightW := m.widePaneWidths(w)
		var aiAreaH int
		if m.mode == modeFreeSway {
			aiAreaH = m.freeRightPanePlan(bodyH).aiAreaH
		} else {
			aiAreaH = m.rightPanePlan(rightW, bodyH).aiAreaH
		}
		_, hit := m.renderRightAIContentWithHit(rightW, aiAreaH, leftW+3, 4)
		return hit
	}
	if m.installActive || m.installErr != "" {
		var bottomOriginY int
		if m.mode == modeFreeSway {
			canvasH := max(4, bodyH-freeSwayBodyFixed)
			bottomOriginY = 2 + 1 + canvasH + 1 + 1
		} else {
			canvasH := m.canvasHeightFor(bodyH, false)
			bottomOriginY = 2 + 1 + 1 + canvasH + 3 + 1
		}
		_, hit := m.renderNarrowBottomInstallWithHit(w, bottomOriginY)
		return hit
	}
	if m.mode == modeCompare && m.useTwoColumnNoFEM() {
		cols, primaryIdx, statLabel := m.buildLabColumns(0)
		if len(cols) == 2 {
			canvasH := m.canvasHeightFor(bodyH, false)
			colW := max(14, (w-5)/3)
			fig := render.LabColumns(cols, m.labFigureOptions(colW, canvasH, 2, primaryIdx, statLabel))
			guideW := max(10, w-fig.PanelWidth-3)
			_, hit := m.renderNarrowGuideColumnWithHit(guideW, 1+canvasH+3, fig.PanelWidth+3, 3)
			return hit
		}
	}
	return rectHit{}
}

func (m *LabModel) handleInstallButtonClick(w, h, x, y int) tea.Cmd {
	hit := m.computeInstallBtnHit(w, h)
	if !hit.contains(x, y) {
		return nil
	}
	return m.startLocalLLMInstall()
}
