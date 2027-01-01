package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

const (
	// IntentControl applies TUI control changes without running explanation generation.
	IntentControl = "control"
	// IntentExplain explains the current lab state without changing TUI controls.
	IntentExplain = "explain"
	// IntentBoth applies TUI control changes and then explains the updated state.
	IntentBoth = "both"

	// LabViewProfile selects the side cross-section profile (Z-Y).
	LabViewProfile = "profile"
	// LabViewMesh selects the front 19-point surface lattice (X-Y).
	LabViewMesh = "mesh"
	// LabViewOrbitFront selects the N3 front orbit view (X-Y).
	LabViewOrbitFront = "orbit_front"
	// LabViewOrbitSide selects the N3 side orbit view (Z-Y).
	LabViewOrbitSide = "orbit_side"
	// LabViewPhase selects the N3 phase portrait (Y-Vy).
	LabViewPhase = "phase"

	// LabStrapOn selects the original one-sided smooth-hinge straps.
	LabStrapOn = "on"
	// LabStrapLinear replaces the straps with two-way linear springs.
	LabStrapLinear = "linear"
	// LabStrapOff disables all 12 straps.
	LabStrapOff = "off"

	// LabSeekPlay resumes playback.
	LabSeekPlay = "play"
	// LabSeekPause pauses playback at the current frame.
	LabSeekPause = "pause"
	// LabSeekMax pauses at the simulated N3.y maximum (top dead center).
	LabSeekMax = "max"
	// LabSeekMin pauses at the simulated N3.y minimum (bottom dead center).
	LabSeekMin = "min"

	// LabLensAblation selects the FEM vs NatuPy vs Linear Twin lens.
	LabLensAblation = "ablation"
	// LabLensGarment selects the NONE vs BRA vs SPORTS comparison lens.
	LabLensGarment = "garment"
	// LabLensFPS selects the Native vs 60 fps vs 30 fps comparison lens.
	LabLensFPS = "fps"
	// LabLensPhysBone selects the NatuPy vs PhysBone (amp vs phase) comparison lens.
	LabLensPhysBone = "physbone"

	labCmdMaxTokens     = 160
	labExplainMaxTokens = 200
	offlineRAGMaxLines  = 3
)

// LabCommandGrammar is a compact single-line JSON GBNF grammar for yure lab commands.
// Zero (volume_ml) and empty strings denote unchanged fields.
const LabCommandGrammar = `
root ::= lead "{\"intent\":" intent ",\"volume_ml\":" volume ",\"condition\":" cond ",\"motion\":" motion ",\"view\":" view ",\"strap\":" strap ",\"seek\":" seek "}"
lead ::= ("\n" "\n"?)?
intent ::= "\"control\"" | "\"explain\"" | "\"both\""
volume ::= "0" | "100" | "200" | "300" | "400" | "534.21" | "635.07" | "743.54" | "859.93" | "984.55"
cond ::= "\"\"" | "\"none\"" | "\"bra\"" | "\"bikini\"" | "\"sports\""
motion ::= "\"\"" | "\"run_fitted\"" | "\"run_unseen\"" | "\"dance\"" | "\"sine_y\""
view ::= "\"\"" | "\"profile\"" | "\"mesh\"" | "\"orbit_front\"" | "\"orbit_side\"" | "\"phase\""
strap ::= "\"\"" | "\"on\"" | "\"linear\"" | "\"off\""
seek ::= "\"\"" | "\"play\"" | "\"pause\"" | "\"max\"" | "\"min\""
`

// LabCommandSystemPrompt is the system prompt used for yure lab command parsing.
const LabCommandSystemPrompt = "yure lab の操作コマンド変換器として文法に従う1行JSONのみ出力してください。" +
	"変更しない項目は volume_ml=0、文字列は \"\" にします。" +
	"intent: 操作のみは control、質問・解説のみは explain、両方含むなら both。" +
	"離散体積: 100,200,300,400,534.21,635.07,743.54,859.93,984.55（743/744->743.54, 860->859.93, 985->984.55）。" +
	"condition: none|bra|bikini|sports。motion: run_fitted|run_unseen|dance|sine_y。" +
	"view: profile|mesh|orbit_front|orbit_side|phase。strap: on|linear|off。seek: play|pause|max|min。"

// LabExplainSystemPrompt is the system prompt used for grounded yure lab explanations.
const LabExplainSystemPrompt = "あなたは yure lab の OpenOPPAI 生き字引です。" +
	"STATE の実測値と EVIDENCE (FEM/MODEL/DOUBTFUL/INTERPOLATED) に忠実に、日本語で3〜4文で簡潔に解説してください。" +
	"FEM結果と人体実測は混同しないでください。"

