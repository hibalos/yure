package ai

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/physics"
)

func TestFallbackPlan(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		query      string
		wantAction string
		wantVol    float64
		wantCond   string
		wantAxis   string
	}{
		{name: "default", query: "explain sway", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "sweep_bra_400_x", query: "400mL ブラの横揺れ共振をスイープして", wantAction: actionSweep, wantVol: 400, wantCond: physics.CondBra, wantAxis: "x"},
		{name: "fold_sports_300", query: "300mL スポブラの非対称反転を確認", wantAction: actionFold, wantVol: 300, wantCond: physics.CondSports, wantAxis: "y"},
		{name: "nfd_sports_300", query: "300mL スホ\u309aフ\u3099ラの非対称反転", wantAction: actionFold, wantVol: 300, wantCond: physics.CondSports, wantAxis: "y"},
		{name: "bikini_534", query: "534.21 bikini run", wantAction: actionFig, wantVol: 534.21, wantCond: physics.CondBikini, wantAxis: "y"},
		{name: "round_860", query: "860mL 走行", wantAction: actionFig, wantVol: 859.93, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "round_985", query: "985 mL 走行", wantAction: actionFig, wantVol: 984.55, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "round_744", query: "744mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "round_743", query: "743mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "round_635", query: "635mL 走行", wantAction: actionFig, wantVol: 635.07, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "round_534", query: "534mL 走行", wantAction: actionFig, wantVol: 534.21, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_percent_100", query: "100%の力で走る", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_year_2009", query: "Scurr 2009年の論文", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_hz_200", query: "200Hzの振動", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_naturust", query: "NatuRustやFORM-SoftBodyとの違いは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_evolved_bra", query: "evolved-bra とは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_sports_weakness", query: "スポーツブラ走行の弱点は？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_naturust_symplect3d", query: "NatuRustとsymplect3dの違いは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_bra_direction", query: "ブラ効果の方向・共振周波数依存とは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := FallbackPlan(tt.query)
			if got.Action != tt.wantAction || got.VolumeML != tt.wantVol || got.Condition != tt.wantCond || got.Axis != tt.wantAxis {
				t.Fatalf("FallbackPlan(%q) = %+v", tt.query, got)
			}
		})
	}
}

