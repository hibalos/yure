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
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"golang.org/x/text/unicode/norm"
)

const (
	actionFig             = "fig"
	actionFold            = "fold"
	actionSweep           = "sweep"
	actionExplain         = "explain"
	keyMode               = "mode"
	keyVolumeML           = "volume_ml"
	keyCondition          = "condition"
	keyMotion             = "motion"
	keyAxis               = "axis"
	keyEvidence           = "evidence"
	keyFEMQuality         = "fem_quality"
	keyInterpLoML         = "interp_lo_ml"
	keyInterpHiML         = "interp_hi_ml"
	langEN                = "en"
	langJA                = "ja"
	roleSystem            = "system"
	roleUser              = "user"
	healthPath            = "/health"
	maxRespBytes          = 1 << 20
	healthTimeout         = 2 * time.Second
	completeTimeout       = 90 * time.Second
	encyclopediaMaxTokens = 320
	encyclopediaTemp      = 0.2
	planMinAmp            = 0.5
	planMaxAmp            = 50.0
	planMinFreq           = 0.5
	planMaxFreq           = 12.0
)

// Exported RAG context rune budgets shared across inference and dataset generation.
const (
	GroundedRAGRunes     = 650
	EncyclopediaRAGRunes = 1100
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
	"GROUNDED METRICS の数値と EVIDENCE (FEM/MODEL/DOUBTFUL/INTERPOLATED) に忠実に、日本語で3〜5文で簡潔に解説してください。" +
	"FEM結果と人体実測は混同しないでください。"

// AskExplainSystemPromptEN is the English system prompt used for grounded yure ask explanations.
const AskExplainSystemPromptEN = "You are the yure biomechanics & OpenOPPAI specialist. " +
	"Answer concisely in 3-5 English sentences strictly grounded in GROUNDED METRICS and EVIDENCE (FEM/MODEL/DOUBTFUL/INTERPOLATED/INTERP/DOUBT). " +
	"Never confuse FEM results with direct human measurements."

// EncyclopediaSystemPrompt is the system prompt used for card-grounded living-encyclopedia answers.
const EncyclopediaSystemPrompt = "あなたは yure の軟組織物理・関連実装集の生き字引です。" +
	"提供された知識カードのみを根拠にし、カードに無い事実・数値・リンクは絶対に作らないでください。" +
	"作者名・@ハンドル・リポジトリ名・留保ラベル（開発休止中・条件未公開・ライセンス未記載・対FEMのみ・人体実測未比較）を厳密にコピーしてください。" +
	"複数対象の比較では「1対象1箇条書き＋全対象に触れるまとめ1文」で日本語で簡潔に回答してください。"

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
	Lens      string  `json:"lens,omitempty"`
}

func validateRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("%s must be finite and in [%.1f, %.1f]: %g", name, lo, hi, v)
	}
	return nil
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
	if p.Lens != "" {
		if _, err := render.ParseLens(p.Lens); err != nil {
			return err
		}
	}
	if err := validateRange("amp_ms2", p.AmpMS2, planMinAmp, planMaxAmp); err != nil {
		return err
	}
	return validateRange("freq_hz", p.FreqHz, planMinFreq, planMaxFreq)
}

// Client talks to a local llama-server instance (e.g. edama-petit micro GGUF).
type Client struct {
	BaseURL    string
	Lang       string
	HTTP       *http.Client
	HealthHTTP *http.Client
}

func (c *Client) effectiveLang(override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	if c != nil && strings.TrimSpace(c.Lang) != "" {
		return c.Lang
	}
	return langJA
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

func sanitizeNetErr(err error) string {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		safe := *ue
		safe.URL = config.SanitizeURL(ue.URL)
		return safe.Error()
	}
	return err.Error()
}