// LabExplainSystemPromptEN is the English system prompt used for grounded yure lab explanations.
const LabExplainSystemPromptEN = "You are the yure lab physics & OpenOPPAI guide. " +
	"Answer concisely in 3-4 English sentences grounded strictly in STATE metrics and EVIDENCE (FEM/MODEL/DOUBTFUL/INTERPOLATED). " +
	"Never confuse FEM results with direct human measurements."

// EncyclopediaSystemPromptEN is the English system prompt used for card-grounded encyclopedia answers.
const EncyclopediaSystemPromptEN = "You are the yure soft-tissue physics & ecosystem reference. " +
	"Rely strictly on the provided knowledge cards; never invent facts, numbers, or links. " +
	"Preserve exact names, @handles, repo names, and caveats (vs FEM only, not compared with human data). " +
	"Answer concisely in English."

// LabCommand is the official target schema for direct yure lab TUI control and explanation routing.
type LabCommand struct {
	Intent    string  `json:"intent"`         // "control" | "explain" | "both"
	VolumeML  float64 `json:"volume_ml"`      // 0 (unchanged) or one of the 9 discrete volumes
	Condition string  `json:"condition"`      // "" (unchanged) | "none" | "bra" | "bikini" | "sports"
	Motion    string  `json:"motion"`         // "" (unchanged) | "run_fitted" | "run_unseen" | "dance" | "sine_y"
	View      string  `json:"view"`           // "" (unchanged) | "profile" | "mesh" | "orbit_front" | "orbit_side" | "phase"
	Strap     string  `json:"strap"`          // "" (unchanged) | "on" | "linear" | "off"
	Seek      string  `json:"seek"`           // "" (unchanged) | "play" | "pause" | "max" | "min"
	Lens      string  `json:"lens,omitempty"` // "" (unchanged) | "ablation" | "garment" | "fps" | "physbone"
}

// HasControl reports whether the command changes at least one lab parameter or playback state.
func (c LabCommand) HasControl() bool {
	return c.VolumeML != 0 ||
		c.Condition != "" ||
		c.Motion != "" ||
		c.View != "" ||
		c.Strap != "" ||
		c.Seek != "" ||
		c.Lens != ""
}

// NeedsExplain reports whether the command requests an AI/RAG explanation panel update.
func (c LabCommand) NeedsExplain() bool {
	return c.Intent == IntentExplain || c.Intent == IntentBoth
}

func validateOptionalEnum(field, val string, allowed ...string) error {
	if val == "" || slices.Contains(allowed, val) {
		return nil
	}
	return fmt.Errorf("invalid %s %q", field, val)
}

// Validate checks that every field of LabCommand matches its allowed schema values.
func (c LabCommand) Validate() error {
	switch c.Intent {
	case IntentControl, IntentExplain, IntentBoth:
	default:
		return fmt.Errorf("invalid intent %q", c.Intent)
	}
	if c.VolumeML != 0 {
		if _, err := physics.ValidateVolume(c.VolumeML); err != nil {
			return err
		}
	}
	if err := validateOptionalEnum(
		keyCondition,
		c.Condition,
		physics.CondNone,
		physics.CondBra,
		physics.CondBikini,
		physics.CondSports,
	); err != nil {
		return err
	}
	if c.Motion != "" {
		if _, err := physics.ValidateMotionPreset(c.Motion); err != nil {
			return err
		}
	}
	if err := validateOptionalEnum(
		"view",
		c.View,
		LabViewProfile,
		LabViewMesh,
		LabViewOrbitFront,
		LabViewOrbitSide,
		LabViewPhase,
	); err != nil {
		return err
	}
	if err := validateOptionalEnum("strap", c.Strap, LabStrapOn, LabStrapLinear, LabStrapOff); err != nil {
		return err
	}
	if err := validateOptionalEnum("seek", c.Seek, LabSeekPlay, LabSeekPause, LabSeekMax, LabSeekMin); err != nil {
		return err
	}
	if err := validateOptionalEnum("lens", c.Lens, LabLensAblation, LabLensGarment, LabLensFPS, LabLensPhysBone); err != nil {
		return err
	}
	return nil
}

// LabCommandResult reports the resolved LabCommand and whether it came from the local LLM.
type LabCommandResult struct {
	Command        LabCommand
	FromLLM        bool
	FallbackReason string
}

