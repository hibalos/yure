package acpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"github.com/coder/acp-go-sdk"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
)

type recordedToolStart struct {
	id     acp.ToolCallId
	name   string
	title  string
	kind   acp.ToolKind
	status acp.ToolCallStatus
}

type recordedToolUpdate struct {
	id        acp.ToolCallId
	status    acp.ToolCallStatus
	rawOutput map[string]any
}

type recordingClient struct {
	mu          sync.Mutex
	commands    map[string][]string
	messages    map[string]*strings.Builder
	toolStarts  map[string][]recordedToolStart
	toolUpdates map[string][]recordedToolUpdate
}

var _ acp.Client = (*recordingClient)(nil)

func newRecordingClient() *recordingClient {
	return &recordingClient{
		commands:    make(map[string][]string),
		messages:    make(map[string]*strings.Builder),
		toolStarts:  make(map[string][]recordedToolStart),
		toolUpdates: make(map[string][]recordedToolUpdate),
	}
}

func (c *recordingClient) resetSession(sid acp.SessionId) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := string(sid)
	c.messages[id] = &strings.Builder{}
	c.toolStarts[id] = nil
	c.toolUpdates[id] = nil
}

func (c *recordingClient) snapshot(sid acp.SessionId) (msg string, starts []recordedToolStart, updates []recordedToolUpdate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := string(sid)
	if b := c.messages[id]; b != nil {
		msg = b.String()
	}
	return msg, slices.Clone(c.toolStarts[id]), slices.Clone(c.toolUpdates[id])
}

func (c *recordingClient) commandNames(sid acp.SessionId) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.commands[string(sid)])
}

func (c *recordingClient) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return nil
}

func (c *recordingClient) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, acp.NewMethodNotFound(acp.ClientMethodElicitationCreate)
}

func (c *recordingClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, acp.NewMethodNotFound(acp.ClientMethodFsReadTextFile)
}

func (c *recordingClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, acp.NewMethodNotFound(acp.ClientMethodFsWriteTextFile)
}

func (c *recordingClient) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}, nil
}

func (c *recordingClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := string(n.SessionId)
	u := n.Update
	switch {
	case u.AvailableCommandsUpdate != nil:
		names := make([]string, len(u.AvailableCommandsUpdate.AvailableCommands))
		for i, cmd := range u.AvailableCommandsUpdate.AvailableCommands {
			names[i] = cmd.Name
		}
		c.commands[id] = names
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		b := c.messages[id]
		if b == nil {
			b = &strings.Builder{}
			c.messages[id] = b
		}
		b.WriteString(u.AgentMessageChunk.Content.Text.Text)
	case u.ToolCall != nil:
		name := ""
		if u.ToolCall.Name != nil {
			name = *u.ToolCall.Name
		}
		c.toolStarts[id] = append(c.toolStarts[id], recordedToolStart{
			id:     u.ToolCall.ToolCallId,
			name:   name,
			title:  u.ToolCall.Title,
			kind:   u.ToolCall.Kind,
			status: u.ToolCall.Status,
		})
	case u.ToolCallUpdate != nil:
		status, _ := u.ToolCallUpdate.Status.Value()
		var rawOut map[string]any
		if rawJSON, ok := u.ToolCallUpdate.RawOutput.Value(); ok && len(rawJSON) > 0 {
			_ = json.Unmarshal(rawJSON, &rawOut)
		}
		c.toolUpdates[id] = append(c.toolUpdates[id], recordedToolUpdate{
			id:        u.ToolCallUpdate.ToolCallId,
			status:    status,
			rawOutput: rawOut,
		})
	}
	return nil
}

func (c *recordingClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalCreate)
}

func (c *recordingClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalKill)
}

func (c *recordingClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalOutput)
}

func (c *recordingClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalRelease)
}

func (c *recordingClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalWaitForExit)
}

type wireHarness struct {
	client *recordingClient
	conn   *acp.ClientSideConnection
	stderr *bytes.Buffer
}

