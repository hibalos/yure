// Package acpserver implements an Agent Client Protocol (JSON-RPC 2.0 over stdio) server for yure.
package acpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"golang.org/x/text/unicode/norm"
)

const (
	// DefaultVersion is reported in ACP AgentInfo when Options.Version is empty.
	DefaultVersion = "0.1.0"

	agentName  = "yure"
	agentTitle = "yure — OpenOPPAI Biomechanics & Encyclopedia Agent"

	errCodeResourceNotFound = -32002
)

// Options configures the yure ACP stdio server.
type Options struct {
	Adult            bool
	Lang             config.Lang
	DefaultVolume    float64
	DefaultCondition string
	AutoClientOpts   ai.AutoClientOptions
	LLMClient        *ai.Client
	Stderr           io.Writer
	Version          string
}

func (s *Server) lang() config.Lang {
	if s.opts.Lang == config.LangEN {
		return config.LangEN
	}
	return config.LangJA
}

func (s *Server) isEN() bool {
	return s.lang() == config.LangEN
}

func (s *Server) tr(ja, en string) string {
	if s.isEN() {
		return en
	}
	return ja
}

type sessionState struct {
	id              string
	cwd             string
	seq             uint64
	adultConfirmed  bool
	ageGatePrompted bool
	volumeML        float64
	condition       string
	motion          physics.MotionPreset
	view            render.ViewSpec
	lens            render.LensMode
	activeCancel    context.CancelFunc
	turn            uint64
	toolCallSeq     uint64
}

type ensureClientFunc func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error)

// Server implements acp.Agent for yure biomechanics commands and OpenOPPAI encyclopedia RAG.
type Server struct {
	opts   Options
	stderr io.Writer

	connMu sync.RWMutex
	conn   *acp.AgentSideConnection

	mu       sync.Mutex
	nextSess uint64
	sessions map[string]*sessionState

	llmMu          sync.Mutex
	llmStarted     bool
	llmDone        chan struct{}
	llmClient      *ai.Client
	llmCleanup     func()
	llmNote        string
	llmErr         error
	llmInitCancel  context.CancelFunc
	llmWG          sync.WaitGroup
	closed         bool
	ensureClientFn ensureClientFunc
}

var _ acp.Agent = (*Server)(nil)

