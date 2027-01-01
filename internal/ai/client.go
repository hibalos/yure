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
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"golang.org/x/text/unicode/norm"
)

const (
	actionFig       = "fig"
	actionFold      = "fold"
	actionSweep     = "sweep"
	actionExplain   = "explain"
	keyMode         = "mode"
	keyVolumeML     = "volume_ml"
	keyCondition    = "condition"
	keyEvidence     = "evidence"
	roleSystem      = "system"
	roleUser        = "user"
	healthPath      = "/health"
	maxRespBytes    = 1 << 20
	healthTimeout   = 2 * time.Second
	completeTimeout = 90 * time.Second
	maxRAGRunes     = 700
	planMinAmp      = 0.5
	planMaxAmp      = 50.0
	planMinFreq     = 0.5
	planMaxFreq     = 12.0
)

// PlanGrammar is a compact GBNF grammar constraining tiny local models (e.g. edama micro)
// to emit a single-line valid yure experiment JSON without whitespace loops.
// Optional leading newlines allow edama's post-</think> BPE newline boundary.
const PlanGrammar = `
root ::= lead "{\"action\":" action ",\"volume_ml\":" volume ",\"condition\":" cond ",\"motion\":" motion ",\"axis\":" axis ",\"amp_ms2\":" ampnum ",\"freq_hz\":" freqnum "}"
lead ::= ("\n" "\n"?)?
action ::= "\"fig\"" | "\"fold\"" | "\"sweep\"" | "\"explain\""
volume ::= "100" | "200" | "300" | "400" | "534.21" | "635.07" | "743.54" | "859.93" | "984.55"
cond ::= "\"none\"" | "\"bra\"" | "\"bikini\"" | "\"sports\""
motion ::= "\"run_fitted\"" | "\"run_unseen\"" | "\"dance\"" | "\"sine_y\""
axis ::= "\"x\"" | "\"y\"" | "\"z\""
ampnum ::= "50" | ([1-4] [0-9] ("." [0-9])?) | ([1-9] ("." [0-9])?) | ("0." [5-9])
freqnum ::= ("1" [0-2]) | ([1-9] ("." [0-9])?) | ("0." [5-9])
`

// PlannerSystemPrompt is the system prompt used for yure ask experiment planning.
const PlannerSystemPrompt = "yure の実験プランナーとして文法に従う JSON のみ出力してください。" +
	"action: 比較・可視化・通常質問は fig、上下反転や非対称解析は fold、共振や周波数掃引は sweep、概念説明のみは explain。" +
	"既定値: volume_ml=743.54, condition=none, motion=run_fitted, axis=y, amp_ms2=20, freq_hz=2.7。" +
	"離散体積の丸め: 743/744mL->743.54, 860mL->859.93, 985mL->984.55, 635mL->635.07, 534mL->534.21。"

// AskExplainSystemPrompt is the system prompt used for grounded yure ask explanations.
const AskExplainSystemPrompt = "あなたは yure の生体力学・OpenOPPAI専門助手です。" +
	"GROUNDED METRICS の数値と EVIDENCE (FEM/MODEL/DOUBTFUL) に忠実に、日本語で3〜5文で簡潔に解説してください。" +
	"FEM結果と人体実測は混同しないでください。"

var (
	volNumRe        = regexp.MustCompile(`\d+(?:\.\d+)?`)
	thinkBlockRe    = regexp.MustCompile(`(?s)<think>.*?</think>`)
	thinkUnclosedRe = regexp.MustCompile(`(?s)<think>.*$`)
	stopTokens      = []string{"<|im_end|>", "<|im_start|>"}
)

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

// Validate checks that every field in the plan matches supported yure parameters and ranges.
func (p ExperimentPlan) Validate() error {
	switch p.Action {
	case actionFig, actionFold, actionSweep, actionExplain:
	default:
		return fmt.Errorf("invalid action %q", p.Action)
	}
	if _, err := physics.ValidateVolume(p.VolumeML); err != nil {
		return err
	}
	if _, err := physics.NormalizeCondition(p.Condition); err != nil {
		return err
	}
	if _, err := physics.ValidateMotionPreset(p.Motion); err != nil {
		return err
	}
	if _, err := physics.ValidateAxis(p.Axis); err != nil {
		return err
	}
	if math.IsNaN(p.AmpMS2) || math.IsInf(p.AmpMS2, 0) || p.AmpMS2 < planMinAmp || p.AmpMS2 > planMaxAmp {
		return fmt.Errorf("amp_ms2 must be finite and in [%.1f, %.1f]: %g", planMinAmp, planMaxAmp, p.AmpMS2)
	}
	if math.IsNaN(p.FreqHz) || math.IsInf(p.FreqHz, 0) || p.FreqHz < planMinFreq || p.FreqHz > planMaxFreq {
		return fmt.Errorf("freq_hz must be finite and in [%.1f, %.1f]: %g", planMinFreq, planMaxFreq, p.FreqHz)
	}
	return nil
}

