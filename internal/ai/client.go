// Package ai integrates local llama-server (GBNF planning) and embedded RAG for yure.
package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

const (
	actionFig   = "fig"
	actionFold  = "fold"
	actionSweep = "sweep"
	keyMode     = "mode"
)

// PlanGrammar is a GBNF grammar constraining tiny local models (e.g. edama micro)
// to emit strictly valid yure experiment JSON with only legal discrete volumes & conditions.
const PlanGrammar = `
root ::= "{" ws "\"action\"" ws ":" ws action "," ws "\"volume_ml\"" ws ":" ws volume "," ws "\"condition\"" ws ":" ws cond "," ws "\"motion\"" ws ":" ws motion "," ws "\"axis\"" ws ":" ws axis "," ws "\"amp_ms2\"" ws ":" ws number "," ws "\"freq_hz\"" ws ":" ws number ws "}"
action ::= "\"fig\"" | "\"fold\"" | "\"sweep\"" | "\"explain\""
volume ::= "100" | "200" | "300" | "400" | "534.21" | "635.07" | "743.54" | "859.93" | "984.55"
cond ::= "\"none\"" | "\"bra\"" | "\"bikini\"" | "\"sports\""
motion ::= "\"run_fitted\"" | "\"run_unseen\"" | "\"dance\"" | "\"sine_y\""
axis ::= "\"x\"" | "\"y\"" | "\"z\""
number ::= [0-9]+ ("." [0-9]+)?
ws ::= [ \t\n]*
`

// ExperimentPlan is the structured tool-call output produced by the local LLM.
type ExperimentPlan struct {
	Action    string  `json:"action"`
	VolumeML  float64 `json:"volume_ml"`
	Condition string  `json:"condition"`
	Motion    string  `json:"motion"`
	Axis      string  `json:"axis"`
	AmpMS2    float64 `json:"amp_ms2"`
	FreqHz    float64 `json:"freq_hz"`
}

