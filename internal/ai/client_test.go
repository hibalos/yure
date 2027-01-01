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
		{name: "interp_500ml", query: "500mL 走行", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "interp_680_ml", query: "680 mL bra", wantAction: actionFig, wantVol: 680, wantCond: physics.CondBra, wantAxis: "y"},
		{name: "interp_450ml", query: "450ml sweep", wantAction: actionSweep, wantVol: 450, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "interp_400_5ml", query: "400.5mL 走行", wantAction: actionFig, wantVol: 400.5, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "interp_399ml", query: "399mL 走行", wantAction: actionFig, wantVol: 399, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "interp_535ml", query: "535mL 走行", wantAction: actionFig, wantVol: 535, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_99ml_out_of_range", query: "99mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_985_5ml_out_of_range", query: "985.5mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_negative_500ml", query: "-500mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_negative_100", query: "-100 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_200_bpm", query: "200 bpm 走行", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_100_percent", query: "100 percent force", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_300_frames", query: "300 frames trace", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_200_steps", query: "200 steps sim", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "cue_volume_en_no_unit", query: "set volume to 500", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "cue_volume_jp_no_unit", query: "体積を500にして", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "cue_volume_not_next_number", query: "体積と歩調168の関係", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_interp_under_98ml", query: "98mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_interp_over_1000ml", query: "1000mL 走行", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_percent_100", query: "100%の力で走る", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_year_2009", query: "Scurr 2009年の論文", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "ignore_hz_200", query: "200Hzの振動", wantAction: actionFig, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_naturust", query: "NatuRustやFORM-SoftBodyとの違いは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_evolved_bra", query: "evolved-bra とは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_sports_weakness", query: "スポーツブラ走行の弱点は？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_naturust_symplect3d", query: "NatuRustとsymplect3dの違いは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "encyclopedia_bra_direction", query: "ブラ効果の方向・共振周波数依存とは？", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "nobura_500_run", query: "500mL ノーブラ 走行", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "branashi_500_run", query: "500mL ブラなし 走行", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "branashi_kanji_500_run", query: "500mL ブラ無し 走行", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "no_bra_en_500_run", query: "500mL no bra run", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "without_bra_en_500_run", query: "500mL without bra run", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "none_en_500_run", query: "500mL none run", wantAction: actionFig, wantVol: 500, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "free_sway_concept_en", query: "What is free sway?", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
		{name: "what_is_natupy_en", query: "What is NatuPy?", wantAction: actionExplain, wantVol: 743.54, wantCond: physics.CondNone, wantAxis: "y"},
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
		{name: "bad_volume", mutate: func(p *ExperimentPlan) { p.VolumeML = 50 }},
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
			planJSON:   `{"action":"fig","volume_ml":50,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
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
				finish := testFinishStop
				if callCount == 1 {
					content = tt.planJSON
					if tt.finishReason != "" {
						finish = tt.finishReason
					}
				}
				encodeFakeChoice(w, finish, content)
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
	if !IsKnowledgeQuery("What is NatuPy?") {
		t.Fatal("expected English NatuPy encyclopedia query to be detected")
	}
	if IsKnowledgeQuery("この画面ではなぜ下に沈まない？") {
		t.Fatal("expected live-screen query not to be treated as pure encyclopedia")
	}
	if IsKnowledgeQuery("What is the current frame displacement?") {
		t.Fatal("expected English live-frame query not to be treated as pure encyclopedia")
	}
	offline := (*Client)(nil).ExplainKnowledge(t.Context(), "Scurr 2009の論文について")
	if offline.FromLLM || !strings.Contains(offline.Text, "Scurr") {
		t.Fatalf("unexpected offline ExplainKnowledge result: %+v", offline)
	}
}

func TestEnglishKnowledgeCoverageAndFreeSwayAsk(t *testing.T) {
	t.Parallel()
	enOffline := (*Client)(nil).ExplainKnowledgeWithLang(t.Context(), "What is NatuPy?", "en")
	if enOffline.FromLLM || !strings.Contains(enOffline.Text, "NatuPy v0.1.0") || isMostlyJapanese(enOffline.Text) {
		t.Fatalf("unexpected EN offline ExplainKnowledge result: %+v", enOffline)
	}
	// Every embedded card must map to an English summary with no Japanese text.
	for _, ch := range LoadChunks() {
		sum := formatEnglishKnowledgeSummary([]Chunk{ch})
		if strings.Contains(sum, "Japanese originals") || isMostlyJapanese(sum) {
			t.Fatalf("card %q missing English knowledge mapping: %s", ch.Title, sum)
		}
	}
	// Offline EN Ask should also emit English summaries without Japanese originals note.
	c := NewClient("http://127.0.0.1:1")
	askOut, err := c.AskWithLensLang(t.Context(), "What is NatuPy?", "", "en", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(askOut, "Japanese originals") || !strings.Contains(askOut, "NatuPy v0.1.0") || isMostlyJapanese(askOut) {
		t.Fatalf("unexpected EN offline Ask output:\n%s", askOut)
	}
	fsAsk, err := c.AskWithLensLang(t.Context(), "What is free sway?", "", "en", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fsAsk, "NOT local contact FEM") || isMostlyJapanese(fsAsk) {
		t.Fatalf("unexpected EN free sway Ask output:\n%s", fsAsk)
	}
}

func TestSingleInterpolatedVolumeAndSanitizedOfflineURL(t *testing.T) {
	t.Parallel()
	if vol, ok := extractSingleInterpolatedVolumeML("500mLにして"); !ok || vol != 500 {
		t.Fatalf("expected single interpolated 500, got (%g, %t)", vol, ok)
	}
	if _, ok := extractSingleInterpolatedVolumeML("400mLと500mLを比較して"); ok {
		t.Fatal("expected multiple volume mentions to return false")
	}
	if _, ok := extractSingleInterpolatedVolumeML("400.5mL"); !ok {
		t.Fatal("expected 400.5mL to be treated as interpolated")
	}
	if _, ok := extractSingleInterpolatedVolumeML("400mL"); ok {
		t.Fatal("expected discrete 400mL to return false")
	}

	c := NewClient("http://user:secret@127.0.0.1:1?token=abc")
	out, err := c.Ask(t.Context(), "400mL 走行", true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"user:secret", "secret", "token=abc"} {
		if strings.Contains(out, secret) {
			t.Fatalf("offline Ask leaked %q:\n%s", secret, out)
		}
	}
}

func TestResolvePlanPreservesExplainAndNegation(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		encodeFakeChoice(w, testFinishStop, `{"action":"explain","volume_ml":743.54,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res := c.resolvePlan(t.Context(), "500mLとは？", true, "")
	if res.plan.Action != actionExplain || res.plan.VolumeML != 743.54 {
		t.Fatalf("expected explain plan untouched for 500mL question, got %+v", res.plan)
	}
	resNeg := c.resolvePlan(t.Context(), "500mLに変更しないで説明して", true, "")
	if resNeg.plan.VolumeML != 743.54 {
		t.Fatalf("expected negation query not to rewrite VolumeML, got %+v", resNeg.plan)
	}
}

func TestResolvePlanOverridesExplicitSingleDiscreteVolume(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		encodeFakeChoice(w, testFinishStop, `{"action":"fig","volume_ml":300,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	for _, tc := range []struct {
		query   string
		wantVol float64
	}{
		{query: "743.54mL ノーブラ 走行", wantVol: 743.54},
		{query: "400mL 走行", wantVol: 400},
		{query: "743mL 走行", wantVol: 743.54},
		{query: "400mLに変更しないで説明して", wantVol: 300},
		{query: "400mLと743.54mLを比較して", wantVol: 300},
	} {
		res := c.resolvePlan(t.Context(), tc.query, true, "")
		if !res.fromLLM || res.plan.VolumeML != tc.wantVol {
			t.Fatalf("resolvePlan(%q) = %+v, want vol=%g", tc.query, res.plan, tc.wantVol)
		}
	}

	explainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		encodeFakeChoice(w, testFinishStop, `{"action":"explain","volume_ml":300,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`)
	}))
	defer explainSrv.Close()
	expRes := NewClient(explainSrv.URL).resolvePlan(t.Context(), "400mLとは？", true, "")
	if expRes.plan.Action != actionExplain || expRes.plan.VolumeML != 300 {
		t.Fatalf("expected explain plan untouched for 400mL question, got %+v", expRes.plan)
	}
}

func TestLensGroundedMetricsIncludeEvidenceAndInterpBounds(t *testing.T) {
	t.Parallel()
	for _, lens := range []string{"garment", "fps", "physbone"} {
		_, mj, err := executePlan(ExperimentPlan{
			Action:    actionFig,
			VolumeML:  500,
			Condition: physics.CondNone,
			Motion:    string(physics.MotionRunFitted),
			Axis:      "y",
			AmpMS2:    20,
			FreqHz:    2.7,
			Lens:      lens,
		}, false)
		if err != nil {
			t.Fatalf("lens %s failed: %v", lens, err)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(mj), &m); err != nil {
			t.Fatalf("lens %s invalid json %q: %v", lens, mj, err)
		}
		if m["evidence"] != string(physics.EvidenceInterpolated) {
			t.Fatalf("lens %s expected evidence=INTERPOLATED, got %#v", lens, m)
		}
		if m["interp_lo_ml"] != 400.0 || m["interp_hi_ml"] != 534.21 {
			t.Fatalf("lens %s expected interp bounds 400..534.21, got %#v", lens, m)
		}
		if lens == "garment" && m["sports_evidence"] != string(physics.EvidenceInterpolated) {
			t.Fatalf("garment lens expected sports_evidence=INTERPOLATED, got %#v", m)
		}
	}
}

func TestValidateGroundedAnswer(t *testing.T) {
	t.Parallel()
	interpMeta := groundedCheckMeta{
		Mode:         actionFig,
		VolumeML:     500,
		Condition:    physics.CondNone,
		Motion:       string(physics.MotionRunFitted),
		Evidence:     physics.EvidenceInterpolated,
		Interpolated: true,
		InterpLoML:   400,
		InterpHiML:   534.21,
	}
	doubtMeta := groundedCheckMeta{
		Mode:      actionFig,
		VolumeML:  400,
		Condition: physics.CondSports,
		Motion:    string(physics.MotionRunUnseen),
		Evidence:  physics.EvidenceDoubtful,
		Doubtful:  true,
	}
	noneFEMMeta := groundedCheckMeta{
		Mode:      actionFig,
		VolumeML:  743.54,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		Evidence:  physics.EvidenceFEM,
	}

	rejectCases := []struct {
		name string
		ans  string
		meta groundedCheckMeta
	}{
		{name: "interp_claimed_model", ans: "根拠レベルは MODEL です。", meta: interpMeta},
		{name: "interp_claimed_fem", ans: "根拠レベルは FEM で直接検証されています。", meta: interpMeta},
		{name: "interp_claimed_fem_verified_en", ans: "This result is FEM-verified.", meta: interpMeta},
		{name: "doubtful_claimed_fem", ans: "根拠レベル: FEM です。", meta: doubtMeta},
		{name: "doubtful_claimed_model_en", ans: "Evidence level is MODEL.", meta: doubtMeta},
		{name: "none_claimed_sports_kv", ans: "condition=sports の結果です。", meta: noneFEMMeta},
		{name: "none_claimed_bra_jp", ans: "ブラ条件での動きは抑制されます。", meta: noneFEMMeta},
		{name: "none_claimed_bikini_en", ans: "In the bikini condition, displacement drops.", meta: noneFEMMeta},
		{name: "rune_repeat", ans: "片片片方向のストラップです。", meta: noneFEMMeta},
		{name: "phrase_repeat", ans: "片方向片方向片方向の挙動です。", meta: noneFEMMeta},
		{name: "hallucinated_unicode_flag", ans: "yure fig --f₁ 2.7 で確認できます。", meta: noneFEMMeta},
		{name: "hallucinated_unknown_flag", ans: "yure fig --bogus-flag で確認できます。", meta: noneFEMMeta},
		{name: "leaked_think_tag", ans: "<think>hidden</think>通常解説", meta: noneFEMMeta},
	}
	for _, tc := range rejectCases {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, tc.meta); ok {
				t.Fatalf("expected rejection for %q, got ok=true", tc.ans)
			} else if reason == "" {
				t.Fatalf("expected non-empty rejection reason for %q", tc.ans)
			}
		})
	}

	acceptCases := []struct {
		name string
		ans  string
		meta groundedCheckMeta
	}{
		{name: "interp_ok", ans: "根拠レベルは INTERPOLATED（400–534.21 mL）で FEM-verified ではありません。", meta: interpMeta},
		{name: "doubtful_ok", ans: "根拠レベルは DOUBTFUL です。スポーツブラ条件で過小評価があります。", meta: doubtMeta},
		{name: "comparison_condition_allowed", ans: "743.54mL/none の結果です。スポーツブラと比較すると振れ幅が大きめです。", meta: noneFEMMeta},
		{name: "valid_cli_flag_allowed", ans: "yure fig --adult --volume 743.54 --condition none で再現できます。", meta: noneFEMMeta},
	}
	for _, tc := range acceptCases {
		t.Run("accept_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, tc.meta); !ok {
				t.Fatalf("expected acceptance for %q, got rejected: %s", tc.ans, reason)
			}
		})
	}
}

func TestAskOutOfRangeVolumeReturnsError(t *testing.T) {
	t.Parallel()
	c := NewClient("http://127.0.0.1:1")
	for _, q := range []string{"99mL 走行", "50mL running", "1200mL 走行", "-500mL 走行", "985.5mL 走行", "volume 50"} {
		if _, err := c.Ask(t.Context(), q, true, false); err == nil || !strings.Contains(err.Error(), "984.55") {
			t.Fatalf("expected out-of-range error for %q, got %v", q, err)
		}
		if _, err := c.AskWithLensLang(t.Context(), q, "", "en", true, false); err == nil || !strings.Contains(err.Error(), "out of supported range") {
			t.Fatalf("expected EN out-of-range error for %q, got %v", q, err)
		}
	}

	// Non-volume numbers and integer shorthand 985 mL must remain allowed.
	for _, q := range []string{"985mL 走行", "100%の力で走る", "Scurr 2009年の論文", "200Hzの振動", "200 bpm 走行"} {
		if _, err := c.Ask(t.Context(), q, true, false); err != nil {
			t.Fatalf("expected %q to be allowed, got err=%v", q, err)
		}
	}
}

func TestAskMultiVolumeComparison(t *testing.T) {
	t.Parallel()
	c := NewClient("http://127.0.0.1:1")
	const interpEv = string(physics.EvidenceInterpolated)
	for _, tc := range []struct {
		lang  string
		query string
		wants []string
	}{
		{lang: "ja", query: "400mLと500mLを比較して", wants: []string{"volumes=[400, 500] mL", "400 mL", "500 mL", "FEM", interpEv, "人体での直接実測ではありません"}},
		{lang: "en", query: "Compare 400mL and 500mL when running.", wants: []string{"volumes=[400, 500] mL", "MULTI-VOLUME COMPARISON", "400 mL", "500 mL", "FEM", interpEv, "not a direct human measurement"}},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			t.Parallel()
			out, err := c.AskWithLensLang(t.Context(), tc.query, "", tc.lang, true, false)
			if err != nil {
				t.Fatalf("Ask(%q) failed: %v", tc.query, err)
			}
			for _, w := range tc.wants {
				if !strings.Contains(out, w) {
					t.Fatalf("multi-volume %s output missing %q:\n%s", tc.lang, w, out)
				}
			}
		})
	}
}

func TestExplicitMotionPreservedOnlineAndOffline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query string
		want  string
	}{
		{query: "400mL run_unseen", want: string(physics.MotionRunUnseen)},
		{query: "400mL 未学習の走行", want: string(physics.MotionRunUnseen)},
		{query: "400mL 学習済み走行", want: string(physics.MotionRunFitted)},
		{query: "400mL ダンス", want: string(physics.MotionDance)},
		{query: "400mL dance", want: string(physics.MotionDance)},
		{query: "400mL 正弦波", want: string(physics.MotionSineY)},
		{query: "400mL sine_y", want: string(physics.MotionSineY)},
	}
	for _, tc := range cases {
		if got := FallbackPlan(tc.query).Motion; got != tc.want {
			t.Fatalf("FallbackPlan(%q).Motion = %q, want %q", tc.query, got, tc.want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		encodeFakeChoice(w, testFinishStop, `{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	for _, tc := range cases {
		res := c.resolvePlan(t.Context(), tc.query, true, "")
		if res.plan.Motion != tc.want {
			t.Fatalf("online resolvePlan(%q).Motion = %q, want %q", tc.query, res.plan.Motion, tc.want)
		}
	}
}

func TestAskGroundedFallbackOnContradictionAndEN(t *testing.T) {
	t.Parallel()
	call := 0
	var explainSys string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		var req chatReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		call++
		if call == 1 {
			encodeFakeChoice(w, testFinishStop, `{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`)
			return
		}
		explainSys = req.Messages[0].Content
		encodeFakeChoice(w, testFinishStop, "Evidence level is MODEL. yure fig --f₁ confirms it. 片片片")
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	out, err := c.AskWithLensLang(t.Context(), "500mL running", "", "en", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if explainSys != AskExplainSystemPromptEN {
		t.Fatalf("expected EN explain system prompt, got %q", explainSys)
	}
	for _, w := range []string{"grounded fallback:", "INTERPOLATED", "400–534.21 mL", "not a direct human measurement"} {
		if !strings.Contains(out, w) {
			t.Fatalf("expected %q in grounded EN fallback:\n%s", w, out)
		}
	}
}

func TestValidateGroundedAnswer_CompoundMMAndMetricRoles(t *testing.T) {
	t.Parallel()
	meta := groundedCheckMeta{
		Mode:         actionFig,
		VolumeML:     743.54,
		Condition:    physics.CondNone,
		Motion:       string(physics.MotionRunFitted),
		Evidence:     physics.EvidenceFEM,
		N3MaxYMM:     45.0,
		N3MinYMM:     -20.9,
		N3PtPMM:      65.9,
		LinearPtPMM:  60.0,
		HasFEM:       true,
		RMSEMM:       0.85,
		LinearRMSEMM: 9.12,
		FEMPtPMM:     66.0,
	}

	rejects := []struct {
		name string
		ans  string
	}{
		{name: "slash_pair_bad_first", ans: "+999.9 / -20.9 mm"},
		{name: "wave_pair_bad_second", ans: "-20.9〜+999.9 mm"},
		{name: "to_pair_bad_first", ans: "+999.9 to -20.9 mm"},
		{name: "hyphen_pair_bad_first", ans: "999.9-20.9 mm"},
		{name: "ptp_en_wrong_metric", ans: "peak-to-peak range is 20.9 mm"},
		{name: "ptp_jp_furehaba_wrong", ans: "振れ幅は 20.9 mm です"},
		{name: "ptp_jp_zenshimpuku_wrong", ans: "全振幅は 45.0 mm"},
		{name: "rmse_wrong_metric", ans: "19-pt RMSE is 20.9 mm"},
		{name: "leaked_json_fragment", ans: `30fps縮小・run_fitted・view":"","strap":"","seek":""}`},
	}
	for _, tc := range rejects {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, meta); ok {
				t.Fatalf("expected rejection for %q, got ok=true", tc.ans)
			} else if reason == "" {
				t.Fatalf("expected non-empty reason for %q", tc.ans)
			}
		})
	}

	accepts := []struct {
		name string
		ans  string
	}{
		{name: "slash_pair_ok", ans: "+45.0 / -20.9 mm"},
		{name: "wave_pair_ok", ans: "-20.9〜+45.0 mm"},
		{name: "to_pair_ok", ans: "+45.0 to -20.9 mm"},
		{name: "ptp_fem_ok", ans: "peak-to-peak range is 66.0 mm"},
		{name: "multi_ptp_and_rmse_ok", ans: "PtP is 65.9 mm (linear twin PtP 60.0 mm, RMSE 0.85 mm)"},
		{name: "downward_then_ptp_ok", ans: "downward -20.9 mm (PtP 66.0 mm)"},
		{name: "n3_prefix_not_pair", ans: "N3 -20.9 mm"},
	}
	for _, tc := range accepts {
		t.Run("accept_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, meta); !ok {
				t.Fatalf("expected acceptance for %q, got rejected: %s", tc.ans, reason)
			}
		})
	}
}

