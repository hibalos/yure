package ai

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/physics"
)

func TestLabCommand_Validate(t *testing.T) {
	t.Parallel()
	validCases := []struct {
		name string
		cmd  LabCommand
	}{
		{name: "minimal_explain", cmd: LabCommand{Intent: IntentExplain}},
		{
			name: "full_control",
			cmd: LabCommand{
				Intent:    IntentControl,
				VolumeML:  743.54,
				Condition: physics.CondNone,
				Motion:    string(physics.MotionRunFitted),
				View:      LabViewProfile,
				Strap:     LabStrapLinear,
				Seek:      LabSeekMin,
			},
		},
		{
			name: "both_mesh_off_max",
			cmd: LabCommand{
				Intent:    IntentBoth,
				VolumeML:  400,
				Condition: physics.CondSports,
				Motion:    string(physics.MotionDance),
				View:      LabViewMesh,
				Strap:     LabStrapOff,
				Seek:      LabSeekMax,
			},
		},
		{
			name: "orbit_front_on_play",
			cmd: LabCommand{
				Intent: IntentControl,
				View:   LabViewOrbitFront,
				Strap:  LabStrapOn,
				Seek:   LabSeekPlay,
			},
		},
		{
			name: "orbit_side_phase_pause",
			cmd: LabCommand{
				Intent: IntentControl,
				Motion: string(physics.MotionRunUnseen),
				View:   LabViewOrbitSide,
				Seek:   LabSeekPause,
			},
		},
		{
			name: "phase_sine",
			cmd: LabCommand{
				Intent:    IntentControl,
				Condition: physics.CondBikini,
				Motion:    string(physics.MotionSineY),
				View:      LabViewPhase,
			},
		},
	}
	for _, tt := range validCases {
		t.Run("valid_"+tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.cmd.Validate(); err != nil {
				t.Fatalf("expected valid command %+v, got %v", tt.cmd, err)
			}
		})
	}

	base := LabCommand{Intent: IntentControl}
	invalidCases := []struct {
		name   string
		mutate func(*LabCommand)
	}{
		{name: "empty_intent", mutate: func(c *LabCommand) { c.Intent = "" }},
		{name: "bad_intent", mutate: func(c *LabCommand) { c.Intent = "reset" }},
		{name: "bad_volume", mutate: func(c *LabCommand) { c.VolumeML = 50 }},
		{name: "nan_volume", mutate: func(c *LabCommand) { c.VolumeML = math.NaN() }},
		{name: "inf_volume", mutate: func(c *LabCommand) { c.VolumeML = math.Inf(1) }},
		{name: "jp_condition_alias", mutate: func(c *LabCommand) { c.Condition = "ブラ" }},
		{name: "bad_condition", mutate: func(c *LabCommand) { c.Condition = "corset" }},
		{name: "bad_motion", mutate: func(c *LabCommand) { c.Motion = "jump" }},
		{name: "bad_view", mutate: func(c *LabCommand) { c.View = "orbit" }},
		{name: "bad_strap", mutate: func(c *LabCommand) { c.Strap = "half" }},
		{name: "bad_seek", mutate: func(c *LabCommand) { c.Seek = "rewind" }},
	}
	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := base
			tc.mutate(&cmd)
			if err := cmd.Validate(); err == nil {
				t.Fatalf("expected validation error for %s (%+v)", tc.name, cmd)
			}
		})
	}
}

func TestLabCommandGrammar_Shape(t *testing.T) {
	t.Parallel()
	tokens := []string{
		`lead ::= ("\n" "\n"?)?`,
		`"0"`,
		`"\"\""`,
		`"\"control\""`,
		`"\"explain\""`,
		`"\"both\""`,
		`"\"none\""`,
		`"\"bra\""`,
		`"\"bikini\""`,
		`"\"sports\""`,
		`"\"run_fitted\""`,
		`"\"run_unseen\""`,
		`"\"dance\""`,
		`"\"sine_y\""`,
		`"\"profile\""`,
		`"\"mesh\""`,
		`"\"orbit_front\""`,
		`"\"orbit_side\""`,
		`"\"phase\""`,
		`"\"on\""`,
		`"\"linear\""`,
		`"\"off\""`,
		`"\"play\""`,
		`"\"pause\""`,
		`"\"max\""`,
		`"\"min\""`,
		`743.54`,
		`984.55`,
	}
	for _, tok := range tokens {
		if !strings.Contains(LabCommandGrammar, tok) {
			t.Fatalf("LabCommandGrammar missing %s", tok)
		}
	}
}