func TestExperimentPlanValidate(t *testing.T) {
	t.Parallel()
	valid := ExperimentPlan{
		Action:    actionFold,
		VolumeML:  743.54,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		Axis:      "y",
		AmpMS2:    20.0,
		FreqHz:    2.7,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid plan, got %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*ExperimentPlan)
	}{
		{name: "bad_action", mutate: func(p *ExperimentPlan) { p.Action = "bogus" }},
		{name: "bad_volume", mutate: func(p *ExperimentPlan) { p.VolumeML = 450 }},
		{name: "bad_cond", mutate: func(p *ExperimentPlan) { p.Condition = "corset" }},
		{name: "bad_motion", mutate: func(p *ExperimentPlan) { p.Motion = "jump" }},
		{name: "bad_axis", mutate: func(p *ExperimentPlan) { p.Axis = "w" }},
		{name: "amp_low", mutate: func(p *ExperimentPlan) { p.AmpMS2 = 0 }},
		{name: "amp_high", mutate: func(p *ExperimentPlan) { p.AmpMS2 = 60 }},
		{name: "freq_low", mutate: func(p *ExperimentPlan) { p.FreqHz = 0.1 }},
		{name: "freq_high", mutate: func(p *ExperimentPlan) { p.FreqHz = 15 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := valid
			tc.mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestAskRequiresAdult(t *testing.T) {
	t.Parallel()
	c := NewClient("http://127.0.0.1:1")
	_, err := c.Ask(t.Context(), "test", false, false)
	if !errors.Is(err, physics.ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
}

const fallbackHeaderPrefix = "PLAN: FALLBACK (reason:"

func TestAskOfflineFallback(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"message":"Loading model"}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	out, err := c.Ask(t.Context(), "400mL ストラップの非対称", true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fallbackHeaderPrefix, "503", "loading", "FOLD (Half-Cycle Overlay)", "GROUNDED METRICS", "LOCAL RAG CONTEXT"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in offline answer:\n%s", want, out)
		}
	}
}

func TestAskOnlineAndInvalidPlanFallback(t *testing.T) {
	t.Parallel()
	const profileHeader = "SIDE PROFILE (Z-Y projected, virtual chest wall)"
	tests := []struct {
		name         string
		planJSON     string
		finishReason string
		wantHeader   string
		wantOut      string
	}{
		{
			name:       "valid_fig_plan",
			planJSON:   `{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
			wantHeader: "PLAN: LLM",
			wantOut:    profileHeader,
		},
		{
			name:       "strips_think_block",
			planJSON:   `<think>internal reasoning</think>{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
			wantHeader: "PLAN: LLM",
			wantOut:    profileHeader,
		},
		{
			name:         "truncated_plan_falls_back",
			planJSON:     `{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
			finishReason: "length",
			wantHeader:   fallbackHeaderPrefix,
			wantOut:      profileHeader,
		},
		{
			name:       "invalid_json_falls_back",
			planJSON:   `{not valid json`,
			wantHeader: fallbackHeaderPrefix,
			wantOut:    profileHeader,
		},
		{
			name:       "invalid_plan_fields_falls_back",
			planJSON:   `{"action":"fig","volume_ml":450,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
			wantHeader: fallbackHeaderPrefix,
			wantOut:    profileHeader,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			callCount := 0
			var captured []chatReq
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == healthPath {
					w.WriteHeader(http.StatusOK)
					return
				}
				var req chatReq
				_ = json.NewDecoder(r.Body).Decode(&req)
				captured = append(captured, req)

				callCount++
				content := "grounded test explanation"
				finish := "stop"
				if callCount == 1 {
					content = tt.planJSON
					if tt.finishReason != "" {
						finish = tt.finishReason
					}
				}
				resp := map[string]any{
					"choices": []map[string]any{
						{
							"finish_reason": finish,
							"message":       map[string]string{"content": content},
						},
					},
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(resp)
			}))
			defer srv.Close()

			c := NewClient(srv.URL)
			out, err := c.Ask(t.Context(), "400mL スホ\u309aフ\u3099ラ run", true, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tt.wantHeader, tt.wantOut, "yure AI (local llama-server)", "grounded test explanation"} {
				if !strings.Contains(out, want) {
					t.Fatalf("expected %q in online answer:\n%s", want, out)
				}
			}
			if len(captured) < 2 {
				t.Fatalf("expected 2 LLM requests, got %d", len(captured))
			}
			if captured[0].ChatTemplateKwargs["enable_thinking"] != false {
				t.Fatalf("expected enable_thinking=false, got %#v", captured[0].ChatTemplateKwargs)
			}
			if len(captured[0].Stop) == 0 {
				t.Fatalf("expected stop tokens on planner request")
			}
			if !strings.Contains(captured[0].Messages[1].Content, "スポブラ") {
				t.Fatalf("expected NFC normalized user prompt, got %q", captured[0].Messages[1].Content)
			}
			if captured[1].MinP != 0.06 || captured[1].DryMultiplier != 0.8 {
				t.Fatalf("unexpected explain sampling params: min_p=%g dry=%g", captured[1].MinP, captured[1].DryMultiplier)
			}
		})
	}
}

func TestAskExplainEncyclopediaMode(t *testing.T) {
	t.Parallel()
	callCount := 0
	var explainReq chatReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		var req chatReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		callCount++
		content := "NatuRust は Rust 移植版で高速です。"
		if callCount == 1 {
			content = `{"action":"explain","volume_ml":743.54,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`
		} else {
			explainReq = req
		}
		resp := map[string]any{
			"choices": []map[string]any{
				{"finish_reason": "stop", "message": map[string]string{"content": content}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	out, err := c.Ask(t.Context(), "NatuRustとNatuPyの違いは？", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "GROUNDED METRICS") || strings.Contains(out, "SIDE PROFILE") {
		t.Fatalf("encyclopedia answer should not inject unrelated metrics or figure:\n%s", out)
	}
	if !strings.Contains(out, "action=explain (OpenOPPAI encyclopedia)") {
		t.Fatalf("expected encyclopedia header:\n%s", out)
	}
	explainPrompt := explainReq.Messages[1].Content
	if strings.Contains(explainPrompt, "METRICS:") {
		t.Fatalf("explain prompt should omit METRICS block, got:\n%s", explainPrompt)
	}
	if !strings.Contains(explainPrompt, "NatuRust") {
		t.Fatalf("expected NatuRust RAG context in explain prompt, got:\n%s", explainPrompt)
	}
	if explainReq.Messages[0].Content != EncyclopediaSystemPrompt || explainReq.MaxTokens != encyclopediaMaxTokens || explainReq.Temperature != encyclopediaTemp {
		t.Fatalf("unexpected encyclopedia request params: sys=%q max=%d temp=%g", explainReq.Messages[0].Content, explainReq.MaxTokens, explainReq.Temperature)
	}
}

func TestBuildFigMetricsJSONIncludesDeltaPtPPct(t *testing.T) {
	t.Parallel()
	act, err := physics.SimulatePreset(physics.Options{VolumeML: 400, Condition: physics.CondSports, Adult: true}, physics.MotionRunUnseen)
	if err != nil {
		t.Fatal(err)
	}
	tw, err := physics.SimulatePreset(physics.Options{VolumeML: 400, Condition: physics.CondSports, Adult: true, Parts: new(physics.LinearTwinParts())}, physics.MotionRunUnseen)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := BuildFigMetricsJSON(act, tw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `"delta_ptp_pct":-38.7`) {
		t.Fatalf("expected delta_ptp_pct -38.7 in %s", raw)
	}
}

func TestIsKnowledgeQueryAndExplainKnowledge(t *testing.T) {
	t.Parallel()
	if !IsKnowledgeQuery("NatuRustとsymplect3dの違いは？") {
		t.Fatal("expected encyclopedia query to be detected")
	}
	if IsKnowledgeQuery("この画面ではなぜ下に沈まない？") {
		t.Fatal("expected live-screen query not to be treated as pure encyclopedia")
	}
	offline := (*Client)(nil).ExplainKnowledge(t.Context(), "Scurr 2009の論文について")
	if offline.FromLLM || !strings.Contains(offline.Text, "Scurr") {
		t.Fatalf("unexpected offline ExplainKnowledge result: %+v", offline)
	}
}