func (c *Client) healthStatus(ctx context.Context) (online bool, reason string) {
	hc := c.HealthHTTP
	if hc == nil {
		hc = &http.Client{Timeout: healthTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+healthPath, nil)
	if err != nil {
		return false, "health request failed: " + sanitizeNetErr(err)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return false, "llama-server offline: " + sanitizeNetErr(err)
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
		return "", errors.New(sanitizeNetErr(err))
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
	for _, bad := range []string{"%", "hz", "fps", "bpm", "percent", "frame", "frames", "step", "steps", "mm", "cm", "m/s", "ms", "deg", "rad", "年", "秒", "回", "倍"} {
		if strings.HasPrefix(afterTrim, bad) {
			return true
		}
	}
	return false
}

var discreteIntShorthand = map[string]float64{
	"534": 534.21,
	"635": 635.07,
	"743": 743.54,
	"744": 743.54,
	"860": 859.93,
	"985": 984.55,
}

func snapDiscreteVolume(rawTok string, v float64) (float64, bool) {
	if canonical, ok := physics.IsDiscreteVolume(v); ok {
		return canonical, true
	}
	if !strings.Contains(rawTok, ".") {
		if snapped, ok := discreteIntShorthand[rawTok]; ok {
			return snapped, true
		}
	}
	return 0, false
}

func endsWithASCIIWord(s, word string) bool {
	if !strings.HasSuffix(s, word) {
		return false
	}
	idx := len(s) - len(word)
	if idx == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:idx])
	return !isASCIIIdentChar(r)
}

func hasVolumeContextCue(before string) bool {
	s := strings.TrimRight(before, " \t=:：をはがにの→/")
	for _, prep := range []string{"to", "is", "at", "of"} {
		if endsWithASCIIWord(s, prep) {
			s = strings.TrimRight(s[:len(s)-len(prep)], " \t=:：")
			break
		}
	}
	return strings.HasSuffix(s, "体積") || endsWithASCIIWord(s, "volume") || endsWithASCIIWord(s, "vol")
}

func hasNoChangeNegation(query string) bool {
	q := strings.ToLower(norm.NFC.String(query))
	return containsAny(q,
		"変更しないで", "変えないで", "変えずに", "変更せず",
		"don't change", "dont change", "do not change", "without changing",
	)
}

type extractedVolume struct {
	vol      float64
	explicit bool
}

func hasInvalidVolPrefix(before string) bool {
	if before == "" {
		return false
	}
	prev, _ := utf8.DecodeLastRuneInString(before)
	return prev == '.' || prev == '-' || prev == '−' || isASCIIAlpha(prev)
}

func parseVolumeCandidate(q string, start, end int) (extractedVolume, bool) {
	if hasInvalidVolPrefix(q[:start]) {
		return extractedVolume{}, false
	}
	rawTok := q[start:end]
	var v float64
	if _, err := fmt.Sscanf(rawTok, "%f", &v); err != nil {
		return extractedVolume{}, false
	}
	afterRaw := q[end:]
	afterTrim := strings.TrimSpace(afterRaw)
	hasUnit := hasVolumeUnitPrefix(afterTrim)
	explicit := hasUnit || hasVolumeContextCue(q[:start])
	badSuffix := hasDisallowedUnitSuffix(afterRaw, afterTrim)

	if vol, ok := snapDiscreteVolume(rawTok, v); ok {
		if explicit {
			return extractedVolume{vol: vol, explicit: true}, true
		}
		if !badSuffix {
			return extractedVolume{vol: vol, explicit: false}, true
		}
		return extractedVolume{}, false
	}
	if explicit && v >= physics.MinVolumeML && v <= physics.MaxVolumeML && (hasUnit || !badSuffix) {
		return extractedVolume{vol: v, explicit: true}, true
	}
	return extractedVolume{}, false
}

func extractVolumeCandidates(q string) []extractedVolume {
	matches := volNumRe.FindAllStringIndex(q, -1)
	var out []extractedVolume
	for _, loc := range matches {
		if cand, ok := parseVolumeCandidate(q, loc[0], loc[1]); ok {
			out = append(out, cand)
		}
	}
	return out
}