type fallbackCase struct {
	name  string
	query string
	want  LabCommand
}

func assertFallbackCases(t *testing.T, tests []fallbackCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ParseLabCommandFallback(tt.query)
			if err := got.Validate(); err != nil {
				t.Fatalf("ParseLabCommandFallback(%q) produced invalid cmd %+v: %v", tt.query, got, err)
			}
			if got != tt.want {
				t.Fatalf("ParseLabCommandFallback(%q) =\n  got:  %+v\n  want: %+v", tt.query, got, tt.want)
			}
		})
	}
}

func TestParseLabCommandFallback_Controls(t *testing.T) {
	t.Parallel()
	assertFallbackCases(t, []fallbackCase{
		{
			name:  "full_jp_control",
			query: "743.54mLの線形バネに変えて側面表示で下死点に止めて",
			want: LabCommand{
				Intent:   IntentControl,
				VolumeML: 743.54,
				View:     LabViewProfile,
				Strap:    LabStrapLinear,
				Seek:     LabSeekMin,
			},
		},
		{
			name:  "combined_both_jp",
			query: "400mLのビキニで未学習走行にして、なぜ沈みにくいのか教えて",
			want: LabCommand{
				Intent:    IntentBoth,
				VolumeML:  400,
				Condition: physics.CondBikini,
				Motion:    string(physics.MotionRunUnseen),
				Seek:      LabSeekMin,
			},
		},
		{
			name:  "nfd_sports_mesh_max",
			query: "300mL スホ\u309aフ\u3099ラ ダンス メッシュ 上死点",
			want: LabCommand{
				Intent:    IntentControl,
				VolumeML:  300,
				Condition: physics.CondSports,
				Motion:    string(physics.MotionDance),
				View:      LabViewMesh,
				Seek:      LabSeekMax,
			},
		},
		{
			name:  "round_volume_and_bra",
			query: "860mL ブラ 走行 再生",
			want: LabCommand{
				Intent:    IntentControl,
				VolumeML:  859.93,
				Condition: physics.CondBra,
				Motion:    string(physics.MotionRunFitted),
				Seek:      LabSeekPlay,
			},
		},
		{
			name:  "orbit_side_view",
			query: "側面軌道を見せて",
			want: LabCommand{
				Intent: IntentControl,
				View:   LabViewOrbitSide,
			},
		},
		{
			name:  "orbit_front_default",
			query: "軌道表示",
			want: LabCommand{
				Intent: IntentControl,
				View:   LabViewOrbitFront,
			},
		},
		{
			name:  "phase_and_sine_pause",
			query: "正弦波の位相図を一時停止",
			want: LabCommand{
				Intent: IntentControl,
				Motion: string(physics.MotionSineY),
				View:   LabViewPhase,
				Seek:   LabSeekPause,
			},
		},
		{
			name:  "profile_side_only",
			query: "側面にして",
			want: LabCommand{
				Intent: IntentControl,
				View:   LabViewProfile,
			},
		},
	})
}