func startWireHarness(t *testing.T, opts Options) *wireHarness {
	t.Helper()
	var stderr bytes.Buffer
	opts.Stderr = &stderr

	agentInR, agentInW := io.Pipe()
	agentOutR, agentOutW := io.Pipe()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, agentInR, agentOutW, opts)
	}()

	rc := newRecordingClient()
	conn := acp.NewClientSideConnection(rc, agentInW, agentOutR)
	t.Cleanup(func() {
		cancel()
		_ = agentInW.Close()
		_ = agentOutR.Close()
		_ = agentInR.Close()
		_ = agentOutW.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("ACP server exited with error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("ACP server did not exit cleanly")
		}
	})
	return &wireHarness{client: rc, conn: conn, stderr: &stderr}
}

func mustNewSession(t *testing.T, h *wireHarness, cwd string) acp.SessionId {
	t.Helper()
	resp, err := h.conn.NewSession(t.Context(), acp.NewSessionRequest{
		Cwd:        cwd,
		McpServers: []acp.McpServer{},
	})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}
	return resp.SessionId
}

func waitForCommands(t *testing.T, c *recordingClient, sid acp.SessionId) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if names := c.commandNames(sid); len(names) > 0 {
			return names
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for available_commands_update on session %s", sid)
	return nil
}

func newMockLlamaServer(t *testing.T, hits *atomic.Int64, completionReply func(body string, r *http.Request) string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		content := completionReply(string(raw), r)
		if r.Context().Err() != nil {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"finish_reason": "stop",
					"message":       map[string]any{"content": content},
				},
			},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInitialize(t *testing.T) {
	t.Parallel()
	h := startWireHarness(t, Options{Version: "0.1.0-test"})
	start := time.Now()
	resp, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Initialize took too long: %v", elapsed)
	}
	if resp.ProtocolVersion != acp.ProtocolVersionNumber {
		t.Fatalf("ProtocolVersion = %d, want %d", resp.ProtocolVersion, acp.ProtocolVersionNumber)
	}
	if resp.AgentInfo == nil {
		t.Fatal("AgentInfo is nil")
	}
	if resp.AgentInfo.Name != "yure" || resp.AgentInfo.Version != "0.1.0-test" {
		t.Fatalf("unexpected AgentInfo: %+v", resp.AgentInfo)
	}
	if resp.AgentInfo.Title == nil || !strings.Contains(*resp.AgentInfo.Title, "OpenOPPAI") {
		t.Fatalf("unexpected AgentInfo.Title: %v", resp.AgentInfo.Title)
	}

	hDef := startWireHarness(t, Options{})
	defResp, err := hDef.conn.Initialize(t.Context(), acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
	})
	if err != nil {
		t.Fatalf("default Initialize failed: %v", err)
	}
	if DefaultVersion != "0.1.1" || defResp.AgentInfo == nil || defResp.AgentInfo.Version != "0.1.1" {
		t.Fatalf("expected default AgentInfo.Version 0.1.1, got %+v (DefaultVersion=%q)", defResp.AgentInfo, DefaultVersion)
	}
}

func TestNewSessionAvailableCommands(t *testing.T) {
	t.Parallel()
	h := startWireHarness(t, Options{Adult: true})
	_, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	if err != nil {
		t.Fatal(err)
	}

	s1 := mustNewSession(t, h, t.TempDir())
	s2 := mustNewSession(t, h, t.TempDir())
	if s1 == "" || s2 == "" || s1 == s2 {
		t.Fatalf("expected distinct non-empty session IDs, got %q and %q", s1, s2)
	}

	got := waitForCommands(t, h.client, s1)
	want := []string{"ask", "fig", "fps", "physbone", "garment", "fold", "sweep", "doctor", "model"}
	if !slices.Equal(got, want) {
		t.Fatalf("available_commands = %v, want %v", got, want)
	}
}

func mustPromptText(t *testing.T, h *wireHarness, sid acp.SessionId, text string) (acp.PromptResponse, string, []recordedToolStart, []recordedToolUpdate) {
	t.Helper()
	h.client.resetSession(sid)
	resp, err := h.conn.Prompt(t.Context(), acp.PromptRequest{
		SessionId: sid,
		Prompt:    []acp.ContentBlock{acp.TextBlock(text)},
	})
	if err != nil {
		t.Fatalf("Prompt(%q) failed: %v", text, err)
	}
	msg, starts, updates := h.client.snapshot(sid)
	return resp, msg, starts, updates
}