// LabSnapshot captures the live measured state of yure lab for grounded AI/RAG explanations.
type LabSnapshot struct {
	VolumeML       float64
	Condition      string
	Motion         string
	View           string
	Lens           string
	Parts          physics.PartsConfig
	Evidence       physics.EvidenceLevel
	Interpolated   bool
	InterpLoML     float64
	InterpHiML     float64
	FEMQuality     string
	ValidationRole string
	N3MaxYMM       float64
	N3MinYMM       float64
	AI             float64
	LinearMaxYMM   float64
	LinearMinYMM   float64
	LinearAI       float64
	RMSEMM         float64
	HasFEM         bool
	LinearRMSEMM   float64
	FEMPtPMM       float64
	ModelPtPMM     float64
	DeltaPtPPct    float64
	LensSummary    string
	TopStraps      []string
	FrameIndex     int
	TotalFrames    int
	TimeSec        float64
	CurrentN3YMM   float64
	Playing        bool
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// CompactJSON encodes the snapshot as compact JSON suitable for small local LLM prompts.
func (s LabSnapshot) CompactJSON() string {
	isDefaultAblation := s.Lens == "" || s.Lens == LabLensAblation
	m := map[string]any{
		keyVolumeML:  s.VolumeML,
		keyCondition: s.Condition,
		keyMotion:    s.Motion,
		"view":       s.View,
		"parts": map[string]any{
			"strap":   s.Parts.Strap.String(),
			"quad":    s.Parts.Quad,
			"vel":     s.Parts.Velocity,
			"force":   s.Parts.Force,
			"history": s.Parts.History,
		},
		keyEvidence:       s.Evidence,
		"n3_y_mm":         [2]float64{round2(s.N3MaxYMM), round2(s.N3MinYMM)},
		"ai":              round3(s.AI),
		"t_sec":           round3(s.TimeSec),
		"current_n3_y_mm": round2(s.CurrentN3YMM),
	}
	if !isDefaultAblation || s.DeltaPtPPct != 0 {
		lens := s.Lens
		if lens == "" {
			lens = LabLensAblation
		}
		m["lens"] = lens
		if s.LensSummary != "" {
			m["lens_summary"] = s.LensSummary
		}
	}
	if s.FEMQuality != "" {
		m[keyFEMQuality] = s.FEMQuality
	}
	if s.Interpolated {
		lo, hi := s.InterpLoML, s.InterpHiML
		if lo == 0 && hi == 0 {
			lo, hi, _ = physics.InterpolationBounds(s.VolumeML)
		}
		m[keyInterpLoML] = lo
		m[keyInterpHiML] = hi
	}
	if s.HasFEM {
		m["rmse_mm"] = round2(s.RMSEMM)
		m["linear_rmse_mm"] = round2(s.LinearRMSEMM)
	}
	if s.HasFEM && s.FEMPtPMM > 0 {
		m["fem_ptp_mm"] = round2(s.FEMPtPMM)
		m["model_ptp_mm"] = round2(s.ModelPtPMM)
		m["delta_ptp_pct"] = round2(s.DeltaPtPPct)
	}
	if len(s.TopStraps) > 0 {
		m["top_straps"] = s.TopStraps
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// LabExplainResult holds the text shown in the yure lab AI/RAG panel.
type LabExplainResult struct {
	Text           string
	FromLLM        bool
	FallbackReason string
	MatchedTitles  []string
}

var (
	conditionStripper = strings.NewReplacer(
		"ストラップなし", "",
		"ストラップ無し", "",
		"ストラップをなし", "",
		"no strap", "",
		"strap none", "",
		"evolved-bra", "",
		"evolved_bra", "",
		"evolved bra", "",
	)
	nonlinearStripper = strings.NewReplacer(
		"非線形", "",
		"non-linear", "",
		"nonlinear", "",
	)
)

func containsAny(s string, terms ...string) bool {
	for _, t := range terms {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}

func isASCIIIdentChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_'
}

func hasASCIIWord(s, word string) bool {
	offset := 0
	for {
		idx := strings.Index(s[offset:], word)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(word)
		leftOK := true
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(s[:start])
			leftOK = !isASCIIIdentChar(r)
		}
		rightOK := true
		if end < len(s) {
			r, _ := utf8.DecodeRuneInString(s[end:])
			rightOK = !isASCIIIdentChar(r)
		}
		if leftOK && rightOK {
			return true
		}
		offset = start + len(word)
	}
}

func hasAnyASCIIWord(s string, words ...string) bool {
	for _, w := range words {
		if hasASCIIWord(s, w) {
			return true
		}
	}
	return false
}

func parseLabCondition(q string) string {
	cq := conditionStripper.Replace(q)
	switch {
	case containsAny(cq, "ノーブラ", "ブラなし", "ブラ無し", "no bra", "no-bra"):
		return physics.CondNone
	case containsAny(cq, "スポ") || hasAnyASCIIWord(cq, "sport", "sports"):
		return physics.CondSports
	case containsAny(cq, "ビキニ") || hasASCIIWord(cq, "bikini"):
		return physics.CondBikini
	case containsAny(cq, "ブラ") || hasASCIIWord(cq, "bra"):
		return physics.CondBra
	case containsAny(cq, "なし", "無し") || hasASCIIWord(cq, "none"):
		return physics.CondNone
	default:
		return ""
	}
}

func parseLabMotion(q string) string {
	switch {
	case containsAny(q, "未学習") || hasAnyASCIIWord(q, "unseen", "run_unseen"):
		return string(physics.MotionRunUnseen)
	case containsAny(q, "ダンス") || hasASCIIWord(q, "dance"):
		return string(physics.MotionDance)
	case containsAny(q, "正弦", "サイン波") || hasAnyASCIIWord(q, "sine", "sine_y"):
		return string(physics.MotionSineY)
	case containsAny(q, "走行", "ランニング", "走る", "走って") || hasAnyASCIIWord(q, "run", "running", "run_fitted"):
		return string(physics.MotionRunFitted)
	default:
		return ""
	}
}

func parseOrbitView(q string, hasOrbit, hasSide, hasFront bool) string {
	switch {
	case containsAny(q, "側面軌道", "横軌道") || hasASCIIWord(q, "orbit_side") || (hasSide && hasOrbit):
		return LabViewOrbitSide
	case containsAny(q, "正面軌道") || hasASCIIWord(q, "orbit_front") || (hasFront && hasOrbit):
		return LabViewOrbitFront
	case hasOrbit:
		return LabViewOrbitFront
	default:
		return ""
	}
}

func parseLabView(q string) string {
	hasOrbit := containsAny(q, "軌道") || hasASCIIWord(q, "orbit")
	hasSide := containsAny(q, "側面", "断面", "横") || hasASCIIWord(q, "side")
	hasFront := containsAny(q, "正面", "メッシュ", "格子") || hasASCIIWord(q, "front")
	if orbit := parseOrbitView(q, hasOrbit, hasSide, hasFront); orbit != "" {
		return orbit
	}
	switch {
	case containsAny(q, "位相") || hasASCIIWord(q, "phase"):
		return LabViewPhase
	case hasFront || hasASCIIWord(q, "mesh"):
		return LabViewMesh
	case hasSide || hasASCIIWord(q, "profile"):
		return LabViewProfile
	default:
		return ""
	}
}

func parseLabStrap(q string) string {
	sq := nonlinearStripper.Replace(q)
	hasStrap := containsAny(q, "ストラップ")
	switch {
	case containsAny(sq, "線形", "バネ", "ばね") || hasASCIIWord(sq, "linear"):
		return LabStrapLinear
	case containsAny(q, "ストラップオフ", "ストラップなし", "ストラップ無し", "ストラップ外", "ストラップを外", "ストラップ切", "no strap", "no straps") ||
		(hasStrap && containsAny(q, "オフ", "なし", "無し", "切")) ||
		hasASCIIWord(q, "off"):
		return LabStrapOff
	case containsAny(q, "ストラップオン", "ストラップをオン", "元に戻", "通常", "strap on", "strap=on", "straps on") ||
		(hasStrap && containsAny(q, "オン")) ||
		hasASCIIWord(q, "full") ||
		q == LabStrapOn:
		return LabStrapOn
	default:
		return ""
	}
}

func parseLabSeek(q string) string {
	switch {
	case containsAny(q, "下死点", "一番下", "沈", "最下") || hasAnyASCIIWord(q, "min", "minimum"):
		return LabSeekMin
	case containsAny(q, "上死点", "一番上", "最高", "最上") || hasAnyASCIIWord(q, "max", "maximum"):
		return LabSeekMax
	case containsAny(q, "一時停止", "停止", "止め") || hasAnyASCIIWord(q, "pause", "stop"):
		return LabSeekPause
	case containsAny(q, "再生", "動かし", "動かして") || hasASCIIWord(q, "play"):
		return LabSeekPlay
	default:
		return ""
	}
}

func hasExplainCue(q string) bool {
	return containsAny(q, "なぜ", "理由", "違い", "教えて", "とは", "?", "？", "解説", "比較", "どうして", "説明") ||
		hasAnyASCIIWord(q, "why", "how", "what", "explain", "compare")
}

func isFEMJumpQuery(q string) bool {
	if containsAny(q, "fem比較", "fem照合", "femと比", "femあり", "femある", "正解データ", "正解シミュレーション") &&
		containsAny(q, "見たい", "見せて", "比較して", "比べて", "比べたい", "切替", "切り替", "にして", "出して", "表示") {
		return true
	}
	if containsAny(q, "compare with fem", "jump to fem", "show fem", "switch to fem", "go to fem") {
		return true
	}
	return containsAny(q, "fem comparison", "fem compare", "fem reference") &&
		hasAnyASCIIWord(q, "show", "switch", "jump", "compare", "go", "view")
}

func parseLabFEMJump(q string, cmd *LabCommand) (matched, forceBoth bool) {
	if !isFEMJumpQuery(q) {
		return false, false
	}
	cmd.Lens = LabLensAblation
	switch {
	case cmd.Motion == "":
		cmd.Motion = string(physics.MotionDance)
	case (cmd.Motion == string(physics.MotionRunFitted) || cmd.Motion == string(physics.MotionRunUnseen)) && cmd.VolumeML == 0:
		cmd.VolumeML = physics.ReferenceVolumeML
	}
	return true, hasExplainCue(q)
}

func parseLabLensGarmentOrPhysBone(q string, cmd *LabCommand) (matched, forceBoth bool) {
	if containsAny(q, "physbone", "springbone") &&
		containsAny(q, "硬さ", "硬く", "見せて", "比較", "レンズ", "切替", "にして", "再現", "compare", "show", "switch", "lens") {
		cmd.Lens = LabLensPhysBone
		cmd.Strap = ""
		return true, hasExplainCue(q) || containsAny(q, "硬さ", "見せて", "show")
	}
	if containsAny(q, "ブラあり", "着衣比較", "ブラ比較", "garment") ||
		(containsAny(q, "ブラ") && containsAny(q, "スポ") && containsAny(q, "並べ", "比較", "見せて", "一覧")) {
		cmd.Lens = LabLensGarment
		cmd.Condition = ""
		return true, hasExplainCue(q) || containsAny(q, "並べ", "見せて")
	}
	return false, false
}

func parseLabLensAndPreset(q string, cmd *LabCommand) (forceBoth bool) {
	if matched, both := parseLabFEMJump(q, cmd); matched {
		return both
	}
	if containsAny(q, "-39%", "39%", "-38.7%", "38.7%") &&
		containsAny(q, "スポ", "sport") &&
		containsAny(q, "見せて", "表示", "確認", "出し", "show") {
		cmd.Lens = LabLensAblation
		cmd.VolumeML = 400
		cmd.Condition = physics.CondSports
		cmd.Motion = string(physics.MotionRunUnseen)
		return true
	}
	if containsAny(q, "30fps", "60fps", "30 fps", "60 fps", "fps比較", "fpsレンズ", "fps lens", "fps compare", "fps comparison") &&
		containsAny(q, "比較", "見せて", "レンズ", "切替", "にして", "並べ", "縮小", "compare", "comparison", "show", "switch", "lens") {
		cmd.Lens = LabLensFPS
		return hasExplainCue(q) || containsAny(q, "縮小", "見せて", "show")
	}
	_, both := parseLabLensGarmentOrPhysBone(q, cmd)
	return both
}

// DetectQueryLens detects an optional Compare3 lens (fps|physbone|garment) implied by a natural-language query.
func DetectQueryLens(query string) string {
	q := strings.ToLower(norm.NFC.String(strings.TrimSpace(query)))
	var cmd LabCommand
	parseLabLensAndPreset(q, &cmd)
	switch cmd.Lens {
	case LabLensFPS, LabLensPhysBone, LabLensGarment:
		return cmd.Lens
	default:
		return ""
	}
}

// ParseLabCommandFallback extracts a valid LabCommand using deterministic JP/EN rules
// when llama-server is offline or returns invalid output.
func ParseLabCommandFallback(query string) LabCommand {
	q := strings.ToLower(norm.NFC.String(strings.TrimSpace(query)))
	if hasNoChangeNegation(q) {
		return LabCommand{Intent: IntentExplain}
	}
	var cmd LabCommand
	if vol, ok := extractVolumeML(q); ok {
		cmd.VolumeML = vol
	}
	cmd.Condition = parseLabCondition(q)
	cmd.Motion = parseLabMotion(q)
	cmd.View = parseLabView(q)
	cmd.Strap = parseLabStrap(q)
	cmd.Seek = parseLabSeek(q)
	forceBoth := parseLabLensAndPreset(q, &cmd)

	switch {
	case cmd.HasControl() && (forceBoth || hasExplainCue(q)):
		cmd.Intent = IntentBoth
	case cmd.HasControl():
		cmd.Intent = IntentControl
	default:
		cmd.Intent = IntentExplain
	}
	return cmd
}

// ResolveLabCommand resolves a natural-language lab command via llama-server + GBNF,
// falling back to ParseLabCommandFallback if offline or if validation fails.
func (c *Client) ResolveLabCommand(ctx context.Context, query string) LabCommandResult {
	if c == nil {
		return LabCommandResult{
			Command:        ParseLabCommandFallback(query),
			FallbackReason: "LLM client disabled",
		}
	}
	online, healthReason := c.healthStatus(ctx)
	if !online {
		return LabCommandResult{
			Command:        ParseLabCommandFallback(query),
			FallbackReason: healthReason,
		}
	}
	raw, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: LabCommandSystemPrompt},
		{Role: roleUser, Content: query},
	}, completeOpts{
		temperature: 0.1,
		maxTokens:   labCmdMaxTokens,
		grammar:     LabCommandGrammar,
	})
	if err != nil {
		return LabCommandResult{
			Command:        ParseLabCommandFallback(query),
			FallbackReason: fmt.Sprintf("command error: %v", err),
		}
	}
	var cmd LabCommand
	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		return LabCommandResult{
			Command:        ParseLabCommandFallback(query),
			FallbackReason: fmt.Sprintf("invalid command JSON: %v", err),
		}
	}
	if err := cmd.Validate(); err != nil {
		return LabCommandResult{
			Command:        ParseLabCommandFallback(query),
			FallbackReason: fmt.Sprintf("invalid command output: %v", err),
		}
	}
	if cmd.Intent != IntentExplain && !hasNoChangeNegation(query) {
		if vol, ok := extractSingleInterpolatedVolumeML(query); ok {
			cmd.VolumeML = vol
		}
	}
	if !hasNoChangeNegation(query) {
		enrichLabCommandLens(query, &cmd)
	}
	return LabCommandResult{Command: cmd, FromLLM: true}
}