func TestParseLabCommandFallback_Boundaries(t *testing.T) {
	t.Parallel()
	assertFallbackCases(t, []fallbackCase{
		{name: "ignore_percent_and_hz", query: "100%の200Hzで非線形共振とは？", want: LabCommand{Intent: IntentExplain}},
		{name: "pure_explain_ecosystem", query: "NatuRustとyureの違い", want: LabCommand{Intent: IntentExplain}},
		{name: "pure_explain_en_word_boundaries", query: "explain effect on vibration asymmetry?", want: LabCommand{Intent: IntentExplain}},
		{name: "strap_off_does_not_set_cond_none", query: "ストラップなしにして", want: LabCommand{Intent: IntentControl, Strap: LabStrapOff}},
		{name: "bra_none_sets_cond_none_not_bra", query: "ブラなしにして", want: LabCommand{Intent: IntentControl, Condition: physics.CondNone}},
		{name: "strap_on_restore", query: "ストラップを元に戻して", want: LabCommand{Intent: IntentControl, Strap: LabStrapOn}},
		{name: "evolved_bra_is_not_condition", query: "Evolved Bra とは？", want: LabCommand{Intent: IntentExplain}},
		{name: "evolved_bra_hyphen_is_not_condition", query: "evolved-bra とは？", want: LabCommand{Intent: IntentExplain}},
		{name: "lens_fps", query: "30fpsと60fpsを比較して", want: LabCommand{Intent: IntentBoth, Lens: LabLensFPS}},
		{name: "lens_physbone", query: "PhysBoneの硬さを見せて", want: LabCommand{Intent: IntentBoth, Lens: LabLensPhysBone}},
		{name: "lens_garment", query: "ブラあり・なし・スポブラを並べて", want: LabCommand{Intent: IntentBoth, Lens: LabLensGarment}},
		{name: "preset_sports_weakness", query: "スポブラ走行の-39%を見せて", want: LabCommand{Intent: IntentBoth, VolumeML: 400, Condition: physics.CondSports, Motion: string(physics.MotionRunUnseen), Lens: LabLensAblation}},
		{name: "fem_compare_want", query: "FEM比較が見たい", want: LabCommand{Intent: IntentBoth, Motion: string(physics.MotionDance), Lens: LabLensAblation}},
		{name: "ground_truth_compare", query: "正解データと比較して", want: LabCommand{Intent: IntentBoth, Motion: string(physics.MotionDance), Lens: LabLensAblation}},
		{name: "fem_vs_model_explain_only", query: "根拠レベルのFEMとMODELの違いは？", want: LabCommand{Intent: IntentExplain}},
		{name: "display_offset_nonlinear_no_false_control", query: "explain display offset nonlinear response", want: LabCommand{Intent: IntentExplain}},
		{name: "interp_500ml_jp", query: "500mLにして", want: LabCommand{Intent: IntentControl, VolumeML: 500}},
		{name: "interp_680ml_en", query: "set volume to 680mL", want: LabCommand{Intent: IntentControl, VolumeML: 680}},
		{name: "switch_sports_bra_en", query: "switch to sports bra", want: LabCommand{Intent: IntentControl, Condition: physics.CondSports}},
		{name: "compare_fps_en", query: "compare 30fps and 60fps", want: LabCommand{Intent: IntentBoth, Lens: LabLensFPS}},
		{name: "compare_fps_space_en", query: "compare 30 fps and 60 fps", want: LabCommand{Intent: IntentBoth, Lens: LabLensFPS}},
		{name: "fps_lens_en", query: "fps lens", want: LabCommand{Intent: IntentControl, Lens: LabLensFPS}},
		{name: "fps_compare_en", query: "fps compare", want: LabCommand{Intent: IntentBoth, Lens: LabLensFPS}},
		{name: "side_orbit_en", query: "show side orbit", want: LabCommand{Intent: IntentControl, View: LabViewOrbitSide}},
		{name: "compare_with_fem_en", query: "compare with fem", want: LabCommand{Intent: IntentBoth, Motion: string(physics.MotionDance), Lens: LabLensAblation}},
		{name: "jump_to_fem_en", query: "jump to fem", want: LabCommand{Intent: IntentControl, Motion: string(physics.MotionDance), Lens: LabLensAblation}},
		{name: "show_fem_en", query: "show fem", want: LabCommand{Intent: IntentControl, Motion: string(physics.MotionDance), Lens: LabLensAblation}},
		{name: "negation_jp_henkou", query: "500mLに変更しないで", want: LabCommand{Intent: IntentExplain}},
		{name: "negation_jp_kaenai", query: "スポーツブラに変えないで説明して", want: LabCommand{Intent: IntentExplain}},
		{name: "negation_jp_kaezu", query: "体積を変えずに比較して", want: LabCommand{Intent: IntentExplain}},
		{name: "negation_en_dont", query: "don't change volume to 500mL", want: LabCommand{Intent: IntentExplain}},
		{name: "negation_en_do_not", query: "do not change to sports bra", want: LabCommand{Intent: IntentExplain}},
	})
}