// Client talks to a local llama-server instance (e.g. edama-petit micro GGUF).
type Client struct {
	BaseURL    string
	HTTP       *http.Client
	HealthHTTP *http.Client
}

// NewClient constructs a Client using baseURL, YURE_LLM_URL, or localhost:8080.
func NewClient(baseURL string) *Client {
	url := cmp.Or(baseURL, os.Getenv("YURE_LLM_URL"), "http://127.0.0.1:8080")
	return &Client{
		BaseURL:    strings.TrimRight(url, "/"),
		HTTP:       &http.Client{Timeout: completeTimeout},
		HealthHTTP: &http.Client{Timeout: healthTimeout},
	}
}

func (c *Client) healthStatus(ctx context.Context) (online bool, reason string) {
	hc := c.HealthHTTP
	if hc == nil {
		hc = &http.Client{Timeout: healthTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+healthPath, nil)
	if err != nil {
		return false, fmt.Sprintf("health request failed: %v", err)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return false, fmt.Sprintf("llama-server offline: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	switch resp.StatusCode {
	case http.StatusOK:
		return true, ""
	case http.StatusServiceUnavailable:
		if strings.Contains(strings.ToLower(string(body)), "loading") {
			return false, "llama-server loading model (HTTP 503)"
		}
		return false, "llama-server unavailable/loading (HTTP 503)"
	default:
		return false, fmt.Sprintf("llama-server HTTP %d", resp.StatusCode)
	}
}

// Healthy reports whether the configured llama-server responds with HTTP 200 on /health.
func (c *Client) Healthy(ctx context.Context) bool {
	online, _ := c.healthStatus(ctx)
	return online
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatReq struct {
	Messages           []chatMsg      `json:"messages"`
	Temperature        float64        `json:"temperature"`
	MaxTokens          int            `json:"max_tokens"`
	Grammar            string         `json:"grammar,omitempty"`
	Stop               []string       `json:"stop,omitempty"`
	MinP               float64        `json:"min_p,omitempty"`
	DryMultiplier      float64        `json:"dry_multiplier,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type chatResp struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type completeOpts struct {
	temperature   float64
	maxTokens     int
	grammar       string
	minP          float64
	dryMultiplier float64
}

func stripThinkTags(s string) string {
	s = thinkBlockRe.ReplaceAllString(s, "")
	s = thinkUnclosedRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func (c *Client) complete(ctx context.Context, messages []chatMsg, opts completeOpts) (string, error) {
	normMsgs := make([]chatMsg, len(messages))
	for i, m := range messages {
		normMsgs[i] = chatMsg{Role: m.Role, Content: norm.NFC.String(m.Content)}
	}
	body, err := json.Marshal(chatReq{
		Messages:           normMsgs,
		Temperature:        opts.temperature,
		MaxTokens:          opts.maxTokens,
		Grammar:            opts.grammar,
		Stop:               stopTokens,
		MinP:               opts.minP,
		DryMultiplier:      opts.dryMultiplier,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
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
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxRespBytes {
		return "", fmt.Errorf("llama-server response exceeded %d bytes", maxRespBytes)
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
	choice := parsed.Choices[0]
	if choice.FinishReason == "length" {
		return "", errors.New("llama-server response truncated (finish_reason=length)")
	}
	content := stripThinkTags(choice.Message.Content)
	if content == "" {
		return "", errors.New("llama-server returned empty content")
	}
	return content, nil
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

func isASCIIAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

func isASCIIAlpha(r rune) bool {
	return r >= 'a' && r <= 'z'
}

func hasVolumeUnitPrefix(afterTrim string) bool {
	for _, unit := range []string{"ml", "cc"} {
		if rest, ok := strings.CutPrefix(afterTrim, unit); ok {
			if rest == "" {
				return true
			}
			r, _ := utf8.DecodeRuneInString(rest)
			if !isASCIIAlphaNum(r) {
				return true
			}
		}
	}
	return false
}

func hasDisallowedUnitSuffix(afterRaw, afterTrim string) bool {
	if afterRaw != "" {
		r, _ := utf8.DecodeRuneInString(afterRaw)
		if isASCIIAlpha(r) || strings.ContainsRune("%年月日 時分秒回倍点本人°度円", r) && r != ' ' {
			return true
		}
	}
	for _, bad := range []string{"%", "hz", "fps", "mm", "cm", "m/s", "ms", "deg", "rad", "年", "秒", "回", "倍"} {
		if strings.HasPrefix(afterTrim, bad) {
			return true
		}
	}
	return false
}

func snapDiscreteVolume(v float64) (float64, bool) {
	bestVol := 0.0
	bestDiff := 1.0 + 1e-9
	matched := false
	for _, allowed := range physics.VolumesML {
		diff := math.Abs(v - allowed)
		if diff <= 1.0 && diff < bestDiff {
			bestDiff = diff
			bestVol = allowed
			matched = true
		}
	}
	return bestVol, matched
}

func extractVolumeML(q string) (float64, bool) {
	matches := volNumRe.FindAllStringIndex(q, -1)
	bareCandidate := 0.0
	hasBare := false

	for _, loc := range matches {
		start, end := loc[0], loc[1]
		if start > 0 {
			prev, _ := utf8.DecodeLastRuneInString(q[:start])
			if prev == '.' || isASCIIAlpha(prev) {
				continue
			}
		}
		var v float64
		if _, err := fmt.Sscanf(q[start:end], "%f", &v); err != nil {
			continue
		}
		vol, ok := snapDiscreteVolume(v)
		if !ok {
			continue
		}
		afterRaw := q[end:]
		afterTrim := strings.TrimSpace(afterRaw)
		if hasVolumeUnitPrefix(afterTrim) {
			return vol, true
		}
		if !hasBare && !hasDisallowedUnitSuffix(afterRaw, afterTrim) {
			bareCandidate = vol
			hasBare = true
		}
	}
	return bareCandidate, hasBare
}

// FallbackPlan heuristically maps a query to a valid experiment plan when llama-server is offline.
func FallbackPlan(query string) ExperimentPlan {
	q := strings.ToLower(norm.NFC.String(query))
	plan := ExperimentPlan{
		Action:    actionFig,
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		Axis:      "y",
		AmpMS2:    20.0,
		FreqHz:    2.7,
	}
	hasVol := false
	if vol, ok := extractVolumeML(q); ok {
		plan.VolumeML = vol
		hasVol = true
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
	if plan.Action == actionFig && !hasVol && plan.Condition == physics.CondNone && IsKnowledgeQuery(q) {
		plan.Action = actionExplain
	}
	plan.Axis = matchRule(q, []keywordRule{
		{terms: []string{"横", "左右"}, value: "x"},
	}, plan.Axis)
	return plan
}

type planResolution struct {
	plan           ExperimentPlan
	fromLLM        bool
	fallbackReason string
}

func formatPlanHeader(res planResolution) string {
	p := res.plan
	var summary string
	if p.Action == actionExplain {
		summary = "action=explain (OpenOPPAI encyclopedia)"
	} else {
		summary = fmt.Sprintf("action=%s volume=%s mL condition=%s motion=%s axis=%s amp=%.1f m/s² freq=%.2f Hz",
			p.Action, physics.FormatVolume(p.VolumeML), p.Condition, p.Motion, p.Axis, p.AmpMS2, p.FreqHz)
	}
	if res.fromLLM {
		return "PLAN: LLM  |  " + summary + "\n"
	}
	return fmt.Sprintf("PLAN: FALLBACK (reason: %s)  |  %s\n", res.fallbackReason, summary)
}

// Ask orchestrates: (1) GBNF-constrained plan -> (2) real Go physics execution -> (3) RAG + grounded explanation.
func (c *Client) Ask(ctx context.Context, query string, adult bool, useColor bool) (string, error) {
	if !adult {
		return "", physics.ErrNotAdult
	}
	online, healthReason := c.healthStatus(ctx)
	res := c.resolvePlan(ctx, query, online, healthReason)

	visual, metricsJSON, err := executePlan(res.plan, useColor)
	if err != nil {
		return "", err
	}
	chunks := RetrieveTopK(query, 2)
	header := formatPlanHeader(res)
	return header + c.formatAnswer(ctx, query, visual, metricsJSON, chunks, online), nil
}

func (c *Client) resolvePlan(ctx context.Context, query string, online bool, healthReason string) planResolution {
	if !online {
		return planResolution{plan: FallbackPlan(query), fallbackReason: healthReason}
	}
	raw, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: PlannerSystemPrompt},
		{Role: roleUser, Content: query},
	}, completeOpts{temperature: 0.1, maxTokens: 160, grammar: PlanGrammar})
	if err != nil {
		return planResolution{plan: FallbackPlan(query), fallbackReason: fmt.Sprintf("planner error: %v", err)}
	}
	var plan ExperimentPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return planResolution{plan: FallbackPlan(query), fallbackReason: fmt.Sprintf("invalid planner JSON: %v", err)}
	}
	if err := plan.Validate(); err != nil {
		return planResolution{plan: FallbackPlan(query), fallbackReason: fmt.Sprintf("invalid planner output: %v", err)}
	}
	plan.Condition, _ = physics.NormalizeCondition(plan.Condition)
	plan.Axis, _ = physics.ValidateAxis(plan.Axis)
	return planResolution{plan: plan, fromLLM: true}
}

// DefaultSweepFreqs returns the default frequency grid (Hz) used by yure ask sweeps.
func DefaultSweepFreqs() []float64 {
	return []float64{1.0, 1.5, 2.0, 2.5, 3.0, 3.5, 3.75, 4.0, 4.25, 4.5, 4.75, 5.0, 5.5}
}

// DefaultSweepAmps returns the default acceleration amplitudes (m/s^2) used by yure ask sweeps.
func DefaultSweepAmps() []float64 {
	return []float64{1, 5, 10, 20}
}

// BuildFoldMetricsJSON encodes the GROUNDED METRICS JSON for a fold experiment.
func BuildFoldMetricsJSON(res *physics.FoldResult) (string, error) {
	b, err := json.Marshal(map[string]any{
		keyMode: actionFold, keyEvidence: physics.EvidenceModel, keyVolumeML: res.VolumeML, keyCondition: res.Condition,
		"axis": res.Axis, "freq_hz": res.FreqHz, "amp_ms2": res.AmpMS2,
		"natupy_upper_mm": res.MaxUpMM, "natupy_lower_mm": -res.MaxDownMM, "natupy_ai": res.AI,
		"linear_upper_mm": res.LinearUpMM, "linear_lower_mm": -res.LinearDown, "linear_ai": res.LinearAI,
	})
	return string(b), err
}

// BuildSweepMetricsJSON encodes the GROUNDED METRICS JSON for a sweep resonance map.
func BuildSweepMetricsJSON(sm *physics.SweepMap) (string, error) {
	peaks := make([]map[string]any, len(sm.Amps))
	for i, a := range sm.Amps {
		cell := sm.Grid[i][sm.RidgeIdx[i]]
		peaks[i] = map[string]any{"amp_ms2": a, "peak_freq_hz": cell.FreqHz, "gain": cell.Gain, "ai": cell.AI}
	}
	b, err := json.Marshal(map[string]any{
		keyMode: actionSweep, keyEvidence: physics.EvidenceModel, keyVolumeML: sm.VolumeML, keyCondition: sm.Condition,
		"axis": sm.Axis, "peaks": peaks,
	})
	return string(b), err
}

// BuildFigMetricsJSON encodes the GROUNDED METRICS JSON for an active vs linear-twin simulation pair.
func BuildFigMetricsJSON(act, tw *physics.Trace) (string, error) {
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
		keyMode: actionFig, keyEvidence: act.Evidence, keyVolumeML: act.VolumeML, keyCondition: act.Condition, "motion": act.Motion,
		"natupy_n3_y_mm": [2]float64{aMax, aMin}, "natupy_ai": physics.AsymmetryIndex(aMax, aMin),
		"linear_n3_y_mm": [2]float64{tMax, tMin}, "linear_ai": physics.AsymmetryIndex(tMax, tMin),
		"top_straps": strapNames,
	}
	if hasFEM {
		m["natupy_rmse_mm"] = aRMSE
		m["linear_rmse_mm"] = tRMSE
	}
	if act.FEMQuality != "" {
		m["fem_quality"] = act.FEMQuality
	}
	if act.ValidationRole != "" {
		m["validation_role"] = act.ValidationRole
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func executePlan(plan ExperimentPlan, useColor bool) (visual, metricsJSON string, err error) {
	switch plan.Action {
	case actionExplain:
		return "", "", nil

	case actionFold:
		res, err := physics.RunFoldExperiment(plan.VolumeML, plan.Condition, true, plan.Axis, plan.AmpMS2, plan.FreqHz)
		if err != nil {
			return "", "", err
		}
		visual = render.Fold(res, 56, 10, useColor)
		metricsJSON, err = BuildFoldMetricsJSON(res)
		return visual, metricsJSON, err

	case actionSweep:
		sm, err := physics.RunSweepMap(plan.VolumeML, plan.Condition, true, plan.Axis, DefaultSweepFreqs(), DefaultSweepAmps())
		if err != nil {
			return "", "", err
		}
		visual = render.Sweep(sm, useColor)
		metricsJSON, err = BuildSweepMetricsJSON(sm)
		return visual, metricsJSON, err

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
		metricsJSON, err = BuildFigMetricsJSON(act, tw)
		return visual, metricsJSON, err
	}
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

// FormatRAGContext formats retrieved knowledge chunks capped to the local prompt budget.
func FormatRAGContext(chunks []Chunk) string {
	var kb strings.Builder
	for _, ch := range chunks {
		fmt.Fprintf(&kb, "[%s]\n%s\n\n", ch.Title, ch.Body)
	}
	return truncateRunes(strings.TrimSpace(kb.String()), maxRAGRunes)
}

// FormatAskExplainPrompt builds the user prompt for yure ask grounded explanations.
func FormatAskExplainPrompt(query, metricsJSON string, chunks []Chunk) string {
	kbText := FormatRAGContext(chunks)
	if metricsJSON == "" {
		return fmt.Sprintf("質問: %s\n知識:\n%s", query, kbText)
	}
	return fmt.Sprintf("質問: %s\nMETRICS: %s\n知識:\n%s", query, metricsJSON, kbText)
}

func (c *Client) formatAnswer(ctx context.Context, query, visual, metricsJSON string, chunks []Chunk, online bool) string {
	var out strings.Builder
	if visual != "" {
		out.WriteString(visual + "\n")
	}
	if metricsJSON != "" {
		out.WriteString("─── GROUNDED METRICS ───────────────────────────────────────────────────────\n")
		out.WriteString(metricsJSON + "\n\n")
	}

	if !online {
		out.WriteString("─── LOCAL RAG CONTEXT (llama-server offline at " + c.BaseURL + ") ──────────\n")
		if len(chunks) == 0 {
			out.WriteString("• (no matching knowledge chunks)\n")
		} else {
			for _, ch := range chunks {
				fmt.Fprintf(&out, "• %s\n", ch.Title)
				if metricsJSON == "" {
					writeChunkExcerpt(&out, ch, 4)
				}
			}
		}
		out.WriteString("\nローカル国産モデル（edama-yure 等）を繋ぐには別ターミナルで次を起動してください:\n")
		out.WriteString("  llama-server -m /path/to/edama-yure-m20-v1.gguf --port 8080\n")
		return out.String()
	}

	userPrompt := FormatAskExplainPrompt(query, metricsJSON, chunks)
	ans, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: AskExplainSystemPrompt},
		{Role: roleUser, Content: userPrompt},
	}, completeOpts{temperature: 0.3, maxTokens: 220, minP: 0.06, dryMultiplier: 0.8})
	if err != nil {
		fmt.Fprintf(&out, "[LLM error: %v]\n", err)
		return out.String()
	}
	out.WriteString("─── yure AI (local llama-server) ───────────────────────────────────────────\n")
	out.WriteString(ans + "\n")
	return out.String()
}

func writeChunkExcerpt(out *strings.Builder, ch Chunk, maxLines int) {
	count := 0
	for line := range strings.SplitSeq(ch.Body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == ch.Title {
			continue
		}
		trimmed = strings.TrimPrefix(trimmed, "- ")
		trimmed = strings.TrimPrefix(trimmed, "> ")
		out.WriteString("  " + trimmed + "\n")
		count++
		if count >= maxLines {
			break
		}
	}
}