func enrichLabCommandLens(query string, cmd *LabCommand) {
	if cmd.Lens != "" {
		return
	}
	q := strings.ToLower(norm.NFC.String(strings.TrimSpace(query)))
	var enriched LabCommand
	matched := parseLabLensAndPreset(q, &enriched)
	if !matched && enriched.Lens == "" {
		return
	}
	cmd.Lens = enriched.Lens
	if enriched.VolumeML != 0 {
		cmd.VolumeML = enriched.VolumeML
	}
	if enriched.Condition != "" {
		cmd.Condition = enriched.Condition
	} else if enriched.Lens == LabLensGarment {
		cmd.Condition = ""
	}
	if enriched.Motion != "" {
		cmd.Motion = enriched.Motion
	}
	if enriched.Lens == LabLensPhysBone {
		cmd.Strap = ""
	}
	if cmd.Intent == IntentExplain {
		cmd.Intent = IntentBoth
	}
}

func isEnglishLang(lang string) bool {
	return strings.EqualFold(strings.TrimSpace(lang), langEN)
}

func offlineExplainPrefix(snapshot LabSnapshot, lang string) (prefix, evLabel string) {
	isInterp := snapshot.Interpolated || snapshot.Evidence == physics.EvidenceInterpolated
	lo, hi := snapshot.InterpLoML, snapshot.InterpHiML
	if isInterp && lo == 0 && hi == 0 {
		lo, hi, _ = physics.InterpolationBounds(snapshot.VolumeML)
	}
	evLabel = string(snapshot.Evidence)
	if isInterp && snapshot.FEMQuality == "doubtful" {
		evLabel = "INTERP/DOUBT"
	}
	if isEnglishLang(lang) {
		if isInterp {
			return fmt.Sprintf("Interpolated estimate (%s–%s mL, not FEM-verified): ", physics.FormatVolume(lo), physics.FormatVolume(hi)), evLabel
		}
		return "Model estimate: ", evLabel
	}
	if isInterp {
		return "補間推定: ", evLabel
	}
	return "実測: ", evLabel
}