func TestLabSnapshot_CompactJSON(t *testing.T) {
	t.Parallel()
	snap := LabSnapshot{
		VolumeML:     743.54,
		Condition:    physics.CondNone,
		Motion:       string(physics.MotionRunFitted),
		View:         LabViewProfile,
		Lens:         LabLensAblation,
		Parts:        physics.DefaultParts(),
		Evidence:     physics.EvidenceFEM,
		FEMQuality:   "ok",
		N3MaxYMM:     34.256,
		N3MinYMM:     -12.144,
		AI:           0.4765,
		RMSEMM:       0.846,
		HasFEM:       true,
		LinearRMSEMM: 9.123,
		FEMPtPMM:     30.206,
		ModelPtPMM:   18.515,
		DeltaPtPPct:  -38.70,
		TopStraps:    []string{"S03", "S07"},
		TimeSec:      0.2414,
		CurrentN3YMM: -12.144,
	}
	raw := snap.CompactJSON()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("CompactJSON invalid JSON %q: %v", raw, err)
	}
	for _, key := range []string{"volume_ml", "condition", "motion", "view", "lens", "parts", "evidence", "fem_quality", "n3_y_mm", "ai", "rmse_mm", "linear_rmse_mm", "fem_ptp_mm", "model_ptp_mm", "delta_ptp_pct", "top_straps", "t_sec", "current_n3_y_mm"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("CompactJSON missing key %q in %s", key, raw)
		}
	}
	parts, ok := decoded["parts"].(map[string]any)
	if !ok || parts["strap"] != "ON" {
		t.Fatalf("expected parts.strap=ON, got %#v", decoded["parts"])
	}
}

func TestLabSnapshot_CompactJSON_DefaultAblationOmitsLens(t *testing.T) {
	t.Parallel()
	for _, lens := range []string{"", LabLensAblation} {
		snap := LabSnapshot{
			VolumeML:    743.54,
			Condition:   physics.CondNone,
			Motion:      string(physics.MotionRunFitted),
			View:        LabViewProfile,
			Lens:        lens,
			LensSummary: "should omit",
			Parts:       physics.DefaultParts(),
			Evidence:    physics.EvidenceFEM,
			DeltaPtPPct: 0,
		}
		var decoded map[string]any
		raw := snap.CompactJSON()
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			t.Fatalf("CompactJSON invalid JSON %q: %v", raw, err)
		}
		if _, ok := decoded["lens"]; ok {
			t.Fatalf("expected lens omitted for lens=%q delta=0, got %s", lens, raw)
		}
		if _, ok := decoded["lens_summary"]; ok {
			t.Fatalf("expected lens_summary omitted for lens=%q delta=0, got %s", lens, raw)
		}
	}

	garmentSnap := LabSnapshot{
		VolumeML:    743.54,
		Condition:   physics.CondNone,
		Motion:      string(physics.MotionRunFitted),
		View:        LabViewProfile,
		Lens:        LabLensGarment,
		LensSummary: "GARMENT summary",
		Parts:       physics.DefaultParts(),
		Evidence:    physics.EvidenceModel,
	}
	var decoded map[string]any
	raw := garmentSnap.CompactJSON()
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("CompactJSON invalid JSON %q: %v", raw, err)
	}
	if decoded["lens"] != LabLensGarment || decoded["lens_summary"] != "GARMENT summary" {
		t.Fatalf("expected lens and lens_summary for garment lens, got %s", raw)
	}
}

func newLabCmdMockServer(t *testing.T, content, finishReason string, captured *chatReq) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		if captured != nil {
			_ = json.NewDecoder(r.Body).Decode(captured)
		}
		finish := finishReason
		if finish == "" {
			finish = testFinishStop
		}
		encodeFakeChoice(w, finish, content)
	}))
}

func TestClient_ResolveLabCommand_Offline(t *testing.T) {
	t.Parallel()
	t.Run("nil_client_fallback", func(t *testing.T) {
		t.Parallel()
		var c *Client
		res := c.ResolveLabCommand(t.Context(), "743.54mL 線形バネ")
		if res.FromLLM || res.FallbackReason == "" {
			t.Fatalf("expected fallback result for nil client, got %+v", res)
		}
		if res.Command.VolumeML != 743.54 || res.Command.Strap != LabStrapLinear {
			t.Fatalf("unexpected fallback cmd: %+v", res.Command)
		}
	})

	t.Run("offline_503_fallback", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"loading"}}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		res := c.ResolveLabCommand(t.Context(), "側面軌道にして")
		if res.FromLLM || !strings.Contains(res.FallbackReason, "503") {
			t.Fatalf("expected offline 503 fallback, got %+v", res)
		}
		if res.Command.View != LabViewOrbitSide || res.Command.Intent != IntentControl {
			t.Fatalf("unexpected fallback cmd: %+v", res.Command)
		}
	})
}