// NewServer constructs a Server configured with opts.
func NewServer(opts Options) *Server {
	if strings.TrimSpace(opts.Version) == "" {
		opts.Version = DefaultVersion
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	return &Server{
		opts:           opts,
		stderr:         stderr,
		sessions:       make(map[string]*sessionState),
		ensureClientFn: ai.EnsureClient,
	}
}

// Run serves ACP JSON-RPC 2.0 over r (stdin) and w (stdout) until EOF or ctx cancellation.
// Any auto-managed llama-server sidecar is always stopped before Run returns.
func Run(ctx context.Context, r io.Reader, w io.Writer, opts Options) error {
	if r == nil || w == nil {
		return errors.New("acpserver requires non-nil reader and writer")
	}
	srv := NewServer(opts)
	defer func() { _ = srv.Close() }()
	return srv.Serve(ctx, r, w)
}

// Serve binds the Server to r and w and blocks until the peer disconnects or ctx is canceled.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	if r == nil || w == nil {
		return errors.New("acpserver requires non-nil reader and writer")
	}
	conn := acp.NewAgentSideConnection(s, w, r)
	conn.SetLogger(slog.New(slog.NewTextHandler(s.stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	s.setConn(conn)

	select {
	case <-conn.Done():
		return nil
	case <-ctx.Done():
		return nil
	}
}

// Close cancels in-flight turns and idempotently shuts down any auto-managed llama-server sidecar.
func (s *Server) Close() error {
	var cancels []context.CancelFunc
	s.mu.Lock()
	for _, sess := range s.sessions {
		if sess.activeCancel != nil {
			cancels = append(cancels, sess.activeCancel)
			sess.activeCancel = nil
		}
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}

	s.llmMu.Lock()
	if s.closed {
		s.llmMu.Unlock()
		return nil
	}
	s.closed = true
	initCancel := s.llmInitCancel
	s.llmInitCancel = nil
	s.llmMu.Unlock()

	if initCancel != nil {
		initCancel()
	}
	s.llmWG.Wait()

	s.llmMu.Lock()
	cleanup := s.llmCleanup
	s.llmCleanup = nil
	s.llmMu.Unlock()
	if cleanup != nil {
		cleanup()
	}
	return nil
}

func (s *Server) setConn(conn *acp.AgentSideConnection) {
	s.connMu.Lock()
	s.conn = conn
	s.connMu.Unlock()
}

func (s *Server) getConn() *acp.AgentSideConnection {
	s.connMu.RLock()
	defer s.connMu.RUnlock()
	return s.conn
}

func (s *Server) logStderr(line string) {
	if line == "" {
		return
	}
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	_, _ = io.WriteString(s.stderr, line)
}

func (s *Server) ensureLLM(ctx context.Context) (*ai.Client, error) {
	if s.opts.LLMClient != nil {
		return s.opts.LLMClient, nil
	}
	done, err := s.startLLMInit()
	if err != nil {
		return nil, err
	}
	select {
	case <-done:
		s.llmMu.Lock()
		client, initErr := s.llmClient, s.llmErr
		s.llmMu.Unlock()
		return client, initErr
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) startLLMInit() (<-chan struct{}, error) {
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	if s.closed {
		return nil, errors.New("acp server is closed")
	}
	if s.llmStarted {
		return s.llmDone, nil
	}
	s.llmStarted = true
	done := make(chan struct{})
	s.llmDone = done
	initCtx, initCancel := context.WithCancel(context.Background())
	s.llmInitCancel = initCancel
	autoOpts := s.opts.AutoClientOpts
	autoOpts.Stderr = s.stderr
	ensureFn := s.ensureClientFn

	s.llmWG.Go(func() {
		defer close(done)
		client, cleanup, note, err := ensureFn(initCtx, autoOpts)
		s.finishLLMInit(client, cleanup, note, err)
	})
	return done, nil
}

func (s *Server) finishLLMInit(client *ai.Client, cleanup func(), note string, err error) {
	if note != "" {
		s.logStderr(note)
	}
	var dropCleanup func()
	s.llmMu.Lock()
	s.llmInitCancel = nil
	s.llmNote = note
	if s.closed {
		dropCleanup = cleanup
		if err == nil {
			err = errors.New("acp server is closed")
		}
		s.llmErr = err
	} else {
		s.llmClient = client
		s.llmCleanup = cleanup
		s.llmErr = err
	}
	s.llmMu.Unlock()
	if dropCleanup != nil {
		dropCleanup()
	}
}

func (s *Server) currentLLMInfo(ctx context.Context) (baseURL, note string, ready bool) {
	var client *ai.Client
	var started bool
	if s.opts.LLMClient != nil {
		client = s.opts.LLMClient
		note = "injected client"
	} else {
		s.llmMu.Lock()
		client = s.llmClient
		note = s.llmNote
		started = s.llmStarted
		s.llmMu.Unlock()
	}
	if client == nil {
		if started {
			return "", "initializing...", false
		}
		return "", "lazy (starts on first natural-language prompt after adult confirmation)", false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ready = client.Healthy(probeCtx)
	if !ready {
		if note == "" {
			note = "offline / unreachable"
		} else {
			note += " (offline / unreachable)"
		}
	}
	return client.BaseURL, note, ready
}

// Initialize responds immediately without blocking on local LLM startup.
func (s *Server) Initialize(_ context.Context, _ acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber,
		AgentInfo: &acp.Implementation{
			Name:    agentName,
			Title:   new(agentTitle),
			Version: s.opts.Version,
		},
		AgentCapabilities: acp.AgentCapabilities{
			LoadSession: false,
			PromptCapabilities: acp.PromptCapabilities{
				EmbeddedContext: true,
			},
			SessionCapabilities: acp.SessionCapabilities{
				List:   &acp.SessionListCapabilities{},
				Close:  &acp.SessionCloseCapabilities{},
				Delete: &acp.SessionDeleteCapabilities{},
			},
		},
		AuthMethods: []acp.AuthMethod{},
	}, nil
}

// Authenticate is a no-op because yure runs locally without authentication.
func (s *Server) Authenticate(_ context.Context, _ acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

// Logout is unsupported because yure has no authentication session.
func (s *Server) Logout(_ context.Context, _ acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, acp.NewMethodNotFound(acp.AgentMethodLogout)
}

// NewSession creates an isolated biomechanics session and advertises yure slash commands.
func (s *Server) NewSession(ctx context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	defVol := physics.ReferenceVolumeML
	if s.opts.DefaultVolume != 0 {
		if v, err := physics.ValidateVolume(s.opts.DefaultVolume); err == nil {
			defVol = v
		}
	}
	defCond := physics.CondNone
	if s.opts.DefaultCondition != "" {
		if c, err := physics.NormalizeCondition(s.opts.DefaultCondition); err == nil {
			defCond = c
		}
	}
	s.mu.Lock()
	s.nextSess++
	seq := s.nextSess
	id := fmt.Sprintf("yure-sess-%d", seq)
	s.sessions[id] = &sessionState{
		id:             id,
		cwd:            params.Cwd,
		seq:            seq,
		adultConfirmed: s.opts.Adult,
		volumeML:       defVol,
		condition:      defCond,
		motion:         physics.MotionRunFitted,
		view:           render.DefaultView(),
		lens:           render.LensAblation,
	}
	s.mu.Unlock()

	if conn := s.getConn(); conn != nil {
		if err := conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: acp.SessionId(id),
			Update: acp.SessionUpdate{
				AvailableCommandsUpdate: &acp.SessionAvailableCommandsUpdate{
					AvailableCommands: availableCommands(s.isEN()),
					SessionUpdate:     "available_commands_update",
				},
			},
		}); err != nil {
			s.logStderr(fmt.Sprintf("[yure-acp] failed to advertise commands for %s: %v", id, err))
		}
	}

	return acp.NewSessionResponse{SessionId: acp.SessionId(id)}, nil
}

// ListSessions lists active sessions in creation order, optionally filtered by Cwd.
func (s *Server) ListSessions(_ context.Context, params acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	type entry struct {
		seq uint64
		id  string
		cwd string
	}
	s.mu.Lock()
	entries := make([]entry, 0, len(s.sessions))
	for _, sess := range s.sessions {
		if params.Cwd != nil && *params.Cwd != sess.cwd {
			continue
		}
		entries = append(entries, entry{seq: sess.seq, id: sess.id, cwd: sess.cwd})
	}
	s.mu.Unlock()
	slices.SortFunc(entries, func(a, b entry) int {
		switch {
		case a.seq < b.seq:
			return -1
		case a.seq > b.seq:
			return 1
		default:
			return 0
		}
	})
	out := make([]acp.SessionInfo, len(entries))
	for i, e := range entries {
		out[i] = acp.SessionInfo{SessionId: acp.SessionId(e.id), Cwd: e.cwd}
	}
	return acp.ListSessionsResponse{Sessions: out}, nil
}

func (s *Server) dropSession(id string) {
	s.mu.Lock()
	sess := s.sessions[id]
	var cancel context.CancelFunc
	if sess != nil {
		cancel = sess.activeCancel
		sess.activeCancel = nil
		delete(s.sessions, id)
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CloseSession cancels any running turn for the session and frees its state.
func (s *Server) CloseSession(_ context.Context, params acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	s.dropSession(string(params.SessionId))
	return acp.CloseSessionResponse{}, nil
}

// DeleteSession cancels any running turn for the session and removes it from session/list.
func (s *Server) DeleteSession(_ context.Context, params acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	s.dropSession(string(params.SessionId))
	return acp.DeleteSessionResponse{}, nil
}

// ResumeSession is unsupported for in-memory sessions.
func (s *Server) ResumeSession(_ context.Context, _ acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionResume)
}

// SetSessionMode is a no-op because yure uses slash commands and prompt routing instead of modes.
func (s *Server) SetSessionMode(_ context.Context, _ acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, nil
}

// SetSessionConfigOption rejects unknown configuration options.
func (s *Server) SetSessionConfigOption(_ context.Context, _ acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"error": "no configurable session options"})
}

// Cancel aborts the active prompt turn for the target session.
func (s *Server) Cancel(_ context.Context, params acp.CancelNotification) error {
	s.mu.Lock()
	var cancel context.CancelFunc
	if sess := s.sessions[string(params.SessionId)]; sess != nil {
		cancel = sess.activeCancel
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (s *Server) beginTurn(ctx context.Context, sid string) (sess *sessionState, turnCtx context.Context, cleanup func(), ok bool) {
	s.mu.Lock()
	sess = s.sessions[sid]
	if sess == nil {
		s.mu.Unlock()
		return nil, nil, nil, false
	}
	turnCtx, cancel := context.WithCancel(ctx)
	prev := sess.activeCancel
	sess.activeCancel = cancel
	sess.turn++
	turn := sess.turn
	s.mu.Unlock()
	if prev != nil {
		prev()
	}
	cleanup = func() {
		cancel()
		s.mu.Lock()
		if sess.turn == turn {
			sess.activeCancel = nil
		}
		s.mu.Unlock()
	}
	return sess, turnCtx, cleanup, true
}

func (s *Server) sendMessage(ctx context.Context, sid, text string) error {
	conn := s.getConn()
	if conn == nil {
		return nil
	}
	return conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: acp.SessionId(sid),
		Update:    acp.UpdateAgentMessageText(stripANSI(text)),
	})
}

func (s *Server) sendSessionUpdate(ctx context.Context, sid string, update acp.SessionUpdate) error {
	conn := s.getConn()
	if conn == nil {
		return nil
	}
	return conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: acp.SessionId(sid),
		Update:    update,
	})
}