func formatOfflineSummary(snapshot LabSnapshot, en bool) string {
	lang := langJA
	if en {
		lang = langEN
	}
	isInterp := snapshot.Interpolated || snapshot.Evidence == physics.EvidenceInterpolated
	prefix, evLabel := offlineExplainPrefix(snapshot, lang)
	summary := fmt.Sprintf(
		"%s%smL/%s/%s [%s]",
		prefix,
		physics.FormatVolume(snapshot.VolumeML),
		snapshot.Condition,
		snapshot.Motion,
		evLabel,
	)
	if !en && isInterp {
		lo, hi := snapshot.InterpLoML, snapshot.InterpHiML
		if lo == 0 && hi == 0 {
			lo, hi, _ = physics.InterpolationBounds(snapshot.VolumeML)
		}
		summary += fmt.Sprintf(" (%s–%s mL・FEM未検証)", physics.FormatVolume(lo), physics.FormatVolume(hi))
	}
	summary += fmt.Sprintf(
		" strap=%s N3y=%+.1f/%+.1fmm AI=%+.3f",
		snapshot.Parts.Strap.String(),
		snapshot.N3MaxYMM,
		snapshot.N3MinYMM,
		snapshot.AI,
	)
	if snapshot.HasFEM {
		summary += fmt.Sprintf(" RMSE=%.2fmm", snapshot.RMSEMM)
	}
	if snapshot.HasFEM && snapshot.FEMPtPMM > 0 {
		summary += fmt.Sprintf(" vsFEM=%+.1f%%", snapshot.DeltaPtPPct)
	}
	summary += fmt.Sprintf(" (t=%.3fs, y=%+.1fmm)", snapshot.TimeSec, snapshot.CurrentN3YMM)
	if len(snapshot.TopStraps) > 0 {
		summary += " straps=" + strings.Join(snapshot.TopStraps, ",")
	}
	if snapshot.LensSummary != "" {
		summary += "\n" + snapshot.LensSummary
	}
	return summary
}