func extractVolumeML(q string) (float64, bool) {
	cands := extractVolumeCandidates(q)
	for _, c := range cands {
		if c.explicit {
			return c.vol, true
		}
	}
	if len(cands) > 0 {
		return cands[0].vol, true
	}
	return 0, false
}

func extractSingleExplicitVolumeML(query string) (float64, bool) {
	cands := extractVolumeCandidates(strings.ToLower(norm.NFC.String(query)))
	var distinct []float64
	hasExplicit := false
	for _, c := range cands {
		if c.explicit {
			hasExplicit = true
		}
		dup := false
		for _, prev := range distinct {
			if math.Abs(prev-c.vol) < 1e-6 {
				dup = true
				break
			}
		}
		if !dup {
			distinct = append(distinct, c.vol)
		}
	}
	if len(distinct) != 1 || !hasExplicit {
		return 0, false
	}
	return distinct[0], true
}

func extractSingleInterpolatedVolumeML(query string) (float64, bool) {
	vol, ok := extractSingleExplicitVolumeML(query)
	if !ok {
		return 0, false
	}
	if _, disc := physics.IsDiscreteVolume(vol); disc {
		return 0, false
	}
	return vol, true
}

func hasExplicitExperimentCue(q string) bool {
	return containsAny(q,
		actionFold, actionSweep, "スイープ", "掃引", "図", "見せて", "描", "表示",
		"シミュ", "比較図", "マップ", "反転", "並べて", "計算", "検証して",
		"走らせて", "回して", "レンズ", "lens", "下死点", "上死点",
	)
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
	if IsFreeSwayConceptQuery(q) {
		plan.Action = actionExplain
		return plan
	}
	hasVol := false
	if vol, ok := extractVolumeML(q); ok {
		plan.VolumeML = vol
		hasVol = true
	}
	if !hasVol && !hasExplicitExperimentCue(q) && IsKnowledgeQuery(q) {
		plan.Action = actionExplain
		return plan
	}
	if cond := parseLabCondition(q); cond != "" {
		plan.Condition = cond
	}
	plan.Action = matchRule(q, []keywordRule{
		{terms: []string{"共振", "周波数", actionSweep}, value: actionSweep},
		{terms: []string{"反転", "非対称", actionFold}, value: actionFold},
	}, plan.Action)
	plan.Axis = matchRule(q, []keywordRule{
		{terms: []string{"横", "左右"}, value: "x"},
	}, plan.Axis)
	if mot, ok := extractExplicitMotion(q); ok {
		plan.Motion = mot
	}
	return plan
}

type planResolution struct {
	plan           ExperimentPlan
	fromLLM        bool
	fallbackReason string
}

func formatPlanHeader(res planResolution, vols []float64) string {
	p := res.plan
	var summary string
	if p.Action == actionExplain {
		summary = "action=explain (OpenOPPAI encyclopedia)"
	} else {
		volPart := "volume=" + physics.FormatVolume(p.VolumeML) + " mL"
		if len(vols) >= 2 {
			parts := make([]string, len(vols))
			for i, v := range vols {
				parts[i] = physics.FormatVolume(v)
			}
			volPart = "volumes=[" + strings.Join(parts, ", ") + "] mL"
		}
		summary = fmt.Sprintf("action=%s %s condition=%s motion=%s axis=%s amp=%.1f m/s² freq=%.2f Hz",
			p.Action, volPart, p.Condition, p.Motion, p.Axis, p.AmpMS2, p.FreqHz)
		if p.Lens != "" {
			summary += " lens=" + p.Lens
		}
	}
	if res.fromLLM {
		return "PLAN: LLM  |  " + summary + "\n"
	}
	return fmt.Sprintf("PLAN: FALLBACK (reason: %s)  |  %s\n", res.fallbackReason, summary)
}