func TestClient_ResolveLabCommand_Online(t *testing.T) {
	t.Parallel()
	onlineCases := []struct {
		name         string
		content      string
		finishReason string
		wantFromLLM  bool
		wantIntent   string
		wantView     string
		wantStrap    string
	}{
		{
			name:        "valid_json_with_leading_newline",
			content:     "\n{\"intent\":\"both\",\"volume_ml\":743.54,\"condition\":\"none\",\"motion\":\"run_fitted\",\"view\":\"profile\",\"strap\":\"linear\",\"seek\":\"min\"}",
			wantFromLLM: true,
			wantIntent:  IntentBoth,
			wantView:    LabViewProfile,
			wantStrap:   LabStrapLinear,
		},
		{
			name:        "strips_think_block",
			content:     "<think>decide</think>{\"intent\":\"control\",\"volume_ml\":0,\"condition\":\"\",\"motion\":\"\",\"view\":\"mesh\",\"strap\":\"off\",\"seek\":\"max\"}",
			wantFromLLM: true,
			wantIntent:  IntentControl,
			wantView:    LabViewMesh,
			wantStrap:   LabStrapOff,
		},
		{
			name:        "invalid_json_falls_back",
			content:     "{broken",
			wantFromLLM: false,
			wantIntent:  IntentControl,
			wantView:    LabViewProfile,
			wantStrap:   LabStrapLinear,
		},
		{
			name:        "invalid_field_falls_back",
			content:     `{"intent":"control","volume_ml":50,"condition":"","motion":"","view":"","strap":"","seek":""}`,
			wantFromLLM: false,
			wantIntent:  IntentControl,
			wantView:    LabViewProfile,
			wantStrap:   LabStrapLinear,
		},
		{
			name:         "truncated_falls_back",
			content:      `{"intent":"control","volume_ml":0,"condition":"","motion":"","view":"mesh","strap":"","seek":""}`,
			finishReason: "length",
			wantFromLLM:  false,
			wantIntent:   IntentControl,
			wantView:     LabViewProfile,
			wantStrap:    LabStrapLinear,
		},
	}

	for _, tc := range onlineCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var captured chatReq
			srv := newLabCmdMockServer(t, tc.content, tc.finishReason, &captured)
			defer srv.Close()

			c := NewClient(srv.URL)
			res := c.ResolveLabCommand(t.Context(), "側面 線形バネ")
			if res.FromLLM != tc.wantFromLLM {
				t.Fatalf("FromLLM = %t, want %t (reason=%q)", res.FromLLM, tc.wantFromLLM, res.FallbackReason)
			}
			if res.Command.Intent != tc.wantIntent || res.Command.View != tc.wantView || res.Command.Strap != tc.wantStrap {
				t.Fatalf("unexpected cmd: %+v", res.Command)
			}
			if captured.Grammar != LabCommandGrammar {
				t.Fatalf("expected LabCommandGrammar in request")
			}
			if captured.ChatTemplateKwargs["enable_thinking"] != false {
				t.Fatalf("expected enable_thinking=false, got %#v", captured.ChatTemplateKwargs)
			}
		})
	}
}

func sampleLabSnapshot() LabSnapshot {
	return LabSnapshot{
		VolumeML:     743.54,
		Condition:    physics.CondNone,
		Motion:       string(physics.MotionRunFitted),
		View:         LabViewProfile,
		Parts:        physics.DefaultParts(),
		Evidence:     physics.EvidenceFEM,
		N3MaxYMM:     34.2,
		N3MinYMM:     -12.1,
		AI:           0.477,
		RMSEMM:       0.85,
		HasFEM:       true,
		TopStraps:    []string{"S03", "S07"},
		TimeSec:      0.241,
		CurrentN3YMM: -12.1,
	}
}

func TestClient_ExplainLabState_Online(t *testing.T) {
	t.Parallel()
	snap := sampleLabSnapshot()
	var captured chatReq
	srv := newLabCmdMockServer(t, "片方向ストラップが下方向の沈み込みを抑えます。", "stop", &captured)
	defer srv.Close()

	c := NewClient(srv.URL)
	res := c.ExplainLabState(t.Context(), "ストラップで非対称になる理由は？", snap)
	if !res.FromLLM || !strings.Contains(res.Text, "片方向ストラップ") {
		t.Fatalf("unexpected online explain result: %+v", res)
	}
	if len(res.MatchedTitles) == 0 {
		t.Fatalf("expected matched RAG titles")
	}
	if captured.ChatTemplateKwargs["enable_thinking"] != false {
		t.Fatalf("expected enable_thinking=false")
	}
	if captured.Temperature != 0.15 {
		t.Fatalf("expected explain temperature=0.15, got %g", captured.Temperature)
	}
	if captured.MaxTokens != labExplainMaxTokens || captured.MinP != 0.06 || captured.DryMultiplier != 0.8 {
		t.Fatalf("unexpected explain params: max=%d min_p=%g dry=%g", captured.MaxTokens, captured.MinP, captured.DryMultiplier)
	}
	userContent := captured.Messages[1].Content
	if !strings.Contains(userContent, `"volume_ml":743.54`) || !strings.Contains(userContent, `"top_straps":["S03","S07"]`) {
		t.Fatalf("expected compact state JSON in prompt: %s", userContent)
	}
}