func assertCompletedFigResult(t *testing.T, resp acp.PromptResponse, msg string, starts []recordedToolStart, updates []recordedToolUpdate) {
	t.Helper()
	if resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("StopReason = %q, want %q", resp.StopReason, acp.StopReasonEndTurn)
	}
	if len(starts) != 1 || starts[0].status != acp.ToolCallStatusInProgress {
		t.Fatalf("unexpected tool starts: %+v", starts)
	}
	if len(updates) != 1 || updates[0].status != acp.ToolCallStatusCompleted {
		t.Fatalf("unexpected tool updates: %+v", updates)
	}
	if !strings.Contains(msg, "-38.7%") || strings.Contains(msg, "\x1b") {
		t.Fatalf("unexpected /fig output (want -38.7%%, no ANSI):\n%s", msg)
	}
}

func TestAgeGateWithoutAdult(t *testing.T) {
	t.Parallel()
	var llmHits atomic.Int64
	srv := newMockLlamaServer(t, &llmHits, func(_ string, _ *http.Request) string {
		return "mock"
	})
	h := startWireHarness(t, Options{
		Adult:     false,
		LLMClient: ai.NewClient(srv.URL),
	})
	if _, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sid := mustNewSession(t, h, t.TempDir())

	// First prompt triggers age confirmation without running physics or LLM.
	resp, msg, starts, _ := mustPromptText(t, h, sid, "OpenOPPAIとは？")
	if resp.StopReason != acp.StopReasonEndTurn || len(starts) != 0 || llmHits.Load() != 0 {
		t.Fatalf("unexpected pre-confirm state: stop=%q starts=%d hits=%d", resp.StopReason, len(starts), llmHits.Load())
	}
	if !strings.Contains(msg, "Age confirmation / 年齢確認") ||
		!strings.Contains(msg, "Are you 18 or older?") ||
		!strings.Contains(msg, "あなたは 18 歳以上ですか？") ||
		!strings.Contains(msg, "NatuPy") {
		t.Fatalf("expected bilingual age gate disclosure message, got:\n%s", msg)
	}

	// Decline keeps the gate locked.
	_, msg, starts, _ = mustPromptText(t, h, sid, "いいえ")
	if len(starts) != 0 || llmHits.Load() != 0 || !strings.Contains(msg, "完了していません") {
		t.Fatalf("expected gate to stay locked on decline: starts=%d hits=%d msg=%q", len(starts), llmHits.Load(), msg)
	}

	// Affirmative unlocks the session.
	_, msg, _, _ = mustPromptText(t, h, sid, "はい")
	if !strings.Contains(msg, "確認が完了しました") {
		t.Fatalf("expected confirmation message, got:\n%s", msg)
	}

	// Subsequent /fig runs physics and reports -38.7% with tool_call lifecycle.
	resp, msg, starts, updates := mustPromptText(t, h, sid, "/fig 400 sports run_unseen")
	assertCompletedFigResult(t, resp, msg, starts, updates)
}