// Ask orchestrates: (1) GBNF-constrained plan -> (2) real Go physics execution -> (3) RAG + grounded explanation.
func (c *Client) Ask(ctx context.Context, query string, adult bool, useColor bool) (string, error) {
	return c.AskWithLensLang(ctx, query, "", "", adult, useColor)
}

// AskWithLens runs Ask, optionally forcing a Compare3 lens (ablation|garment|fps|physbone) on fig execution.
func (c *Client) AskWithLens(ctx context.Context, query, lens string, adult bool, useColor bool) (string, error) {
	return c.AskWithLensLang(ctx, query, lens, "", adult, useColor)
}

func validateAskPreconditions(query, lens, effLang string, adult bool) (render.LensMode, error) {
	if !adult {
		return "", physics.ErrNotAdult
	}
	var parsedLens render.LensMode
	if lens != "" {
		var err error
		parsedLens, err = render.ParseLens(lens)
		if err != nil {
			return "", err
		}
	}
	if !hasNoChangeNegation(query) {
		if rawTok, _, outOfRange := detectOutOfRangeExplicitVolume(query); outOfRange {
			if isEnglishLang(effLang) {
				return "", fmt.Errorf("volume %s is out of supported range [%.1f, %g] mL", rawTok, physics.MinVolumeML, physics.MaxVolumeML)
			}
			return "", fmt.Errorf("体積 %s は対応範囲（%.1f〜%g mL）外です", rawTok, physics.MinVolumeML, physics.MaxVolumeML)
		}
	}
	return parsedLens, nil
}