func formatOfflineExplainWithLang(snapshot LabSnapshot, chunks []Chunk, lang string) string {
	en := isEnglishLang(lang)
	var out strings.Builder
	out.WriteString(formatOfflineSummary(snapshot, en))
	if len(chunks) == 0 {
		if en {
			out.WriteString("\nNo matching RAG card.")
		} else {
			out.WriteString("\n知識: 該当する RAG セクションなし（別表現で質問できます）")
		}
		return out.String()
	}

	ch := chunks[0]
	fmt.Fprintf(&out, "\n[%s]", ch.Title)
	count := 0
	for line := range strings.SplitSeq(ch.Body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == ch.Title {
			continue
		}
		trimmed = strings.TrimPrefix(trimmed, "- ")
		trimmed = strings.TrimPrefix(trimmed, "> ")
		out.WriteString("\n" + trimmed)
		count++
		if count >= offlineRAGMaxLines {
			break
		}
	}
	return out.String()
}

// IsKnowledgeQuery reports whether a query asks about OpenOPPAI projects, papers, or general concepts
// rather than the live frame metrics on screen.
func IsKnowledgeQuery(query string) bool {
	q := strings.ToLower(norm.NFC.String(query))
	if containsAny(q, "この画面", "現在", "今の", "このフレーム", "なぜ止ま", "沈まない", "バネと比較") {
		return false
	}
	return containsAny(q,
		"naturust", "form-softbody", "softbody", "openoppai", "symplect3d", "comfyui",
		"evolved bra", "evolved-bra", "evolved_bra", "tawawa", "scurr", "zhou",
		"nedo", "mengyizhang", "nyxyujin", "gmstudent", "yu_muimi", "hspeeddigital",
		"tuzuminami", "皆実", "honsunrise", "wasm", "webassembly", "yuyexili",
		"pyrin3", "rtx 5080", "5080", "cuda", "haribote", "plotphysics", "vrchat",
		"nexrush", "natupy-motion", "kumi0708", "three.js", "towa_aidev", "スカート",
		"gf_t97", "腰布", "momophys", "myriad_games", "お尻", "太もも",
		"physbone", "clip_out", "springbone", "mechamacha", "silk motion",
		"paipiange", "襟元", "映像追跡", "bpm", "168", "2.8hz", "30fps", "60fps",
		"弱点", "38.7", "休止", "条件未公開", "未検証", "関連実装",
		"論文", "エコシステム", "ライセンス",
		"関連", "oss", "プロジェクト", "とは", "違い", "特徴", "使い分け", "まとめ",
	)
}