func TestAdultCommandsAndEncyclopedia(t *testing.T) {
	t.Parallel()
	srv := newMockLlamaServer(t, nil, func(body string, _ *http.Request) string {
		if strings.Contains(body, `"grammar"`) {
			return `{"action":"explain","volume_ml":743.54,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`
		}
		return "OpenOPPAI は関連する公開プロジェクトの総称です（モック解説）。"
	})

	dir := t.TempDir()
	csvPath := filepath.Join(dir, "drive.csv")
	csvData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.016,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.032,0,-9.81,0,0.1,0,0,0,0,0\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}

	h := startWireHarness(t, Options{
		Adult:     true,
		LLMClient: ai.NewClient(srv.URL),
	})
	if _, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sid := mustNewSession(t, h, dir)

	cases := []struct {
		name     string
		blocks   []acp.ContentBlock
		wantText string
		wantTool string
	}{
		{name: "fig_interpolated_500", blocks: []acp.ContentBlock{acp.TextBlock("/fig 500 none run_fitted")}, wantText: "[INTERPOLATED]", wantTool: "yure_fig"},
		{name: "fps", blocks: []acp.ContentBlock{acp.TextBlock("/fps")}, wantText: "30 FPS", wantTool: "yure_fps"},
		{name: "physbone", blocks: []acp.ContentBlock{acp.TextBlock("/physbone")}, wantText: "PB PHASE", wantTool: "yure_physbone"},
		{name: "garment", blocks: []acp.ContentBlock{acp.TextBlock("/garment")}, wantText: "SPORTS", wantTool: "yure_garment"},
		{name: "fold", blocks: []acp.ContentBlock{acp.TextBlock("/fold 400 none y 2.7 20")}, wantText: "FOLD (Half-Cycle Overlay)", wantTool: "yure_fold"},
		{name: "sweep", blocks: []acp.ContentBlock{acp.TextBlock("/sweep 743.54 none --freqs 2,3 --amps 5")}, wantText: "BPM", wantTool: "yure_sweep"},
		{name: "sweep_bra", blocks: []acp.ContentBlock{acp.TextBlock("/sweep 743.54 bra --axes x,y --freqs 2,3 --amps 5")}, wantText: "SWEEP DIFF", wantTool: "yure_sweep_diff"},
		{name: "doctor_rel", blocks: []acp.ContentBlock{acp.TextBlock("/doctor drive.csv")}, wantText: "診断サマリー", wantTool: "yure_doctor"},
		{name: "model", blocks: []acp.ContentBlock{acp.TextBlock("/model")}, wantText: "llama-server", wantTool: "yure_model_status"},
		{
			name:     "encyclopedia_nl",
			blocks:   []acp.ContentBlock{acp.TextBlock("OpenOPPAIとは？")},
			wantText: "モック解説",
			wantTool: "yure_encyclopedia_rag",
		},
		{
			name: "embedded_resource_text",
			blocks: []acp.ContentBlock{
				acp.ResourceBlock(acp.EmbeddedResourceResource{
					TextResourceContents: &acp.TextResourceContents{
						Uri:  "file:///tmp/q.txt",
						Text: "/ask OpenOPPAIとは？",
					},
				}),
			},
			wantText: "モック解説",
			wantTool: "yure_encyclopedia_rag",
		},
	}

	for _, tc := range cases {
		h.client.resetSession(sid)
		resp, err := h.conn.Prompt(t.Context(), acp.PromptRequest{
			SessionId: sid,
			Prompt:    tc.blocks,
		})
		if err != nil {
			t.Fatalf("%s: Prompt failed: %v", tc.name, err)
		}
		if resp.StopReason != acp.StopReasonEndTurn {
			t.Fatalf("%s: StopReason = %q, want %q", tc.name, resp.StopReason, acp.StopReasonEndTurn)
		}
		msg, starts, updates := h.client.snapshot(sid)
		if len(starts) != 1 || starts[0].name != tc.wantTool {
			t.Fatalf("%s: expected tool %q, got %+v", tc.name, tc.wantTool, starts)
		}
		if len(updates) != 1 || updates[0].status != acp.ToolCallStatusCompleted {
			t.Fatalf("%s: expected completed tool update, got %+v", tc.name, updates)
		}
		if !strings.Contains(msg, tc.wantText) || strings.Contains(msg, "\x1b") {
			t.Fatalf("%s: output missing %q or contained ANSI:\n%s", tc.name, tc.wantText, msg)
		}
	}
}