func TestValidateGroundedAnswer_AIGuard(t *testing.T) {
	t.Parallel()
	meta := groundedCheckMeta{
		Mode:        actionFig,
		VolumeML:    743.54,
		Condition:   physics.CondNone,
		Motion:      string(physics.MotionRunFitted),
		Evidence:    physics.EvidenceFEM,
		N3MaxYMM:    34.2,
		N3MinYMM:    -12.1,
		N3PtPMM:     46.3,
		AI:          0.477,
		LinearPtPMM: 40.0,
		LinearAI:    0.012,
	}

	rejects := []struct {
		name string
		ans  string
	}{
		{name: "over_one_ai_eq", ans: "AI=+1.130 です。"},
		{name: "over_one_jp", ans: "非対称度 +1.13 となります。"},
		{name: "under_neg_one_jp", ans: "非対称度=-1.05"},
		{name: "mismatch_positive", ans: "AI=+0.800"},
		{name: "wrong_sign", ans: "AI=-0.477"},
		{name: "en_asymmetry_index_mismatch", ans: "asymmetry index is +0.200"},
	}
	for _, tc := range rejects {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, meta); ok {
				t.Fatalf("expected rejection for %q, got ok=true", tc.ans)
			} else if reason == "" {
				t.Fatalf("expected non-empty reason for %q", tc.ans)
			}
		})
	}

	accepts := []struct {
		name string
		ans  string
	}{
		{name: "exact_ai", ans: "AI=+0.477"},
		{name: "within_tolerance", ans: "非対称度 +0.48"},
		{name: "both_model_and_linear", ans: "非対称度 AI=+0.477（線形双子 AI=+0.012）"},
		{name: "range_definition_then_value", ans: "AI は -1.0〜+1.0 の範囲で今回は AI=+0.477"},
		{name: "unrelated_gain", ans: "gain 1.5"},
		{name: "unrelated_ai_fps", ans: "AI 30fps"},
		{name: "unrelated_ai_ident", ans: "AI123"},
	}
	for _, tc := range accepts {
		t.Run("accept_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if reason, ok := validateGroundedAnswer(tc.ans, meta); !ok {
				t.Fatalf("expected acceptance for %q, got rejected: %s", tc.ans, reason)
			}
		})
	}
}