func (s *Server) nextToolCallID(sess *sessionState) acp.ToolCallId {
	s.mu.Lock()
	sess.toolCallSeq++
	id := fmt.Sprintf("yure-call-%d", sess.toolCallSeq)
	s.mu.Unlock()
	return acp.ToolCallId(id)
}

func extractPromptText(blocks []acp.ContentBlock) string {
	var parts []string
	for _, b := range blocks {
		switch {
		case b.Text != nil:
			if t := strings.TrimSpace(b.Text.Text); t != "" {
				parts = append(parts, t)
			}
		case b.Resource != nil && b.Resource.Resource.TextResourceContents != nil:
			if t := strings.TrimSpace(b.Resource.Resource.TextResourceContents.Text); t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func isExplicitAdultConfirmCommand(text string) bool {
	low := strings.ToLower(strings.TrimSpace(norm.NFC.String(text)))
	return low == "/confirm-adult" || low == "confirm-adult"
}

func isAdultConfirmation(text string) bool {
	q := strings.ToLower(strings.TrimSpace(norm.NFC.String(text)))
	if q == "" {
		return false
	}
	for _, neg := range []string{"いいえ", "しない", "ません", "未満", "拒否", "decline", "reject", "cancel"} {
		if strings.Contains(q, neg) {
			return false
		}
	}
	if q == "n" || q == "no" {
		return false
	}
	switch q {
	case "はい", "yes", "y", "ｙ", "18歳以上", "同意", "同意します", "/confirm-adult", "confirm-adult":
		return true
	default:
		return strings.Contains(q, "18歳以上") || strings.Contains(q, "同意") || strings.HasPrefix(q, "はい")
	}
}

const ageGatePromptMarkdown = `### Age confirmation / 年齢確認

**yure** simulates adult soft-tissue biomechanics (NatuPy v0.1.0, ` + "`adult=True`" + `). Model estimate, not direct human measurement (` + "`sports`" + ` is unverified / ` + "`[DOUBTFUL]`" + `).
**yure** は成人の胸部軟組織の動きを計算する生体力学ワークベンチです（NatuPy v0.1.0, ` + "`adult=True`" + `）。モデル推定であり人体実測ではありません（` + "`sports`" + ` 条件などは未検証 / ` + "`[DOUBTFUL]`" + `）。

Physics simulation and the local LLM (` + "`llama-server`" + `) will not start until you confirm.
この確認が完了するまで、物理シミュレーションおよびローカル LLM（` + "`llama-server`" + `）は起動しません。

Are you 18 or older? / あなたは 18 歳以上ですか？
Reply **` + "`yes`" + `** / **` + "`y`" + `** / **` + "`はい`" + `** / **` + "`18歳以上`" + `** / **` + "`同意`" + `** / **` + "`/confirm-adult`" + `** to continue.`

const ageGateConfirmedMarkdown = "Age confirmation completed (18+ adult model scope).\n確認が完了しました（成人モデル範囲・18歳以上）。\n\nEnter a question or slash command (`/fig`, `/fps`, `/physbone`, `/garment`, `/fold`, `/sweep`, `/doctor`, `/model`, `/ask`)."

const ageGateReminderMarkdown = "Age confirmation is not complete yet. Reply **`yes`** / **`y`** / **`はい`** / **`18歳以上`** / **`同意`** / **`/confirm-adult`** before running simulations or the local LLM.\nまだ成人モデル対象範囲の確認が完了していません。物理シミュレーションとローカル LLM の実行前に、**`はい`** / **`yes`** / **`y`** / **`18歳以上`** / **`同意`** / **`/confirm-adult`** のいずれかを返信してください。"

func (s *Server) handleAgeGate(ctx context.Context, sess *sessionState, text string) (handled bool, err error) {
	s.mu.Lock()
	if sess.adultConfirmed {
		s.mu.Unlock()
		return false, nil
	}
	prompted := sess.ageGatePrompted
	if (prompted || isExplicitAdultConfirmCommand(text)) && isAdultConfirmation(text) {
		sess.adultConfirmed = true
		s.mu.Unlock()
		return true, s.sendMessage(ctx, sess.id, ageGateConfirmedMarkdown)
	}
	if !prompted {
		sess.ageGatePrompted = true
		s.mu.Unlock()
		return true, s.sendMessage(ctx, sess.id, ageGatePromptMarkdown)
	}
	s.mu.Unlock()
	return true, s.sendMessage(ctx, sess.id, ageGateReminderMarkdown)
}

func promptTurnResult(ctx context.Context, err error) (acp.PromptResponse, error) {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil //nolint:nilerr // ACP reports cancelled turns via StopReasonCancelled instead of a JSON-RPC error
	}
	if err != nil {
		return acp.PromptResponse{}, err
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

// Prompt handles slash commands and natural-language queries with streaming ACP updates.
func (s *Server) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	sid := string(params.SessionId)
	sess, turnCtx, cleanup, ok := s.beginTurn(ctx, sid)
	if !ok {
		return acp.PromptResponse{}, acp.NewRequestError(errCodeResourceNotFound, "Session not found", map[string]any{"sessionId": sid})
	}
	defer cleanup()
	if turnCtx.Err() != nil {
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}

	text := extractPromptText(params.Prompt)
	handled, err := s.handleAgeGate(turnCtx, sess, text)
	if handled || err != nil {
		return promptTurnResult(turnCtx, err)
	}

	switch {
	case text == "":
		err = s.sendMessage(turnCtx, sid, slashUsageSummary(s.isEN()))
	case strings.HasPrefix(text, "/"):
		err = s.dispatchSlashCommand(turnCtx, sess, text)
	default:
		err = s.handleNaturalLanguage(turnCtx, sess, text)
	}
	return promptTurnResult(turnCtx, err)
}