func TestCancelInFlightPrompt(t *testing.T) {
	t.Parallel()
	inCompletion := make(chan struct{}, 1)
	srv := newMockLlamaServer(t, nil, func(_ string, r *http.Request) string {
		select {
		case inCompletion <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		return ""
	})

	h := startWireHarness(t, Options{
		Adult:     true,
		LLMClient: ai.NewClient(srv.URL),
	})
	if _, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sid := mustNewSession(t, h, t.TempDir())

	promptDone := make(chan acp.PromptResponse, 1)
	promptErr := make(chan error, 1)
	go func() {
		resp, err := h.conn.Prompt(t.Context(), acp.PromptRequest{
			SessionId: sid,
			Prompt:    []acp.ContentBlock{acp.TextBlock("OpenOPPAIとは？")},
		})
		promptDone <- resp
		promptErr <- err
	}()

	select {
	case <-inCompletion:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for mock LLM completion request")
	}

	if err := h.conn.Cancel(t.Context(), acp.CancelNotification{SessionId: sid}); err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}

	select {
	case err := <-promptErr:
		resp := <-promptDone
		if err != nil {
			t.Fatalf("expected nil error on cancelled prompt, got %v", err)
		}
		if resp.StopReason != acp.StopReasonCancelled {
			t.Fatalf("StopReason = %q, want %q", resp.StopReason, acp.StopReasonCancelled)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cancelled prompt to return")
	}
}

func TestServerCloseCleansUpManagedLLM(t *testing.T) {
	t.Parallel()
	var cleanups atomic.Int64
	srv := NewServer(Options{Adult: true})
	srv.ensureClientFn = func(_ context.Context, _ ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		return ai.NewClient("http://127.0.0.1:1"), func() { cleanups.Add(1) }, "[yure] test sidecar", nil
	}

	if _, err := srv.ensureLLM(t.Context()); err != nil {
		t.Fatalf("ensureLLM failed: %v", err)
	}
	if _, err := srv.ensureLLM(t.Context()); err != nil {
		t.Fatalf("second ensureLLM failed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func assertInterpRawOutput(t *testing.T, label string, raw map[string]any) {
	t.Helper()
	if raw["evidence"] != "INTERPOLATED" || raw["interp_lo_ml"] != 400.0 || raw["interp_hi_ml"] != 534.21 {
		t.Fatalf("unexpected %s rawOutput: %#v", label, raw)
	}
}

func assertSanitizedModelCommand(t *testing.T, h *wireHarness, sid acp.SessionId) {
	t.Helper()
	_, modelMsg, _, modelUpdates := mustPromptText(t, h, sid, "/model")
	for _, secret := range []string{"user:secret", "secret", "token=xyz"} {
		if strings.Contains(modelMsg, secret) {
			t.Fatalf("/model markdown leaked %q:\n%s", secret, modelMsg)
		}
		if got, _ := modelUpdates[0].rawOutput["llm_url"].(string); strings.Contains(got, secret) {
			t.Fatalf("/model rawOutput llm_url leaked %q: %q", secret, got)
		}
	}
	if got := modelUpdates[0].rawOutput["llm_url"]; got != "http://127.0.0.1:8080" {
		t.Fatalf("unexpected sanitized llm_url: %#v", got)
	}
}

func TestInterpolatedRawOutputDefaultsAndSanitizedModel(t *testing.T) {
	t.Parallel()
	h := startWireHarness(t, Options{
		Adult:            true,
		DefaultVolume:    500,
		DefaultCondition: "bra",
		LLMClient:        ai.NewClient("http://user:secret@127.0.0.1:8080?token=xyz"),
	})
	if _, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sid := mustNewSession(t, h, t.TempDir())

	// /garment 500 should report [INTERPOLATED] and [INTERP/DOUBT] without contradictory [DOUBTFUL].
	_, msg, _, updates := mustPromptText(t, h, sid, "/garment 500")
	if !strings.Contains(msg, "[INTERPOLATED]") || !strings.Contains(msg, "[INTERP/DOUBT]") || strings.Contains(msg, "[DOUBTFUL]") {
		t.Fatalf("unexpected /garment 500 badges:\n%s", msg)
	}
	assertInterpRawOutput(t, "/garment 500", updates[0].rawOutput)

	// /fps, /physbone, /fold, /sweep at 500 mL carry evidence and interpolation bounds.
	for _, cmd := range []string{"/fps 500", "/physbone 500", "/fold", "/sweep --freqs 2,3 --amps 5"} {
		_, _, _, upd := mustPromptText(t, h, sid, cmd)
		ro := upd[0].rawOutput
		assertInterpRawOutput(t, cmd, ro)
		if (cmd == "/fold" || cmd == "/sweep --freqs 2,3 --amps 5") && (ro["volume_ml"] != 500.0 || ro["condition"] != "bra") {
			t.Fatalf("%s did not inherit session defaults (500, bra): %#v", cmd, ro)
		}
	}
	assertSanitizedModelCommand(t, h, sid)
}

func TestModelHealthCheckAndEnglishMode(t *testing.T) {
	t.Parallel()
	// Healthy server -> llm_ready: true
	okSrv := newMockLlamaServer(t, nil, func(_ string, _ *http.Request) string { return "ok" })
	hOK := startWireHarness(t, Options{
		Adult:     true,
		Lang:      config.LangEN,
		LLMClient: ai.NewClient(okSrv.URL),
	})
	if _, err := hOK.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sidOK := mustNewSession(t, hOK, t.TempDir())
	_, msgOK, _, updOK := mustPromptText(t, hOK, sidOK, "/model")
	if updOK[0].rawOutput["llm_ready"] != true || !strings.Contains(msgOK, "yure Local Model Status") {
		t.Fatalf("expected llm_ready=true and EN heading, got ready=%#v msg=%q", updOK[0].rawOutput["llm_ready"], msgOK)
	}
	_, badMsg, _, _ := mustPromptText(t, hOK, sidOK, "/fig --bogus-flag")
	if !strings.Contains(badMsg, "argument error:") {
		t.Fatalf("expected EN argument error, got %q", badMsg)
	}

	// Unreachable server -> llm_ready: false + EN offline /ask.
	hDown := startWireHarness(t, Options{
		Adult:     true,
		Lang:      config.LangEN,
		LLMClient: ai.NewClient("http://127.0.0.1:1"),
	})
	if _, err := hDown.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sidDown := mustNewSession(t, hDown, t.TempDir())
	_, msgDown, _, updDown := mustPromptText(t, hDown, sidDown, "/model")
	if updDown[0].rawOutput["llm_ready"] != false || !strings.Contains(msgDown, "offline") {
		t.Fatalf("expected llm_ready=false when server unreachable, got ready=%#v msg=%q", updDown[0].rawOutput["llm_ready"], msgDown)
	}
	_, askMsg, _, _ := mustPromptText(t, hDown, sidDown, "/ask 400mL running")
	if !strings.Contains(askMsg, "not a direct human measurement") || !strings.Contains(askMsg, "To connect a local model") {
		t.Fatalf("expected EN offline /ask output, got:\n%s", askMsg)
	}

	// HTTP 503 server -> llm_ready: false via lazy ensureClientFn.
	srv503 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv503.Close()
	s := NewServer(Options{Adult: true, Lang: config.LangEN})
	s.ensureClientFn = func(_ context.Context, _ ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		return ai.NewClient(srv503.URL), func() {}, "loading", nil
	}
	if _, err := s.ensureLLM(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, _, ready := s.currentLLMInfo(t.Context()); ready {
		t.Fatal("expected currentLLMInfo ready=false for HTTP 503 server")
	}
}

func TestEnglishSlashCommandSummariesHaveNoJapanese(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "drive.csv")
	csvData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.016,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.032,0,-9.81,0,0.1,0,0,0,0,0\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}
	h := startWireHarness(t, Options{
		Adult:     true,
		Lang:      config.LangEN,
		LLMClient: ai.NewClient("http://127.0.0.1:1"),
	})
	if _, err := h.conn.Initialize(t.Context(), acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	sid := mustNewSession(t, h, dir)

	cases := []struct {
		cmd  string
		want string
	}{
		{cmd: "/fig 743.54 none run_fitted", want: "**Case**:"},
		{cmd: "/fps 743.54 none run_fitted", want: "**FPS Comparison**:"},
		{cmd: "/physbone 743.54 none run_fitted", want: "**PhysBone Comparison**:"},
		{cmd: "/garment 743.54 run_fitted", want: "**Garment Comparison (NONE | BRA | SPORTS)**:"},
		{cmd: "/garment 400 run_unseen", want: "unverified/doubtful in NatuPy v0.1.0"},
		{cmd: "/fold 400 none y 2.7 20", want: "**Half-Cycle Overlay Analysis**:"},
		{cmd: "/sweep 743.54 none --freqs 2,3 --amps 5", want: "**Nonlinear Resonance Map**:"},
		{cmd: "/sweep 743.54 bra --axes x,y --freqs 2,3 --amps 5", want: "**Axis Suppression Sweep**:"},
		{cmd: "/doctor drive.csv", want: "**Diagnostic Summary**:"},
	}

	for _, tc := range cases {
		_, msg, _, updates := mustPromptText(t, h, sid, tc.cmd)
		if len(updates) != 1 || updates[0].status != acp.ToolCallStatusCompleted {
			t.Fatalf("%s: expected completed tool update, got %+v", tc.cmd, updates)
		}
		if !strings.Contains(msg, tc.want) {
			t.Fatalf("%s: missing %q in:\n%s", tc.cmd, tc.want, msg)
		}
		for _, r := range msg {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) {
				t.Fatalf("%s: leaked Japanese rune %q in EN output:\n%s", tc.cmd, r, msg)
			}
		}
	}
}