// Client talks to a local llama-server instance (e.g. edama-petit micro GGUF).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewClient constructs a Client using baseURL, YURE_LLM_URL, or localhost:8080.
func NewClient(baseURL string) *Client {
	url := cmp.Or(baseURL, os.Getenv("YURE_LLM_URL"), "http://127.0.0.1:8080")
	return &Client{
		BaseURL: strings.TrimRight(url, "/"),
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

// Healthy reports whether the configured llama-server responds with HTTP 200 on /health.
func (c *Client) Healthy(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode == http.StatusOK
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatReq struct {
	Messages    []chatMsg `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
	Grammar     string    `json:"grammar,omitempty"`
}

type chatResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (c *Client) complete(ctx context.Context, messages []chatMsg, temp float64, maxTok int, grammar string) (string, error) {
	body, err := json.Marshal(chatReq{
		Messages:    messages,
		Temperature: temp,
		MaxTokens:   maxTok,
		Grammar:     grammar,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llama-server HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var parsed chatResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("llama-server returned no choices")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

type keywordRule struct {
	terms []string
	value string
}

func matchRule(q string, rules []keywordRule, fallback string) string {
	for _, r := range rules {
		for _, term := range r.terms {
			if strings.Contains(q, term) {
				return r.value
			}
		}
	}
	return fallback
}

// FallbackPlan heuristically maps a query to a valid experiment plan when llama-server is offline.
func FallbackPlan(query string) ExperimentPlan {
	q := strings.ToLower(query)
	plan := ExperimentPlan{
		Action:    actionFig,
		VolumeML:  743.54,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		Axis:      "y",
		AmpMS2:    20.0,
		FreqHz:    2.7,
	}
	for _, v := range physics.VolumesML {
		if strings.Contains(q, physics.FormatVolume(v)) || strings.Contains(q, strconv.Itoa(int(v))) {
			plan.VolumeML = v
			break
		}
	}
	plan.Condition = matchRule(q, []keywordRule{
		{terms: []string{"スポ", "sport"}, value: physics.CondSports},
		{terms: []string{"ビキニ", "bikini"}, value: physics.CondBikini},
		{terms: []string{"ブラ", "bra"}, value: physics.CondBra},
	}, plan.Condition)
	plan.Action = matchRule(q, []keywordRule{
		{terms: []string{"共振", "周波数", actionSweep}, value: actionSweep},
		{terms: []string{"反転", "非対称", actionFold}, value: actionFold},
	}, plan.Action)
	plan.Axis = matchRule(q, []keywordRule{
		{terms: []string{"横", "左右"}, value: "x"},
	}, plan.Axis)
	return plan
}

// Ask orchestrates: (1) GBNF-constrained plan -> (2) real Go physics execution -> (3) RAG + grounded explanation.
func (c *Client) Ask(ctx context.Context, query string, adult bool, useColor bool) (string, error) {
	if !adult {
		return "", physics.ErrNotAdult
	}
	online := c.Healthy(ctx)
	plan := c.resolvePlan(ctx, query, online)

	visual, metricsJSON, err := executePlan(plan, useColor)
	if err != nil {
		return "", err
	}
	chunks := RetrieveTopK(query, 2)
	return c.formatAnswer(ctx, query, visual, metricsJSON, chunks, online), nil
}

func (c *Client) resolvePlan(ctx context.Context, query string, online bool) ExperimentPlan {
	if !online {
		return FallbackPlan(query)
	}
	raw, err := c.complete(ctx, []chatMsg{
		{Role: "system", Content: "You are yure's biomechanics experiment planner. Output ONLY valid JSON matching the grammar."},
		{Role: "user", Content: query},
	}, 0.1, 160, PlanGrammar)
	if err != nil {
		return FallbackPlan(query)
	}
	var plan ExperimentPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return FallbackPlan(query)
	}
	return plan
}

func executePlan(plan ExperimentPlan, useColor bool) (visual, metricsJSON string, err error) {
	switch plan.Action {
	case actionFold:
		res, err := physics.RunFoldExperiment(plan.VolumeML, plan.Condition, true, plan.Axis, plan.AmpMS2, plan.FreqHz)
		if err != nil {
			return "", "", err
		}
		visual = render.Fold(res, 56, 10, useColor)
		b, err := json.Marshal(map[string]any{
			keyMode: actionFold, "evidence": physics.EvidenceModel, "volume_ml": res.VolumeML, "condition": res.Condition,
			"axis": res.Axis, "freq_hz": res.FreqHz, "amp_ms2": res.AmpMS2,
			"natupy_upper_mm": res.MaxUpMM, "natupy_lower_mm": -res.MaxDownMM, "natupy_ai": res.AI,
			"linear_upper_mm": res.LinearUpMM, "linear_lower_mm": -res.LinearDown, "linear_ai": res.LinearAI,
		})
		return visual, string(b), err

	case actionSweep:
		freqs := []float64{1.0, 1.5, 2.0, 2.5, 3.0, 3.5, 3.75, 4.0, 4.25, 4.5, 4.75, 5.0, 5.5}
		amps := []float64{1, 5, 10, 20}
		sm, err := physics.RunSweepMap(plan.VolumeML, plan.Condition, true, plan.Axis, freqs, amps)
		if err != nil {
			return "", "", err
		}
		visual = render.Sweep(sm, useColor)
		peaks := make([]map[string]any, len(sm.Amps))
		for i, a := range sm.Amps {
			cell := sm.Grid[i][sm.RidgeIdx[i]]
			peaks[i] = map[string]any{"amp_ms2": a, "peak_freq_hz": cell.FreqHz, "gain": cell.Gain, "ai": cell.AI}
		}
		b, err := json.Marshal(map[string]any{
			keyMode: actionSweep, "evidence": physics.EvidenceModel, "volume_ml": sm.VolumeML, "condition": sm.Condition,
			"axis": sm.Axis, "peaks": peaks,
		})
		return visual, string(b), err

	default:
		motion := physics.MotionPreset(plan.Motion)
		act, err := physics.SimulatePreset(physics.Options{VolumeML: plan.VolumeML, Condition: plan.Condition, Adult: true}, motion)
		if err != nil {
			return "", "", err
		}
		tw, err := physics.SimulatePreset(physics.Options{VolumeML: plan.VolumeML, Condition: plan.Condition, Adult: true, Parts: new(physics.LinearTwinParts())}, motion)
		if err != nil {
			return "", "", err
		}
		visual = render.Figure(act, tw, render.FigureOptions{
			View:     render.DefaultView(),
			Cursor:   -1,
			ColW:     24,
			ColH:     11,
			UseColor: useColor,
		})
		aMax, aMin, _ := act.TipRangeMM()
		tMax, tMin, _ := tw.TipRangeMM()
		aRMSE, hasFEM := act.RMSE19MM()
		tRMSE, _ := tw.RMSE19MM()
		topS, _ := act.TopActiveStraps(3)
		strapNames := make([]string, len(topS))
		for i, idx := range topS {
			strapNames[i] = fmt.Sprintf("S%02d", idx+1)
		}
		m := map[string]any{
			keyMode: actionFig, "evidence": act.Evidence, "volume_ml": act.VolumeML, "condition": act.Condition, "motion": act.Motion,
			"natupy_n3_y_mm": [2]float64{aMax, aMin}, "natupy_ai": physics.AsymmetryIndex(aMax, aMin),
			"linear_n3_y_mm": [2]float64{tMax, tMin}, "linear_ai": physics.AsymmetryIndex(tMax, tMin),
			"top_straps": strapNames,
		}
		if hasFEM {
			m["natupy_rmse_mm"] = aRMSE
			m["linear_rmse_mm"] = tRMSE
		}
		b, err := json.Marshal(m)
		return visual, string(b), err
	}
}

func (c *Client) formatAnswer(ctx context.Context, query, visual, metricsJSON string, chunks []Chunk, online bool) string {
	var kb strings.Builder
	for _, ch := range chunks {
		fmt.Fprintf(&kb, "[%s]\n%s\n\n", ch.Title, ch.Body)
	}

	var out strings.Builder
	out.WriteString(visual + "\n")
	out.WriteString("─── GROUNDED METRICS ───────────────────────────────────────────────────────\n")
	out.WriteString(metricsJSON + "\n\n")

	if !online {
		out.WriteString("─── LOCAL RAG CONTEXT (llama-server offline at " + c.BaseURL + ") ──────────\n")
		for _, ch := range chunks {
			fmt.Fprintf(&out, "• %s\n", ch.Title)
		}
		out.WriteString("\nローカル国産モデル（edama等）を繋ぐには別ターミナルで次を起動してください:\n")
		out.WriteString("  llama-server -m /path/to/edama-petit-mobile-m29-bal-v2.gguf --port 8080\n")
		return out.String()
	}

	sysPrompt := "あなたは yure に組み込まれた OpenOPPAI・生体力学専門の科学助手です。" +
		"必ず与えられた GROUNDED METRICS の実測値と EVIDENCE LEVEL (FEM / MODEL / DOUBTFUL) に忠実に日本語で簡潔に解説してください。" +
		"FEM シミュレーション結果と人体実測を混同せず、最後に次に試すと面白い実験を1つ提案してください。"
	userPrompt := fmt.Sprintf("質問: %s\n\nGROUNDED METRICS:\n%s\n\nREFERENCE KNOWLEDGE:\n%s", query, metricsJSON, kb.String())
	ans, err := c.complete(ctx, []chatMsg{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.3, 450, "")
	if err != nil {
		fmt.Fprintf(&out, "[LLM error: %v]\n", err)
		return out.String()
	}
	out.WriteString("─── yure AI (local llama-server) ───────────────────────────────────────────\n")
	out.WriteString(ans + "\n")
	return out.String()
}