func formatOfflineKnowledgeWithLang(chunks []Chunk, lang string) string {
	if len(chunks) == 0 {
		if isEnglishLang(lang) {
			return "No matching RAG card."
		}
		return "知識: 該当する RAG セクションなし（別表現で質問できます）"
	}
	var out strings.Builder
	for i, ch := range chunks {
		if i > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(&out, "[%s]", ch.Title)
		count := 0
		for line := range strings.SplitSeq(ch.Body, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || trimmed == ch.Title {
				continue
			}
			trimmed = strings.TrimPrefix(trimmed, "- ")
			trimmed = strings.TrimPrefix(trimmed, "> ")
			out.WriteString("\n" + trimmed)
			count++
			if count >= offlineRAGMaxLines {
				break
			}
		}
	}
	return out.String()
}

// ExplainKnowledge answers pure OpenOPPAI encyclopedia questions using only RAG chunks in Japanese.
func (c *Client) ExplainKnowledge(ctx context.Context, query string) LabExplainResult {
	return c.ExplainKnowledgeWithLang(ctx, query, langJA)
}

// ExplainKnowledgeWithLang answers pure OpenOPPAI encyclopedia questions using only RAG chunks
// localized to lang ("ja" or "en").
func (c *Client) ExplainKnowledgeWithLang(ctx context.Context, query, lang string) LabExplainResult {
	chunks := RetrieveTopK(query, EncyclopediaTopK(query))
	titles := make([]string, len(chunks))
	for i, ch := range chunks {
		titles[i] = ch.Title
	}
	if c == nil {
		return LabExplainResult{
			Text:           formatOfflineKnowledgeWithLang(chunks, lang),
			FallbackReason: "LLM client disabled",
			MatchedTitles:  titles,
		}
	}
	online, healthReason := c.healthStatus(ctx)
	if !online {
		return LabExplainResult{
			Text:           formatOfflineKnowledgeWithLang(chunks, lang),
			FallbackReason: healthReason,
			MatchedTitles:  titles,
		}
	}

	sysPrompt := EncyclopediaSystemPrompt
	userPrompt := FormatEncyclopediaPrompt(query, chunks)
	if isEnglishLang(lang) {
		sysPrompt = EncyclopediaSystemPromptEN
		userPrompt = fmt.Sprintf("Question: %s\nKnowledge:\n%s", query, FormatRAGContextBudget(chunks, EncyclopediaRAGRunes))
	}
	ans, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: sysPrompt},
		{Role: roleUser, Content: userPrompt},
	}, completeOpts{
		temperature:   encyclopediaTemp,
		maxTokens:     encyclopediaMaxTokens,
		minP:          0.06,
		dryMultiplier: 0.8,
	})
	if err != nil {
		return LabExplainResult{
			Text:           formatOfflineKnowledgeWithLang(chunks, lang),
			FallbackReason: fmt.Sprintf("explain error: %v", err),
			MatchedTitles:  titles,
		}
	}
	return LabExplainResult{
		Text:          ans,
		FromLLM:       true,
		MatchedTitles: titles,
	}
}

