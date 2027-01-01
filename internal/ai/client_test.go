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
		{name: "bikini_534", query: "534.21 bikini run", wantAction: actionFig, wantVol: 534.21, wantCond: physics.CondBikini, wantAxis: "y"},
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

func TestAskRequiresAdult(t *testing.T) {
	t.Parallel()
	c := NewClient("http://127.0.0.1:1")
	_, err := c.Ask(t.Context(), "test", false, false)
	if !errors.Is(err, physics.ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
}

func TestAskOfflineFallback(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	out, err := c.Ask(t.Context(), "400mL ストラップの非対称", true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FOLD (Half-Cycle Overlay)", "GROUNDED METRICS", "LOCAL RAG CONTEXT"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in offline answer:\n%s", want, out)
		}
	}
}

func TestAskOnlineAndInvalidPlanFallback(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		planJSON string
		wantOut  string
	}{
		{
			name:     "valid_fig_plan",
			planJSON: `{"action":"fig","volume_ml":400,"condition":"none","motion":"run_fitted","axis":"y","amp_ms2":20,"freq_hz":2.7}`,
			wantOut:  "SIDE PROFILE (Z-Y)",
		},
		{
			name:     "invalid_json_falls_back",
			planJSON: `{not valid json`,
			wantOut:  "SIDE PROFILE (Z-Y)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			callCount := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/health" {
					w.WriteHeader(http.StatusOK)
					return
				}
				callCount++
				content := "grounded test explanation"
				if callCount == 1 {
					content = tt.planJSON
				}
				resp := map[string]any{
					"choices": []map[string]any{
						{"message": map[string]string{"content": content}},
					},
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(resp)
			}))
			defer srv.Close()

			c := NewClient(srv.URL)
			out, err := c.Ask(t.Context(), "400mL run", true, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tt.wantOut, "yure AI (local llama-server)", "grounded test explanation"} {
				if !strings.Contains(out, want) {
					t.Fatalf("expected %q in online answer:\n%s", want, out)
				}
			}
		})
	}
}