func TestClient_ExplainLabState_OnlineErrorFallback(t *testing.T) {
	t.Parallel()
	snap := sampleLabSnapshot()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res := c.ExplainLabState(t.Context(), "非線形共振とは？", snap)
	if res.FromLLM || res.FallbackReason == "" {
		t.Fatalf("expected fallback on HTTP 500, got %+v", res)
	}
	if !strings.Contains(res.Text, "実測:") || !strings.Contains(res.Text, "RMSE=0.85mm") || !strings.Contains(res.Text, "straps=S03,S07") {
		t.Fatalf("unexpected offline summary:\n%s", res.Text)
	}
}

func TestClient_ExplainLabState_OfflineFallbacks(t *testing.T) {
	t.Parallel()
	snap := sampleLabSnapshot()

	t.Run("matched_rag_summary", func(t *testing.T) {
		t.Parallel()
		var c *Client
		res := c.ExplainLabState(t.Context(), "ストラップで非対称になる理由は？", snap)
		if res.FromLLM || len(res.MatchedTitles) == 0 || !strings.Contains(res.Text, res.MatchedTitles[0]) {
			t.Fatalf("expected offline matched RAG title:\n%s", res.Text)
		}
		if !strings.Contains(res.Text, "743.54mL/none/run_fitted [FEM]") || !strings.Contains(res.Text, "t=0.241s") {
			t.Fatalf("expected live metrics in offline text:\n%s", res.Text)
		}
		lines := strings.Split(res.Text, "\n")
		if len(lines) > 2+offlineRAGMaxLines {
			t.Fatalf("expected compact offline summary (<= %d lines), got %d:\n%s", 2+offlineRAGMaxLines, len(lines), res.Text)
		}
	})

	t.Run("no_rag_match_still_shows_live_summary", func(t *testing.T) {
		t.Parallel()
		var c *Client
		snapNoFEM := snap
		snapNoFEM.HasFEM = false
		snapNoFEM.TopStraps = nil
		res := c.ExplainLabState(t.Context(), "zzzunrelatedquery999", snapNoFEM)
		if !strings.Contains(res.Text, "実測:") || strings.Contains(res.Text, "RMSE=") || !strings.Contains(res.Text, "該当する RAG セクションなし") {
			t.Fatalf("unexpected no-match offline text:\n%s", res.Text)
		}
	})
}