// FormatLabExplainPrompt builds the user prompt for grounded yure lab explanations.
func FormatLabExplainPrompt(query string, snapshot LabSnapshot, chunks []Chunk) string {
	return fmt.Sprintf("質問: %s\nSTATE: %s\n知識:\n%s", query, snapshot.CompactJSON(), FormatRAGContext(chunks))
}

// ExplainLabState generates a concise grounded Japanese explanation using the live lab snapshot
// and embedded OpenOPPAI RAG chunks, or returns a RAG + live metrics summary when offline.
func (c *Client) ExplainLabState(ctx context.Context, query string, snapshot LabSnapshot) LabExplainResult {
	return c.ExplainLabStateWithLang(ctx, query, snapshot, langJA)
}

// ExplainLabStateWithLang generates a concise grounded explanation localized to lang ("ja" or "en")
// using the live lab snapshot and embedded OpenOPPAI RAG chunks.
func (c *Client) ExplainLabStateWithLang(ctx context.Context, query string, snapshot LabSnapshot, lang string) LabExplainResult {
	chunks := RetrieveTopK(query, 2)
	titles := make([]string, len(chunks))
	for i, ch := range chunks {
		titles[i] = ch.Title
	}

	if c == nil {
		return LabExplainResult{
			Text:           formatOfflineExplainWithLang(snapshot, chunks, lang),
			FallbackReason: "LLM client disabled",
			MatchedTitles:  titles,
		}
	}
	online, healthReason := c.healthStatus(ctx)
	if !online {
		return LabExplainResult{
			Text:           formatOfflineExplainWithLang(snapshot, chunks, lang),
			FallbackReason: healthReason,
			MatchedTitles:  titles,
		}
	}

	sysPrompt := LabExplainSystemPrompt
	userPrompt := FormatLabExplainPrompt(query, snapshot, chunks)
	if isEnglishLang(lang) {
		sysPrompt = LabExplainSystemPromptEN
		userPrompt = fmt.Sprintf("Question: %s\nSTATE: %s\nKnowledge:\n%s", query, snapshot.CompactJSON(), FormatRAGContext(chunks))
	}
	ans, err := c.complete(ctx, []chatMsg{
		{Role: roleSystem, Content: sysPrompt},
		{Role: roleUser, Content: userPrompt},
	}, completeOpts{
		temperature:   0.15,
		maxTokens:     labExplainMaxTokens,
		minP:          0.06,
		dryMultiplier: 0.8,
	})
	if err != nil {
		return LabExplainResult{
			Text:           formatOfflineExplainWithLang(snapshot, chunks, lang),
			FallbackReason: fmt.Sprintf("explain error: %v", err),
			MatchedTitles:  titles,
		}
	}
	return LabExplainResult{
		Text:          ans,
		FromLLM:       true,
		MatchedTitles: titles,
	}
}