// AskWithLensLang runs Ask with optional Compare3 lens override and explicit language ("ja" or "en").
func (c *Client) AskWithLensLang(ctx context.Context, query, lens, lang string, adult bool, useColor bool) (string, error) {
	effLang := c.effectiveLang(lang)
	parsedLens, err := validateAskPreconditions(query, lens, effLang, adult)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if IsFreeSwayConceptQuery(query) && parsedLens == "" {
		res := planResolution{
			plan:           ExperimentPlan{Action: actionExplain},
			fallbackReason: "built-in free-sway guide",
		}
		return formatPlanHeader(res, nil) + formatFreeSwayConceptAnswer(effLang) + "\n", nil
	}
	online, healthReason := c.healthStatus(ctx)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	res := c.resolvePlan(ctx, query, online, healthReason)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if parsedLens != "" {
		res.plan.Action = actionFig
		res.plan.Lens = string(parsedLens)
	}
	var compareVols []float64
	if res.plan.Action != actionExplain && !hasNoChangeNegation(query) {
		compareVols = extractDistinctVolumesForCompare(query)
	}
	var (
		visual      string
		metricsJSON string
		meta        groundedCheckMeta
	)
	if len(compareVols) >= 2 {
		visual, metricsJSON, meta, err = executeMultiVolumeCompare(res.plan, compareVols, useColor, effLang)
	} else {
		visual, metricsJSON, meta, err = executePlanWithMeta(res.plan, useColor)
	}
	if err != nil {
		return "", err
	}
	k := 2
	if res.plan.Action == actionExplain {
		k = EncyclopediaTopK(query)
	}
	ans := c.formatAnswer(ctx, query, visual, metricsJSON, meta, RetrieveTopK(query, k), online, effLang)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return formatPlanHeader(res, compareVols) + ans, nil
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
	if plan.Action != actionExplain && !hasNoChangeNegation(query) {
		if vol, ok := extractSingleExplicitVolumeML(query); ok {
			plan.VolumeML = vol
		}
		if mot, ok := extractExplicitMotion(query); ok {
			plan.Motion = mot
		}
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
	ev := res.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	m := map[string]any{
		keyMode: actionFold, keyEvidence: ev, keyVolumeML: res.VolumeML, keyCondition: res.Condition,
		keyAxis: res.Axis, "freq_hz": res.FreqHz, "amp_ms2": res.AmpMS2,
		"natupy_upper_mm": res.MaxUpMM, "natupy_lower_mm": -res.MaxDownMM, "natupy_ai": res.AI,
		"linear_upper_mm": res.LinearUpMM, "linear_lower_mm": -res.LinearDown, "linear_ai": res.LinearAI,
	}
	if res.Interpolated {
		m[keyInterpLoML] = res.InterpLoML
		m[keyInterpHiML] = res.InterpHiML
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// BuildSweepMetricsJSON encodes the GROUNDED METRICS JSON for a sweep resonance map.
func BuildSweepMetricsJSON(sm *physics.SweepMap) (string, error) {
	ev := sm.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	peaks := make([]map[string]any, len(sm.Amps))
	for i, a := range sm.Amps {
		cell := sm.Grid[i][sm.RidgeIdx[i]]
		peaks[i] = map[string]any{"amp_ms2": a, "peak_freq_hz": cell.FreqHz, "gain": cell.Gain, "ai": cell.AI}
	}
	m := map[string]any{
		keyMode: actionSweep, keyEvidence: ev, keyVolumeML: sm.VolumeML, keyCondition: sm.Condition,
		keyAxis: sm.Axis, "peaks": peaks,
	}
	if sm.Interpolated {
		m[keyInterpLoML] = sm.InterpLoML
		m[keyInterpHiML] = sm.InterpHiML
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func attachTraceEvidence(m map[string]any, tr *physics.Trace) {
	if tr == nil {
		m[keyEvidence] = physics.EvidenceModel
		return
	}
	ev := tr.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	m[keyEvidence] = ev
	if tr.FEMQuality != "" {
		m[keyFEMQuality] = tr.FEMQuality
	}
	if tr.Interpolated {
		lo, hi := tr.InterpLoML, tr.InterpHiML
		if lo == 0 && hi == 0 {
			lo, hi, _ = physics.InterpolationBounds(tr.VolumeML)
		}
		m[keyInterpLoML] = lo
		m[keyInterpHiML] = hi
	}
}

// BuildFigMetricsJSON encodes the GROUNDED METRICS JSON for an active vs linear-twin simulation pair.
func BuildFigMetricsJSON(act, tw *physics.Trace) (string, error) {
	aMax, aMin, aPtP := act.TipRangeMM()
	tMax, tMin, _ := tw.TipRangeMM()
	aRMSE, hasFEM := act.RMSE19MM()
	tRMSE, _ := tw.RMSE19MM()
	_, _, fPtP, hasFEMRange := act.FEMTipRangeMM()
	topS, _ := act.TopActiveStraps(3)
	strapNames := make([]string, len(topS))
	for i, idx := range topS {
		strapNames[i] = fmt.Sprintf("S%02d", idx+1)
	}
	m := map[string]any{
		keyMode: actionFig, keyVolumeML: act.VolumeML, keyCondition: act.Condition, keyMotion: act.Motion,
		"natupy_n3_y_mm": [2]float64{aMax, aMin}, "natupy_ai": physics.AsymmetryIndex(aMax, aMin),
		"linear_n3_y_mm": [2]float64{tMax, tMin}, "linear_ai": physics.AsymmetryIndex(tMax, tMin),
		"top_straps": strapNames,
	}
	attachTraceEvidence(m, act)
	if hasFEM {
		m["natupy_rmse_mm"] = aRMSE
		m["linear_rmse_mm"] = tRMSE
	}
	if hasFEMRange && fPtP > 1e-9 {
		m["fem_ptp_mm"] = round3(fPtP)
		m["natupy_ptp_mm"] = round3(aPtP)
		m["delta_ptp_pct"] = round2((aPtP - fPtP) / fPtP * 100.0)
	}
	if act.ValidationRole != "" {
		m["validation_role"] = act.ValidationRole
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func marshalJSONMap(m map[string]any) (string, error) {
	b, err := json.Marshal(m)
	return string(b), err
}

func buildFPSMetrics(res *physics.FPSComparisonResult) map[string]any {
	m := map[string]any{
		keyMode: "fig_fps", keyVolumeML: res.VolumeML, keyCondition: res.Condition, keyMotion: res.Motion,
		"native_fps": round2(res.NativeFPS), "native_ptp_mm": round2(res.NativePtPMM),
		"fps60_ptp_mm": round2(res.FPS60PtPMM), "fps60_delta_pct": round2(res.Delta60Pct),
		"fps30_ptp_mm": round2(res.FPS30PtPMM), "fps30_delta_pct": round2(res.Delta30Pct),
	}
	attachTraceEvidence(m, res.Native)
	return m
}

func buildPhysBoneMetrics(res *physics.PhysBoneComparisonResult) map[string]any {
	m := map[string]any{
		keyMode: "fig_physbone", keyVolumeML: res.VolumeML, keyCondition: res.Condition, keyMotion: res.Motion,
		"amp_k_scale": round2(res.AmpKScale), "amp_lag_ms": round2(res.AmpLagMS),
		"amp_ptp_ratio": round3(res.AmpPtPRatio), "phase_k_scale": round2(res.PhaseKScale),
		"phase_lag_ms": round2(res.PhaseLagMS), "phase_ptp_ratio": round3(res.PhasePtPRatio),
	}
	attachTraceEvidence(m, res.NatuPy)
	return m
}

func executeFigLensWithMeta(plan ExperimentPlan, opts render.FigureOptions) (visual, metricsJSON string, meta groundedCheckMeta, err error) {
	motion := physics.MotionPreset(plan.Motion)
	switch render.LensMode(plan.Lens) {
	case render.LensGarment:
		res, err := physics.SimulateGarmentComparison(plan.VolumeML, motion, true)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		gm := map[string]any{
			keyMode: "fig_garment", keyVolumeML: res.VolumeML, keyMotion: res.Motion,
			"none_ptp_mm": round2(res.NonePtPMM), "bra_ptp_mm": round2(res.BraPtPMM),
			"sports_ptp_mm": round2(res.SportsPtPMM), "bra_delta_pct": round2(res.BraDeltaPct),
			"sports_delta_pct": round2(res.SportsDeltaPct),
		}
		attachTraceEvidence(gm, res.None)
		if res.Sports != nil {
			gm["sports_evidence"] = res.Sports.Evidence
			if res.Sports.FEMQuality != "" {
				gm["sports_fem_quality"] = res.Sports.FEMQuality
			}
		}
		mj, err := marshalJSONMap(gm)
		return render.FigureGarment(res, opts), mj, metaFromGarment(res), err
	case render.LensFPS:
		res, err := physics.SimulateFPSComparison(plan.VolumeML, plan.Condition, motion, true)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		mj, err := marshalJSONMap(buildFPSMetrics(res))
		return render.FigureFPS(res, opts), mj, metaFromFPS(res), err
	case render.LensPhysBone:
		res, err := physics.SimulatePhysBoneComparison(plan.VolumeML, plan.Condition, motion, true)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		mj, err := marshalJSONMap(buildPhysBoneMetrics(res))
		return render.FigurePhysBone(res, opts), mj, metaFromPhysBone(res), err
	case render.LensAblation:
		act, err := physics.SimulatePreset(physics.Options{VolumeML: plan.VolumeML, Condition: plan.Condition, Adult: true}, motion)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		tw, err := physics.SimulatePreset(physics.Options{VolumeML: plan.VolumeML, Condition: plan.Condition, Adult: true, Parts: new(physics.LinearTwinParts())}, motion)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		metricsJSON, err = BuildFigMetricsJSON(act, tw)
		return render.Figure(act, tw, opts), metricsJSON, metaFromFig(act, tw), err
	default:
		return "", "", groundedCheckMeta{}, fmt.Errorf("invalid lens %q", plan.Lens)
	}
}

func executePlan(plan ExperimentPlan, useColor bool) (visual, metricsJSON string, err error) {
	visual, metricsJSON, _, err = executePlanWithMeta(plan, useColor)
	return visual, metricsJSON, err
}

func executePlanWithMeta(plan ExperimentPlan, useColor bool) (visual, metricsJSON string, meta groundedCheckMeta, err error) {
	switch plan.Action {
	case actionExplain:
		return "", "", groundedCheckMeta{Mode: actionExplain}, nil

	case actionFold:
		res, err := physics.RunFoldExperiment(plan.VolumeML, plan.Condition, true, plan.Axis, plan.AmpMS2, plan.FreqHz)
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		visual = render.Fold(res, 56, 10, useColor)
		metricsJSON, err = BuildFoldMetricsJSON(res)
		return visual, metricsJSON, metaFromFold(res), err

	case actionSweep:
		sm, err := physics.RunSweepMap(plan.VolumeML, plan.Condition, true, plan.Axis, DefaultSweepFreqs(), DefaultSweepAmps())
		if err != nil {
			return "", "", groundedCheckMeta{}, err
		}
		visual = render.Sweep(sm, useColor)
		metricsJSON, err = BuildSweepMetricsJSON(sm)
		return visual, metricsJSON, metaFromSweep(sm), err

	default:
		figOpts := render.FigureOptions{
			View:     render.DefaultView(),
			Cursor:   -1,
			ColW:     24,
			ColH:     11,
			UseColor: useColor,
		}
		if plan.Lens == "" {
			plan.Lens = string(render.LensAblation)
		}
		return executeFigLensWithMeta(plan, figOpts)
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
	return FormatRAGContextBudget(chunks, GroundedRAGRunes)
}

// FormatEncyclopediaPrompt builds the card-grounded user prompt for openoppai_encyclopedia queries.
func FormatEncyclopediaPrompt(query string, chunks []Chunk) string {
	return fmt.Sprintf("質問: %s\n知識:\n%s", query, FormatRAGContextBudget(chunks, EncyclopediaRAGRunes))
}

// FormatAskExplainPrompt builds the user prompt for yure ask grounded explanations.
func FormatAskExplainPrompt(query, metricsJSON string, chunks []Chunk) string {
	if metricsJSON == "" {
		return FormatEncyclopediaPrompt(query, chunks)
	}
	return fmt.Sprintf("質問: %s\nMETRICS: %s\n知識:\n%s", query, metricsJSON, FormatRAGContextBudget(chunks, GroundedRAGRunes))
}

func (c *Client) writeOfflineAnswer(out *strings.Builder, metricsJSON string, meta groundedCheckMeta, chunks []Chunk, lang string) {
	en := isEnglishLang(lang)
	if metricsJSON != "" {
		out.WriteString(formatDeterministicSummary(meta, lang) + "\n\n")
	}
	out.WriteString("─── LOCAL RAG CONTEXT (llama-server offline at " + config.SanitizeURL(c.BaseURL) + ") ──────────\n")
	switch {
	case len(chunks) == 0:
		out.WriteString("• (no matching knowledge chunks)\n")
	case en:
		out.WriteString(formatEnglishKnowledgeSummary(chunks) + "\n")
	default:
		for _, ch := range chunks {
			fmt.Fprintf(out, "• %s\n", ch.Title)
			if metricsJSON == "" {
				writeChunkExcerpt(out, ch, 4)
			}
		}
	}
	if en {
		out.WriteString("\nTo connect a local model (e.g. edama-yure), start it in another terminal:\n")
	} else {
		out.WriteString("\nローカル国産モデル（edama-yure 等）を繋ぐには別ターミナルで次を起動してください:\n")
	}
	out.WriteString("  llama-server -m /path/to/edama-yure-m20-v2.gguf --port 8080\n")
}

func (c *Client) formatAnswer(ctx context.Context, query, visual, metricsJSON string, meta groundedCheckMeta, chunks []Chunk, online bool, lang string) string {
	var out strings.Builder
	if visual != "" {
		out.WriteString(visual + "\n")
	}
	if metricsJSON != "" {
		out.WriteString("─── GROUNDED METRICS ───────────────────────────────────────────────────────\n")
		out.WriteString(metricsJSON + "\n\n")
	}
	if !online {
		c.writeOfflineAnswer(&out, metricsJSON, meta, chunks, lang)
		return out.String()
	}

	en := isEnglishLang(lang)
	sysPrompt := AskExplainSystemPrompt
	userPrompt := FormatAskExplainPrompt(query, metricsJSON, chunks)
	opts := completeOpts{temperature: 0.3, maxTokens: 220, minP: 0.06, dryMultiplier: 0.8}
	if metricsJSON == "" {
		sysPrompt = EncyclopediaSystemPrompt
		opts = completeOpts{temperature: encyclopediaTemp, maxTokens: encyclopediaMaxTokens, minP: 0.06, dryMultiplier: 0.8}
		if en {
			sysPrompt = EncyclopediaSystemPromptEN
			userPrompt = fmt.Sprintf("Question: %s\nKnowledge:\n%s", query, FormatRAGContextBudget(chunks, EncyclopediaRAGRunes))
		}
	} else if en {
		sysPrompt = AskExplainSystemPromptEN
		userPrompt = fmt.Sprintf("Question: %s\nMETRICS: %s\nKnowledge:\n%s", query, metricsJSON, FormatRAGContextBudget(chunks, GroundedRAGRunes))
	}

	ans, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: sysPrompt},
		{Role: roleUser, Content: userPrompt},
	}, opts)
	if err != nil {
		if metricsJSON != "" {
			out.WriteString("─── yure AI (grounded fallback: LLM error) ─────────────────────────────────\n")
			out.WriteString(formatDeterministicSummary(meta, lang) + "\n")
			return out.String()
		}
		fmt.Fprintf(&out, "[LLM error: %v]\n", err)
		return out.String()
	}
	writeOnlineAnswer(&out, ans, metricsJSON, meta, chunks, lang)
	return out.String()
}

func writeOnlineAnswer(out *strings.Builder, ans, metricsJSON string, meta groundedCheckMeta, chunks []Chunk, lang string) {
	en := isEnglishLang(lang)
	if metricsJSON == "" {
		if reason, ok := checkGenerationCollapse(ans); !ok {
			fmt.Fprintf(out, "─── yure AI (offline fallback: %s) ─────────────────────────────────────────\n", reason)
			out.WriteString(formatOfflineKnowledgeWithLang(chunks, lang) + "\n")
			return
		}
		if en && isMostlyJapanese(ans) {
			out.WriteString("─── yure AI (English knowledge summary: local micro-model is JP-tuned) ─────\n")
			out.WriteString(formatEnglishKnowledgeSummary(chunks) + "\n")
			return
		}
		out.WriteString("─── yure AI (local llama-server) ───────────────────────────────────────────\n")
		out.WriteString(ans + "\n")
		return
	}
	if en && isMostlyJapanese(ans) {
		out.WriteString("─── yure AI (grounded fallback: language mismatch) ─────────────────────────\n")
		out.WriteString(formatDeterministicSummary(meta, lang) + "\n")
		return
	}
	if reason, ok := validateGroundedAnswer(ans, meta); !ok {
		fmt.Fprintf(out, "─── yure AI (grounded fallback: %s) ────────────────────────────────────────\n", reason)
		out.WriteString(formatDeterministicSummary(meta, lang) + "\n")
		return
	}
	out.WriteString("─── yure AI (local llama-server) ───────────────────────────────────────────\n")
	out.WriteString(formatVerifiedHeaderLine(meta, lang) + "\n")
	out.WriteString(ans + "\n")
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