func TestDetectQueryLens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query string
		want  string
	}{
		{query: "30fpsと60fpsを比較して", want: LabLensFPS},
		{query: "PhysBoneの硬さを見せて", want: LabLensPhysBone},
		{query: "ブラあり・なし・スポブラを並べて", want: LabLensGarment},
		{query: "OpenOPPAIとは？", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()
			if got := DetectQueryLens(tt.query); got != tt.want {
				t.Fatalf("DetectQueryLens(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
	if got := DetectQueryLens("fps compare"); got != LabLensFPS {
		t.Fatalf("DetectQueryLens(fps compare) = %q, want fps", got)
	}
}

func TestResolveLabCommand_PreservesExplainAndNegation(t *testing.T) {
	t.Parallel()
	t.Run("explain_not_flipped_to_both", func(t *testing.T) {
		t.Parallel()
		srv := newLabCmdMockServer(t, `{"intent":"explain","volume_ml":0,"condition":"","motion":"","view":"","strap":"","seek":""}`, "", nil)
		defer srv.Close()
		c := NewClient(srv.URL)
		res := c.ResolveLabCommand(t.Context(), "500mLと400mLの違いは？")
		if res.Command.Intent != IntentExplain || res.Command.VolumeML != 0 {
			t.Fatalf("expected IntentExplain untouched, got %+v", res.Command)
		}
		res2 := c.ResolveLabCommand(t.Context(), "500mLとは？")
		if res2.Command.Intent != IntentExplain || res2.Command.VolumeML != 0 {
			t.Fatalf("expected IntentExplain untouched for single interp mention, got %+v", res2.Command)
		}
	})

	t.Run("control_refines_single_interp_volume", func(t *testing.T) {
		t.Parallel()
		srv := newLabCmdMockServer(t, `{"intent":"control","volume_ml":400,"condition":"","motion":"","view":"","strap":"","seek":""}`, "", nil)
		defer srv.Close()
		c := NewClient(srv.URL)
		res := c.ResolveLabCommand(t.Context(), "500mLにして")
		if res.Command.Intent != IntentControl || res.Command.VolumeML != 500 {
			t.Fatalf("expected refined VolumeML=500, got %+v", res.Command)
		}
	})

	t.Run("negation_blocks_volume_and_lens_rewrite", func(t *testing.T) {
		t.Parallel()
		srv := newLabCmdMockServer(t, `{"intent":"explain","volume_ml":0,"condition":"","motion":"","view":"","strap":"","seek":""}`, "", nil)
		defer srv.Close()
		c := NewClient(srv.URL)
		res := c.ResolveLabCommand(t.Context(), "don't change to 500mL or compare 30 fps")
		if res.Command.Intent != IntentExplain || res.Command.VolumeML != 0 || res.Command.Lens != "" {
			t.Fatalf("expected negation to keep explain without mutation, got %+v", res.Command)
		}
	})
}

func TestLabSnapshotCompactJSONAndLocalizedExplains(t *testing.T) {
	t.Parallel()
	interpSnap := sampleLabSnapshot()
	interpSnap.VolumeML = 500
	interpSnap.Evidence = physics.EvidenceInterpolated
	interpSnap.Interpolated = true
	interpSnap.InterpLoML = 400
	interpSnap.InterpHiML = 534.21
	interpSnap.HasFEM = false

	var decoded map[string]any
	raw := interpSnap.CompactJSON()
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["interp_lo_ml"] != 400.0 || decoded["interp_hi_ml"] != 534.21 || decoded["evidence"] != "INTERPOLATED" {
		t.Fatalf("unexpected interp CompactJSON: %s", raw)
	}

	var c *Client
	jaInterp := c.ExplainLabStateWithLang(t.Context(), "zzzunrelatedquery999", interpSnap, "ja")
	if !strings.Contains(jaInterp.Text, "補間推定:") || strings.Contains(jaInterp.Text, "実測:") {
		t.Fatalf("expected JA interp prefix without 実測:, got:\n%s", jaInterp.Text)
	}
	enInterp := c.ExplainLabStateWithLang(t.Context(), "zzzunrelatedquery999", interpSnap, "en")
	if !strings.Contains(enInterp.Text, "Interpolated estimate (400–534.21 mL, not FEM-verified):") || !strings.Contains(enInterp.Text, "No matching RAG card.") {
		t.Fatalf("unexpected EN interp explain:\n%s", enInterp.Text)
	}
	enDiscrete := c.ExplainLabStateWithLang(t.Context(), "zzzunrelatedquery999", sampleLabSnapshot(), "en")
	if !strings.Contains(enDiscrete.Text, "Model estimate:") || !strings.Contains(enDiscrete.Text, "No matching RAG card.") {
		t.Fatalf("unexpected EN discrete explain:\n%s", enDiscrete.Text)
	}
	enKnow := c.ExplainKnowledgeWithLang(t.Context(), "zzzunrelatedquery999", "en")
	if enKnow.Text != "No matching RAG card." {
		t.Fatalf("unexpected EN no-match knowledge: %q", enKnow.Text)
	}

	var captured chatReq
	srv := newLabCmdMockServer(t, "Concise English explanation.", "", &captured)
	defer srv.Close()
	onlineEN := NewClient(srv.URL).ExplainLabStateWithLang(t.Context(), "explain strap", sampleLabSnapshot(), "en")
	if !onlineEN.FromLLM || captured.Messages[0].Content != LabExplainSystemPromptEN || !strings.HasPrefix(captured.Messages[1].Content, "Question:") {
		t.Fatalf("expected EN online prompt, got sys=%q user=%q", captured.Messages[0].Content, captured.Messages[1].Content)
	}
}
