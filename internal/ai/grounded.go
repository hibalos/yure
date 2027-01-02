package ai

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

const (
	labelInterpDoubt = "INTERP/DOUBT"
	topicEvolvedBra  = "evolved-bra"
	caveatJA         = "なお、本結果は FEM シミュレーションに基づく縮約モデル推定であり、人体での直接実測ではありません。"
	caveatEN         = "Note: This is a reduced-order model estimate calibrated against FEM simulations, not a direct human measurement."
)

type multiVolCase struct {
	VolumeML     float64 `json:"volume_ml"`
	Condition    string  `json:"condition"`
	Motion       string  `json:"motion,omitempty"`
	Axis         string  `json:"axis,omitempty"`
	Evidence     string  `json:"evidence"`
	Doubtful     bool    `json:"doubtful,omitempty"`
	Interpolated bool    `json:"interpolated,omitempty"`
	InterpLoML   float64 `json:"interp_lo_ml,omitempty"`
	InterpHiML   float64 `json:"interp_hi_ml,omitempty"`
	N3MaxYMM     float64 `json:"n3_max_y_mm"`
	N3MinYMM     float64 `json:"n3_min_y_mm"`
	N3PtPMM      float64 `json:"n3_ptp_mm"`
	AI           float64 `json:"ai"`
	LinearMaxYMM float64 `json:"linear_max_y_mm,omitempty"`
	LinearMinYMM float64 `json:"linear_min_y_mm,omitempty"`
	LinearPtPMM  float64 `json:"linear_ptp_mm,omitempty"`
	LinearAI     float64 `json:"linear_ai,omitempty"`
	HasFEM       bool    `json:"has_fem,omitempty"`
	RMSEMM       float64 `json:"rmse_mm,omitempty"`
	LinearRMSEMM float64 `json:"linear_rmse_mm,omitempty"`
	FEMPtPMM     float64 `json:"fem_ptp_mm,omitempty"`
	DeltaPtPPct  float64 `json:"delta_ptp_pct,omitempty"`
	DeltaRefPct  float64 `json:"delta_vs_ref_pct,omitempty"`
}

type groundedCheckMeta struct {
	Mode          string
	VolumeML      float64
	Condition     string // empty for garment lens comparing all 3 conditions
	Motion        string
	Axis          string
	Evidence      physics.EvidenceLevel
	Doubtful      bool
	Interpolated  bool
	InterpLoML    float64
	InterpHiML    float64
	N3MaxYMM      float64
	N3MinYMM      float64
	N3PtPMM       float64
	AI            float64
	LinearMaxYMM  float64
	LinearMinYMM  float64
	LinearPtPMM   float64
	LinearAI      float64
	HasFEM        bool
	RMSEMM        float64
	LinearRMSEMM  float64
	FEMPtPMM      float64
	DeltaPtPPct   float64
	TopStraps     []string
	StrapMode     string
	TimeSec       float64
	CurrentN3YMM  float64
	HasTime       bool
	FoldFreqHz    float64
	FoldAmpMS2    float64
	FoldMeanGap   float64
	SweepLowAmp   float64
	SweepLowHz    float64
	SweepLowGain  float64
	SweepHighAmp  float64
	SweepHighHz   float64
	SweepHighGain float64
	SweepAIs      []float64
	LensSummary   string
	Garment       *physics.GarmentComparisonResult
	FPS           *physics.FPSComparisonResult
	PhysBone      *physics.PhysBoneComparisonResult
	CompareItems  []multiVolCase
}

func (m groundedCheckMeta) isInterp() bool {
	return m.Interpolated || m.Evidence == physics.EvidenceInterpolated
}

func (m groundedCheckMeta) isDoubt() bool {
	return m.Doubtful || m.Evidence == physics.EvidenceDoubtful || m.Evidence == physics.EvidenceDoubtfulModel
}

func (m groundedCheckMeta) interpBounds() (lo, hi float64) {
	if m.InterpLoML > 0 || m.InterpHiML > 0 {
		return m.InterpLoML, m.InterpHiML
	}
	lo, hi, _ = physics.InterpolationBounds(m.VolumeML)
	return lo, hi
}

func (m groundedCheckMeta) evidenceLabel() string {
	if m.isInterp() {
		if m.isDoubt() {
			return labelInterpDoubt
		}
		return string(physics.EvidenceInterpolated)
	}
	if m.Evidence != "" {
		return string(m.Evidence)
	}
	return string(physics.EvidenceModel)
}

func metaFromTraceBase(mode string, act *physics.Trace) groundedCheckMeta {
	if act == nil {
		return groundedCheckMeta{Mode: mode, Evidence: physics.EvidenceModel}
	}
	aMax, aMin, aPtP := act.TipRangeMM()
	aRMSE, hasFEM := act.RMSE19MM()
	_, _, fPtP, hasFEMRange := act.FEMTipRangeMM()
	topS, _ := act.TopActiveStraps(3)
	straps := make([]string, len(topS))
	for i, idx := range topS {
		straps[i] = fmt.Sprintf("S%02d", idx+1)
	}
	ev := act.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	meta := groundedCheckMeta{
		Mode:         mode,
		VolumeML:     act.VolumeML,
		Condition:    act.Condition,
		Motion:       string(act.Motion),
		Evidence:     ev,
		Doubtful:     act.IsDoubtful(),
		Interpolated: act.Interpolated,
		InterpLoML:   act.InterpLoML,
		InterpHiML:   act.InterpHiML,
		N3MaxYMM:     aMax,
		N3MinYMM:     aMin,
		N3PtPMM:      aPtP,
		AI:           physics.AsymmetryIndex(aMax, aMin),
		HasFEM:       hasFEM,
		RMSEMM:       aRMSE,
		TopStraps:    straps,
		StrapMode:    act.Parts.Strap.String(),
	}
	if hasFEMRange && fPtP > 1e-9 {
		meta.FEMPtPMM = fPtP
		meta.DeltaPtPPct = (aPtP - fPtP) / fPtP * 100.0
	}
	return meta
}

func metaFromFig(act, tw *physics.Trace) groundedCheckMeta {
	meta := metaFromTraceBase(actionFig, act)
	if tw != nil {
		tMax, tMin, tPtP := tw.TipRangeMM()
		tRMSE, _ := tw.RMSE19MM()
		meta.LinearMaxYMM = tMax
		meta.LinearMinYMM = tMin
		meta.LinearPtPMM = tPtP
		meta.LinearAI = physics.AsymmetryIndex(tMax, tMin)
		meta.LinearRMSEMM = tRMSE
	}
	return meta
}

func metaFromGarment(res *physics.GarmentComparisonResult) groundedCheckMeta {
	meta := metaFromTraceBase("fig_garment", res.None)
	meta.Condition = ""
	meta.Garment = res
	if res.Sports != nil && res.Sports.IsDoubtful() {
		meta.Doubtful = true
	}
	return meta
}

func metaFromFPS(res *physics.FPSComparisonResult) groundedCheckMeta {
	meta := metaFromTraceBase("fig_fps", res.Native)
	meta.FPS = res
	return meta
}

func metaFromPhysBone(res *physics.PhysBoneComparisonResult) groundedCheckMeta {
	meta := metaFromTraceBase("fig_physbone", res.NatuPy)
	meta.PhysBone = res
	return meta
}

func metaFromFold(res *physics.FoldResult) groundedCheckMeta {
	ev := res.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	return groundedCheckMeta{
		Mode:         actionFold,
		VolumeML:     res.VolumeML,
		Condition:    res.Condition,
		Axis:         res.Axis,
		Evidence:     ev,
		Interpolated: res.Interpolated,
		InterpLoML:   res.InterpLoML,
		InterpHiML:   res.InterpHiML,
		N3MaxYMM:     res.MaxUpMM,
		N3MinYMM:     -res.MaxDownMM,
		N3PtPMM:      res.MaxUpMM + res.MaxDownMM,
		AI:           res.AI,
		LinearMaxYMM: res.LinearUpMM,
		LinearMinYMM: -res.LinearDown,
		LinearPtPMM:  res.LinearUpMM + res.LinearDown,
		LinearAI:     res.LinearAI,
		FoldFreqHz:   res.FreqHz,
		FoldAmpMS2:   res.AmpMS2,
		FoldMeanGap:  res.MeanGapMM,
	}
}

func metaFromSweep(sm *physics.SweepMap) groundedCheckMeta {
	ev := sm.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	meta := groundedCheckMeta{
		Mode:         actionSweep,
		VolumeML:     sm.VolumeML,
		Condition:    sm.Condition,
		Axis:         sm.Axis,
		Evidence:     ev,
		Interpolated: sm.Interpolated,
		InterpLoML:   sm.InterpLoML,
		InterpHiML:   sm.InterpHiML,
	}
	if len(sm.Amps) > 0 {
		low := sm.Grid[0][sm.RidgeIdx[0]]
		hiIdx := len(sm.Amps) - 1
		hi := sm.Grid[hiIdx][sm.RidgeIdx[hiIdx]]
		meta.SweepLowAmp = low.AmpMS2
		meta.SweepLowHz = low.FreqHz
		meta.SweepLowGain = low.Gain
		meta.SweepHighAmp = hi.AmpMS2
		meta.SweepHighHz = hi.FreqHz
		meta.SweepHighGain = hi.Gain
		ais := make([]float64, 0, len(sm.Amps))
		for i := range sm.Amps {
			ais = append(ais, sm.Grid[i][sm.RidgeIdx[i]].AI)
		}
		meta.SweepAIs = ais
	}
	return meta
}

func metaFromLabSnapshot(s LabSnapshot) groundedCheckMeta {
	ev := s.Evidence
	if ev == "" {
		ev = physics.EvidenceModel
	}
	isDoubt := s.FEMQuality == "doubtful" || ev == physics.EvidenceDoubtful || ev == physics.EvidenceDoubtfulModel
	meta := groundedCheckMeta{
		Mode:         "lab",
		VolumeML:     s.VolumeML,
		Condition:    s.Condition,
		Motion:       s.Motion,
		Evidence:     ev,
		Doubtful:     isDoubt,
		Interpolated: s.Interpolated || ev == physics.EvidenceInterpolated,
		InterpLoML:   s.InterpLoML,
		InterpHiML:   s.InterpHiML,
		N3MaxYMM:     s.N3MaxYMM,
		N3MinYMM:     s.N3MinYMM,
		N3PtPMM:      s.N3MaxYMM - s.N3MinYMM,
		AI:           s.AI,
		LinearMaxYMM: s.LinearMaxYMM,
		LinearMinYMM: s.LinearMinYMM,
		LinearPtPMM:  s.LinearMaxYMM - s.LinearMinYMM,
		LinearAI:     s.LinearAI,
		HasFEM:       s.HasFEM,
		RMSEMM:       s.RMSEMM,
		LinearRMSEMM: s.LinearRMSEMM,
		FEMPtPMM:     s.FEMPtPMM,
		DeltaPtPPct:  s.DeltaPtPPct,
		TopStraps:    s.TopStraps,
		StrapMode:    s.Parts.Strap.String(),
		TimeSec:      s.TimeSec,
		CurrentN3YMM: s.CurrentN3YMM,
		HasTime:      true,
		LensSummary:  s.LensSummary,
	}
	if s.Lens == LabLensGarment {
		meta.Condition = ""
	}
	return meta
}

var (
	signedVolNumRe = regexp.MustCompile(`(?:[-−])?\d+(?:\.\d+)?`)

	validCLISubcmds = map[string]struct{}{
		"fig": {}, "lab": {}, "fold": {}, "sweep": {}, "doctor": {},
		"ask": {}, "model": {}, "config": {}, "dataset": {}, "acp": {},
		"update": {}, "version": {},
	}
	validCLIFlags = map[string]struct{}{
		"adult": {}, "yes": {}, "no-splash": {}, "lang": {},
		"volume": {}, "condition": {}, "motion": {}, "view": {},
		"plane": {}, "lens": {}, keyAxis: {}, "freq": {}, "amp": {},
		"compare": {}, "axes": {}, "freqs": {}, "amps": {},
		"llm-url": {}, "model": {}, "no-auto-llm": {},
		"url": {}, "out": {}, "o": {}, "seed": {}, "check": {}, "help": {}, "h": {},
		"version": {}, "v": {},
	}

	evidenceAttrRe = regexp.MustCompile(
		"(?i)(?:根拠レベル|evidence\\s*level|evidence|根拠)\\s*(?:は|is|[:：=])\\s*(?:[`\\[\"'「『*]*\\s*)(doubtful\\s+fem\\s*\\+\\s*model|interp\\s*/\\s*doubt|interpolated|doubtful|fem|model)\\b",
	)
	condKeyValRe = regexp.MustCompile(
		"(?i)(?:condition|cond|条件)\\s*(?:は|is|[:：=])\\s*[`\"'「『*\\[]*(sports\\s*bra|sports|sport|no[-\\s]?bra|bra|bikini|none|スポーツブラ|スポブラ|ノーブラ|ブラなし|ブラ無し|ビキニ|ブラ|なし)",
	)
	condSlashVolRe = regexp.MustCompile(
		`(?i)\d+(?:\.\d+)?\s*(?:ml|cc)\s*(?:/|・|／|の|\s+)\s*(sports\s*bra|sports|sport|no[-\s]?bra|bra|bikini|none|スポーツブラ|スポブラ|ノーブラ|ブラなし|ブラ無し|ビキニ|ブラ)`,
	)
	condBeforeLabelRe = regexp.MustCompile(
		`(?i)(sports\s*bra|sports|sport|no[-\s]?bra|bra|bikini|none|スポーツブラ|スポブラ|ノーブラ|ブラなし|ブラ無し|ビキニ|ブラ)\s*(?:条件|condition)`,
	)
	condENPrepRe = regexp.MustCompile(
		`(?i)\b(?:in|under|for)\s+(?:the\s+)?(sports\s*bra|sports|sport|no[-\s]?bra|bra|bikini|none)\s+(?:condition|mode|case)\b`,
	)
)

func isSkippedRepeatRune(r rune) bool {
	return r == 'ー' || r == '々' || r == 'ゝ' || r == 'ゞ'
}

func hasConsecutiveRuneRepeat(s string) (string, bool) {
	var prev rune
	count := 0
	for _, r := range s {
		if !unicode.IsLetter(r) || isSkippedRepeatRune(r) {
			prev = 0
			count = 0
			continue
		}
		normR := r
		limit := 3
		if r <= 127 {
			normR = unicode.ToLower(r)
			limit = 4
		}
		if normR == prev {
			count++
			if count >= limit {
				return "output repetition detected", true
			}
		} else {
			prev = normR
			count = 1
		}
	}
	return "", false
}

func allLetters(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hasConsecutivePhraseRepeat(s string) (string, bool) {
	rs := []rune(s)
	for span := 2; span <= 8; span++ {
		if len(rs) < span*3 {
			break
		}
		for i := 0; i+span*3 <= len(rs); i++ {
			a := rs[i : i+span]
			if !allLetters(a) {
				continue
			}
			if runesEqual(a, rs[i+span:i+2*span]) && runesEqual(a, rs[i+2*span:i+3*span]) {
				return "output repetition detected", true
			}
		}
	}
	return "", false
}

func isFlagEndRune(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("=,.'\"()[]`<>:;。、！？（）「」『』|", r)
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

func scanLineFlags(line string, checkAllowlist bool) (string, bool) {
	rs := []rune(line)
	for i := 0; i+2 < len(rs); i++ {
		if rs[i] != '-' || rs[i+1] != '-' {
			continue
		}
		if i > 0 && (rs[i-1] == '-' || unicode.IsLetter(rs[i-1]) || unicode.IsDigit(rs[i-1])) {
			continue
		}
		if rs[i+2] == '-' || isFlagEndRune(rs[i+2]) {
			continue
		}
		end := i + 2
		for end < len(rs) && !isFlagEndRune(rs[end]) {
			end++
		}
		flagName := string(rs[i+2 : end])
		if hasNonASCII(flagName) {
			return "hallucinated CLI flag --" + flagName, true
		}
		if checkAllowlist {
			if _, ok := validCLIFlags[strings.ToLower(flagName)]; !ok {
				return "unknown CLI flag --" + flagName, true
			}
		}
		i = end
	}
	return "", false
}

func lineHasYureSubcmd(line string) bool {
	fields := strings.Fields(strings.ToLower(line))
	for i := range len(fields) - 1 {
		tok := strings.Trim(fields[i], "`\"'([")
		if tok != "yure" {
			continue
		}
		sub := strings.Trim(fields[i+1], "`\"']),.;:")
		if _, ok := validCLISubcmds[sub]; ok {
			return true
		}
	}
	return false
}

func findHallucinatedCLIFlag(ans string) (string, bool) {
	for line := range strings.SplitSeq(ans, "\n") {
		if reason, bad := scanLineFlags(line, lineHasYureSubcmd(line)); bad {
			return reason, true
		}
	}
	return "", false
}

var leakedJSONMarkers = []string{
	`"intent":`, `"volume_ml":`, `"condition":`, `"motion":`,
	`"view":`, `"strap":`, `"seek":`, `"mode":`, `"lens":`,
	`intent":"`, `condition":"`, `motion":"`, `view":"`,
	`strap":"`, `seek":"`, `mode":"`, `lens":"`,
	`":""}`, `":"",`,
}

func findLeakedCommandJSON(ans string) (string, bool) {
	low := strings.ToLower(ans)
	for _, marker := range leakedJSONMarkers {
		if strings.Contains(low, marker) {
			return "leaked command JSON fragment " + marker, true
		}
	}
	return "", false
}

func checkGenerationCollapse(ans string) (string, bool) {
	for _, tok := range []string{"<|im_end|>", "<|im_start|>", "<think>", "</think>"} {
		if strings.Contains(ans, tok) {
			return "leaked control token " + tok, false
		}
	}
	if reason, bad := findLeakedCommandJSON(ans); bad {
		return reason, false
	}
	if reason, bad := hasConsecutiveRuneRepeat(ans); bad {
		return reason, false
	}
	if reason, bad := hasConsecutivePhraseRepeat(ans); bad {
		return reason, false
	}
	if reason, bad := findHallucinatedCLIFlag(ans); bad {
		return reason, false
	}
	return "", true
}

func normalizeEvidenceClaim(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, " / ", "/")
	return s
}

func claimsContradictEvidence(claimed string, meta groundedCheckMeta) bool {
	switch {
	case meta.isInterp():
		return claimed != string(physics.EvidenceInterpolated) && claimed != labelInterpDoubt
	case meta.isDoubt():
		return claimed == string(physics.EvidenceFEM) ||
			claimed == string(physics.EvidenceModel) ||
			claimed == string(physics.EvidenceInterpolated)
	case meta.Evidence == physics.EvidenceModel:
		return claimed != string(physics.EvidenceModel)
	case meta.Evidence == physics.EvidenceFEM:
		return claimed != string(physics.EvidenceFEM)
	default:
		return false
	}
}

func hasUnnegatedPhrase(s, phrase string) bool {
	offset := 0
	for {
		idx := strings.Index(s[offset:], phrase)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(phrase)
		before := strings.TrimRightFunc(s[:start], unicode.IsSpace)
		after := strings.TrimLeftFunc(s[end:], unicode.IsSpace)
		negBefore := strings.HasSuffix(before, "not") || strings.HasSuffix(before, "not directly") || strings.HasSuffix(before, "non-") || strings.HasSuffix(before, "非") || strings.HasSuffix(before, "未")
		negAfter := strings.HasPrefix(after, "ではな") || strings.HasPrefix(after, "ではあ") || strings.HasPrefix(after, "ではない") || strings.HasPrefix(after, "なし") || strings.HasPrefix(after, "ない")
		if !negBefore && !negAfter {
			return true
		}
		offset = end
	}
}

func checkEvidenceContradiction(ans string, meta groundedCheckMeta) (string, bool) {
	if meta.Mode == "" || meta.Mode == actionExplain {
		return "", true
	}
	normAns := norm.NFC.String(ans)
	for _, m := range evidenceAttrRe.FindAllStringSubmatch(normAns, -1) {
		claimed := normalizeEvidenceClaim(m[1])
		if claimsContradictEvidence(claimed, meta) {
			return fmt.Sprintf("evidence mismatch: actual %s, claimed %s", meta.evidenceLabel(), claimed), false
		}
	}
	low := strings.ToLower(normAns)
	if meta.isInterp() {
		for _, p := range []string{"fem検証済み", "fem 検証済み", "fem-verified", "fem verified", "同梱femと直接比較"} {
			if hasUnnegatedPhrase(low, p) {
				return fmt.Sprintf("evidence mismatch: actual %s, claimed FEM-verified", meta.evidenceLabel()), false
			}
		}
	}
	return "", true
}

func normalizeClaimedCondition(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "ノーブラ"), strings.Contains(s, "ブラなし"), strings.Contains(s, "ブラ無し"), strings.Contains(s, "no-bra"), strings.Contains(s, "no bra"), s == "none", s == "なし":
		return physics.CondNone
	case strings.Contains(s, "スポ"), strings.Contains(s, "sport"):
		return physics.CondSports
	case strings.Contains(s, "ビキニ"), strings.Contains(s, "bikini"):
		return physics.CondBikini
	case strings.Contains(s, "ブラ"), strings.Contains(s, "bra"):
		return physics.CondBra
	default:
		return ""
	}
}

func isComparisonContext(s string, start, end int) bool {
	before := []rune(s[:start])
	if len(before) > 10 {
		before = before[len(before)-10:]
	}
	after := []rune(s[end:])
	if len(after) > 12 {
		after = after[:12]
	}
	ctx := strings.ToLower(string(before) + " " + string(after))
	return containsAny(ctx, "vs", "比", "比較", "差", "違い", "より", "対して", "instead of", "compared", "unlike", "versus")
}

func checkConditionMismatch(ans string, meta groundedCheckMeta) (string, bool) {
	if meta.Condition == "" || meta.Mode == actionExplain {
		return "", true
	}
	cleaned := conditionStripper.Replace(strings.ToLower(norm.NFC.String(ans)))
	regexes := []*regexp.Regexp{condKeyValRe, condSlashVolRe, condBeforeLabelRe, condENPrepRe}
	for _, re := range regexes {
		for _, loc := range re.FindAllStringSubmatchIndex(cleaned, -1) {
			if len(loc) < 4 {
				continue
			}
			if isComparisonContext(cleaned, loc[0], loc[1]) {
				continue
			}
			claimed := normalizeClaimedCondition(cleaned[loc[2]:loc[3]])
			if claimed != "" && claimed != meta.Condition {
				return fmt.Sprintf("condition mismatch: actual %s, claimed %s", meta.Condition, claimed), false
			}
		}
	}
	return "", true
}

func checkMultiVolCoverage(ans string, meta groundedCheckMeta) (string, bool) {
	if len(meta.CompareItems) < 2 {
		return "", true
	}
	for _, item := range meta.CompareItems {
		volStr := physics.FormatVolume(item.VolumeML)
		if !strings.Contains(ans, volStr) {
			return fmt.Sprintf("multi-volume answer omitted %s mL", volStr), false
		}
	}
	return "", true
}

type mmMetricRole int

const (
	mmRoleAny mmMetricRole = iota
	mmRolePtP
	mmRoleRMSE
)

type allowedMMSets struct {
	all  []float64
	ptp  []float64
	rmse []float64
}

var (
	mmPairOrSingleRe = regexp.MustCompile(
		`(?i)(?:([+\-−]?\d+(?:\.\d+)?)(?:\s*(?:/|／|〜|～|~|–|—|\bto\b)\s*|[-−]\s*|\s+[-−]\s+))?([+\-−]?\d+(?:\.\d+)?)\s*mm(?:\b|[^a-zA-Z0-9_/])`,
	)
	ptpCueRe    = regexp.MustCompile(`(?i)(?:peak[-\s]+to[-\s]+peak|\bptp\b|振れ幅|全振幅)`)
	rmseCueRe   = regexp.MustCompile(`(?i)rmse(?:19)?`)
	trailPtPRe  = regexp.MustCompile(`^\s*(?:[\(（]\s*)?(?i)(?:peak[-\s]+to[-\s]+peak|\bptp\b|の?振れ幅|の?全振幅)`)
	trailRMSERe = regexp.MustCompile(`^\s*(?:[\(（]\s*)?(?i)rmse(?:19)?`)
)

func (s *allowedMMSets) appendTrace(tr *physics.Trace) {
	if tr == nil {
		return
	}
	mx, mn, ptp := tr.TipRangeMM()
	s.all = append(s.all, mx, mn, math.Abs(mn), ptp)
	if ptp > 0 {
		s.ptp = append(s.ptp, ptp)
	}
	if rmse, ok := tr.RMSE19MM(); ok {
		s.all = append(s.all, rmse)
		s.rmse = append(s.rmse, rmse)
	}
	if fmx, fmn, fptp, ok := tr.FEMTipRangeMM(); ok {
		s.all = append(s.all, fmx, fmn, math.Abs(fmn), fptp)
		if fptp > 0 {
			s.ptp = append(s.ptp, fptp)
		}
	}
}

func collectAllowedMMSets(meta groundedCheckMeta) allowedMMSets {
	sets := allowedMMSets{
		all: []float64{
			0.0,
			meta.N3MaxYMM, meta.N3MinYMM, math.Abs(meta.N3MinYMM), meta.N3PtPMM,
			meta.LinearMaxYMM, meta.LinearMinYMM, math.Abs(meta.LinearMinYMM), meta.LinearPtPMM,
			meta.RMSEMM, meta.LinearRMSEMM, meta.FEMPtPMM,
		},
	}
	if meta.N3PtPMM > 0 || (meta.N3MaxYMM == 0 && meta.N3MinYMM == 0) {
		sets.ptp = append(sets.ptp, meta.N3PtPMM)
	}
	if meta.LinearPtPMM > 0 {
		sets.ptp = append(sets.ptp, meta.LinearPtPMM)
	}
	if meta.FEMPtPMM > 0 {
		sets.ptp = append(sets.ptp, meta.FEMPtPMM)
	}
	if meta.HasFEM {
		sets.rmse = append(sets.rmse, meta.RMSEMM)
		if meta.LinearRMSEMM > 0 || meta.LinearPtPMM > 0 {
			sets.rmse = append(sets.rmse, meta.LinearRMSEMM)
		}
	}
	if meta.HasTime {
		sets.all = append(sets.all, meta.CurrentN3YMM, math.Abs(meta.CurrentN3YMM))
	}
	if meta.Mode == actionFold {
		sets.all = append(sets.all, meta.FoldMeanGap, math.Abs(meta.FoldMeanGap))
	}
	collectLensAllowedMMSets(&sets, meta)
	collectCompareAllowedMMSets(&sets, meta.CompareItems)
	return sets
}

func collectLensAllowedMMSets(sets *allowedMMSets, meta groundedCheckMeta) {
	if meta.Garment != nil {
		sets.appendTrace(meta.Garment.None)
		sets.appendTrace(meta.Garment.Bra)
		sets.appendTrace(meta.Garment.Sports)
	}
	if meta.FPS != nil {
		sets.appendTrace(meta.FPS.Native)
		sets.appendTrace(meta.FPS.FPS60)
		sets.appendTrace(meta.FPS.FPS30)
	}
	if meta.PhysBone != nil {
		sets.appendTrace(meta.PhysBone.NatuPy)
		sets.appendTrace(meta.PhysBone.AmpMatched)
		sets.appendTrace(meta.PhysBone.PhaseMatched)
	}
}

func collectCompareAllowedMMSets(sets *allowedMMSets, items []multiVolCase) {
	for i, it := range items {
		sets.all = append(sets.all,
			it.N3MaxYMM, it.N3MinYMM, math.Abs(it.N3MinYMM), it.N3PtPMM,
			it.LinearMaxYMM, it.LinearMinYMM, math.Abs(it.LinearMinYMM), it.LinearPtPMM,
			it.RMSEMM, it.LinearRMSEMM, it.FEMPtPMM,
		)
		if it.N3PtPMM > 0 {
			sets.ptp = append(sets.ptp, it.N3PtPMM)
		}
		if it.LinearPtPMM > 0 {
			sets.ptp = append(sets.ptp, it.LinearPtPMM)
		}
		if it.FEMPtPMM > 0 {
			sets.ptp = append(sets.ptp, it.FEMPtPMM)
		}
		if it.HasFEM {
			sets.rmse = append(sets.rmse, it.RMSEMM)
			if it.LinearRMSEMM > 0 {
				sets.rmse = append(sets.rmse, it.LinearRMSEMM)
			}
		}
		for j := i + 1; j < len(items); j++ {
			diff := math.Abs(it.N3PtPMM - items[j].N3PtPMM)
			sets.all = append(sets.all, diff)
			sets.ptp = append(sets.ptp, diff)
		}
	}
}

func isClauseSepRune(r rune) bool {
	return r == '\n' || r == '。' || r == ';' || r == '；' || r == '!' || r == '！' || r == '?' || r == '？' || r == ',' || r == '、'
}

func leadingMMWindow(ans string, prevEnd, matchStart int) string {
	s := ans[prevEnd:matchStart]
	cut := 0
	for i, r := range s {
		if isClauseSepRune(r) {
			cut = i + utf8.RuneLen(r)
			continue
		}
		if r == '.' && i+1 < len(s) && s[i+1] == ' ' {
			prevDigit := i > 0 && s[i-1] >= '0' && s[i-1] <= '9'
			if !prevDigit {
				cut = i + 2
			}
		}
	}
	s = s[cut:]
	rs := []rune(s)
	if len(rs) > 48 {
		s = string(rs[len(rs)-48:])
	}
	return s
}

func trailingMMWindow(ans string, matchEnd int) string {
	rs := []rune(ans[matchEnd:])
	if len(rs) > 24 {
		rs = rs[:24]
	}
	s := string(rs)
	for i, r := range s {
		if isClauseSepRune(r) {
			return s[:i]
		}
		if r == '.' && i+1 < len(s) && s[i+1] == ' ' {
			return s[:i]
		}
	}
	return s
}

func hasTrailingLabelWithoutDigits(trail string, re *regexp.Regexp) bool {
	loc := re.FindStringIndex(trail)
	if loc == nil {
		return false
	}
	rest := trail[loc[1]:]
	if idx := strings.IndexAny(rest, ")）"); idx >= 0 {
		rest = rest[:idx]
	}
	for _, r := range rest {
		if unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func lastRegexEnd(re *regexp.Regexp, s string) int {
	all := re.FindAllStringIndex(s, -1)
	if len(all) == 0 {
		return -1
	}
	return all[len(all)-1][1]
}

func detectMMMetricRole(ans string, prevEnd, matchStart, matchEnd int) mmMetricRole {
	lead := leadingMMWindow(ans, prevEnd, matchStart)
	ptpEnd := lastRegexEnd(ptpCueRe, lead)
	rmseEnd := lastRegexEnd(rmseCueRe, lead)
	if ptpEnd >= 0 || rmseEnd >= 0 {
		if ptpEnd > rmseEnd {
			return mmRolePtP
		}
		return mmRoleRMSE
	}
	trail := trailingMMWindow(ans, matchEnd)
	if hasTrailingLabelWithoutDigits(trail, trailPtPRe) {
		return mmRolePtP
	}
	if hasTrailingLabelWithoutDigits(trail, trailRMSERe) {
		return mmRoleRMSE
	}
	return mmRoleAny
}

func parseMMValue(raw string) (float64, bool) {
	cleaned := strings.ReplaceAll(raw, "−", "-")
	val, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return val, true
}

func matchesAnyMM(val float64, numStr string, allowed []float64) bool {
	tol := 0.55
	if strings.Contains(numStr, ".") {
		tol = 0.15
	}
	absVal := math.Abs(val)
	for _, a := range allowed {
		if math.Abs(absVal-math.Abs(a)) <= tol {
			return true
		}
	}
	return false
}

func hasBlockedPairPrefix(ans string, start int) bool {
	if start <= 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(ans[:start])
	return unicode.IsLetter(r) || r == '_' || r == '.'
}

func checkSingleMMRole(numStr string, role mmMetricRole, sets allowedMMSets) (string, bool) {
	val, ok := parseMMValue(numStr)
	if !ok {
		return "", true
	}
	switch role {
	case mmRolePtP:
		if !matchesAnyMM(val, numStr, sets.ptp) {
			return fmt.Sprintf("numeric mismatch: cited %.1f mm not in grounded PtP", val), false
		}
	case mmRoleRMSE:
		if !matchesAnyMM(val, numStr, sets.rmse) {
			return fmt.Sprintf("numeric mismatch: cited %.2f mm not in grounded RMSE", val), false
		}
	case mmRoleAny:
		if !matchesAnyMM(val, numStr, sets.all) {
			return fmt.Sprintf("numeric mismatch: cited %.1f mm not in grounded metrics", val), false
		}
	}
	return "", true
}

func checkNumericMMContradiction(ans string, meta groundedCheckMeta) (string, bool) {
	if meta.Mode == "" || meta.Mode == actionExplain || meta.Mode == actionSweep {
		return "", true
	}
	sets := collectAllowedMMSets(meta)
	locs := mmPairOrSingleRe.FindAllStringSubmatchIndex(ans, -1)
	prevEnd := 0
	for _, loc := range locs {
		if len(loc) < 6 {
			continue
		}
		// Skip gain or scale units like "mm/(m/s²)" or "mm/dot"
		if strings.HasPrefix(ans[loc[1]:], "/") {
			prevEnd = loc[1]
			continue
		}
		hasFirst := loc[2] >= 0 && !hasBlockedPairPrefix(ans, loc[2])
		if hasFirst {
			firstStr := ans[loc[2]:loc[3]]
			if reason, ok := checkSingleMMRole(firstStr, mmRoleAny, sets); !ok {
				return reason, false
			}
			secondStr := ans[loc[4]:loc[5]]
			if reason, ok := checkSingleMMRole(secondStr, mmRoleAny, sets); !ok {
				return reason, false
			}
			prevEnd = loc[1]
			continue
		}
		role := detectMMMetricRole(ans, prevEnd, loc[4], loc[1])
		if reason, ok := checkSingleMMRole(ans[loc[4]:loc[5]], role, sets); !ok {
			return reason, false
		}
		prevEnd = loc[1]
	}
	return "", true
}

func isMostlyJapanese(s string) bool {
	kana := 0
	for _, r := range s {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			kana++
		}
	}
	return kana >= 6
}

type englishCardSummary struct {
	match   string
	summary string
}

var englishKnowledgeMap = []englishCardSummary{
	{match: "スポーツブラ走行の弱点", summary: "- Sports bra running weakness (-38.7% vs FEM): On 400 mL / sports / run_unseen, NatuPy predicts 18.515 mm vertical tip range vs FEM 30.206 mm (-38.7%, DOUBTFUL). This 39% figure is a model-vs-FEM underestimation gap, NOT the bra's motion-reduction rate. (400 mL run_fitted: -26.7%; 743.54 mL run_unseen: -15.2%; dance sports is ok across all 9 volumes.)"},
	{match: "@NyxYujin", summary: "- OpenOPPAI (@NyxYujin / openoppai.com): Original soft-tissue physics demo with hand-tracking touch support. The official site is currently paused, though demo source code is distributed under MIT terms (full-project scope requires separate confirmation). Distinct from honsunrise/openoppai."},
	{match: "honsunrise/openoppai", summary: "- openoppai (honsunrise/openoppai): Independent Rust 2D soft-body + hand-gesture + NatuPy 3D integration with a WebAssembly browser demo. Explicitly credits NyxYujin's 2D demo and NatuPy's 3D model as port sources."},
	{match: "NatuPy v0.1.0", summary: "- NatuPy v0.1.0 (mino-minomushi/NatuPy, MIT, by @ru__ru__ru__ru): Distilled 5-DOF coupled oscillator + 12 one-sided smooth-hinge straps + small history term (~1 ms/frame, 19 surface points, 9 discrete adult volumes 100–984.55 mL, 4 support conditions). Calibrated against FEM only, not direct human measurement."},
	{match: "NatuRust", summary: "- NatuRust (takurot/NatuRust, @hspeeddigital): Rust port of the same NatuPy equations (~200x faster, ~3 µs/step on M2, author-reported ~2,500 characters at 60 fps vs ~12 in Python, with Python bindings)."},
	{match: "symplect3d", summary: "- symplect3d v0.4.0 (@tuzuminami): Rust 3D physics & rendering engine reproducing NatuPy (<0.000001 mm diff vs Python), with two-layer cloth/gather coupling and CPU-only 4K rendering (no NVIDIA GPU required)."},
	{match: "FORM-SoftBody", summary: "- FORM-SoftBody (yuyexili/FORM-SoftBody): Unity 6 precomputed FEM deformation with real-time contact, indentation, and rebound. No license listed—overview comparison only."},
	{match: "ComfyUI-NatuPy", summary: "- ComfyUI-NatuPy: ComfyUI workflow nodes integrating NatuPy soft-tissue physics into image/video generation pipelines."},
	{match: "yure（", summary: "- yure: Pure Go single-binary 2D TUI biomechanics workbench porting NatuPy v0.1.0 (52/52 FEM parity <= 0.0011 mm), with component ablation, Compare3 lenses (garment/fps/physbone), nonlinear resonance sweep, local micro-LLM integration, and ACP server."},
	{match: "NeDO", summary: "- NeDO / UE5 bidirectional contact (@MENGYIZHANG10, github.com/zhojyu/nedo): Separate research line combining reduced FEM soft tissue with bidirectional cloth contact in Unreal Engine 5."},
	{match: topicEvolvedBra, summary: "- evolved-bra (@Yu_muimi): Genetic-algorithm search for bra support constraints that reduce sway while avoiding over-compression (includes V2 and 21-body comparison)."},
	{match: "RTX 5080", summary: "- CUDA RTX 5080 report (@PyRIN3): Author-reported 30,000 bodies at 60 fps on CUDA, but benchmark conditions (state dimensions, substeps, readout/transfer scope) are unpublished—not directly comparable to NatuRust."},
	{match: "PhysBone", summary: "- PhysBone reproduction critique (@_clip_out_): Trying to match NatuPy's one-sided strap timing with symmetric linear springs forces excessive stiffness (~2.5x), deadening gentle motion."},
	{match: "Silk Motion", summary: "- Video tracking vs physics (Silk Motion discussion, @paipiange): Single-point collar tracking from generated video captures translation at low fps without 3D thorax angular velocity/acceleration (missing centrifugal/Coriolis/Euler forces). Use `yure doctor` zero_rotation warning to diagnose."},
	{match: "30fps vs 60fps", summary: "- 30 fps vs 60 fps shrinkage: Upstream NatuPy README notes 30 fps input shrinks running amplitude by 4–12% due to temporal smoothing of impact peaks (verifiable live via `yure fig --lens fps`)."},
	{match: "BPM 168", summary: "- Pre-release FEM & BPM 168 (~2.8 Hz): Resting first natural mode of 743.54 mL / none is ~2.74 Hz (165 BPM), closely matching typical running cadence (~162–180 BPM / 2.8 Hz)."},
	{match: "ブラ効果の方向", summary: "- Directional & frequency-dependent bra support (@mechamacha0120): Support effectiveness varies by axis (X/Y/Z) and shifts resonance peaks higher, verifiable via `yure sweep --compare bra --axes x,y,z`."},
	{match: "Scurr et al. (2009)", summary: "- Scurr et al. (2009, J. Appl. Biomech.): Foundational biomechanics paper reporting the characteristic figure-of-eight breast trajectory during treadmill running."},
	{match: "Zhou et al. (2012)", summary: "- Zhou et al. (2012, Textile Res. J.): Biomechanics paper reporting butterfly-like trajectories and multi-axis coupling (vertical, mediolateral, anteroposterior)."},
	{match: "片方向ストラップ", summary: "- One-sided smooth-hinge straps: 12 tension-only straps stiffen on downward stretch while going slack upward, creating strong vertical asymmetry that linear springs fail to reproduce."},
	{match: "非線形共振", summary: "- Nonlinear hardening resonance: Effective stiffness rises with excitation amplitude, shifting resonance peaks higher and compressing gain (mm/(m/s²)) at larger accelerations."},
	{match: "空間モード", summary: "- Spatial modes & Evidence levels: Top 3 spatial modes capture ~96–97% of 19-point variance. Evidence levels are FEM, MODEL, DOUBTFUL, DOUBTFUL FEM + MODEL, INTERPOLATED, and INTERP/DOUBT (all calibrated against FEM, not human measurements)."},
	{match: "Tawawa Engine", summary: "- Tawawa Engine: Non-FEM real-time soft-tissue simulation engine in the broader ecosystem."},
	{match: "MomoPhys", summary: "- Other body/cloth applications: One-sided hinge models applied to skirts (@towa_aidev, ~20x faster than cloth sim on 1 CPU core, similar on GPU), hair/loincloth (@gf_t97), and hip/thigh motion (MomoPhys, @myriad_games)."},
	{match: "PlotPhysics", summary: "- Engine integrations: Unity verification (@haribote0073), VRChat PlotPhysics (@nexrushvr), and Three.js/UE5 natupy-motion (108 walk/run/jump combinations, @kumi0708)."},
	{match: "GMstudent016", summary: "- Independent FEM self-evaluation (@GMstudent016): Separate custom FEM soft-tissue experiment and self-assessment line."},
}

func formatEnglishKnowledgeSummary(chunks []Chunk) string {
	if len(chunks) == 0 {
		return "No matching reference card found in the local OpenOPPAI knowledge base."
	}
	var out strings.Builder
	matchedAny := false
	for _, ch := range chunks {
		for _, entry := range englishKnowledgeMap {
			if strings.Contains(ch.Title, entry.match) {
				if matchedAny {
					out.WriteString("\n")
				}
				out.WriteString(entry.summary)
				matchedAny = true
				break
			}
		}
	}
	if !matchedAny {
		out.WriteString("Reference cards (Japanese originals):\n")
		for i, ch := range chunks {
			if i > 0 {
				out.WriteString("\n")
			}
			fmt.Fprintf(&out, "[%s]", ch.Title)
		}
		return out.String()
	}
	out.WriteString("\nNote: Reference summaries are from the local OpenOPPAI knowledge base (NatuPy is FEM-calibrated, not direct human measurement).")
	return out.String()
}

const aiTolerance = 0.02

var (
	aiValueRe = regexp.MustCompile(
		"(?i)(?:(?:非対称(?:度|指数)|asymmetry\\s+index)(?:\\s*[\\(（]\\s*ai\\s*[\\)）]|\\s+ai)?[`*]*\\s*(?:[=:：はが≈~]|\\b(?:is|of|about|approx\\.?)\\b)?\\s*(?:約\\s*)?|(?:^|[^a-zA-Z])(?:(?:natupy_|linear_)?ai)[`*]*\\s*(?:[=:：はが≈~]|\\b(?:is|of|about|approx\\.?)\\b|\\s)\\s*(?:約\\s*)?)([+\\-−]?\\d+(?:\\.\\d+)?)",
	)
	aiRangeAfterRe = regexp.MustCompile(`^\s*(?:〜|～|~|–|—|\bto\b)\s*[+]?1(?:\.0+)?\b`)
)

func hasDisallowedAIUnitSuffix(after string) bool {
	if after == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(after)
	if unicode.IsLetter(first) && first <= 127 {
		return true
	}
	trim := strings.ToLower(strings.TrimLeft(after, " \t"))
	for _, u := range []string{"mm", "cm", "ml", "cc", "hz", "fps", "bpm", "ms", "m/s", "%", "percent", "年", "秒", "回", "倍", "点", "本", "文", "枚", "件", "個"} {
		if strings.HasPrefix(trim, u) {
			return true
		}
	}
	return false
}

func isAIRangeDefinition(val float64, after string) bool {
	return math.Abs(val+1.0) < 1e-6 && aiRangeAfterRe.MatchString(after)
}

func appendTraceAI(dst []float64, tr *physics.Trace) []float64 {
	if tr == nil {
		return dst
	}
	mx, mn, _ := tr.TipRangeMM()
	dst = append(dst, physics.AsymmetryIndex(mx, mn))
	if fmx, fmn, _, ok := tr.FEMTipRangeMM(); ok {
		dst = append(dst, physics.AsymmetryIndex(fmx, fmn))
	}
	return dst
}

func collectLensAIs(dst []float64, meta groundedCheckMeta) []float64 {
	if meta.Garment != nil {
		dst = appendTraceAI(dst, meta.Garment.None)
		dst = appendTraceAI(dst, meta.Garment.Bra)
		dst = appendTraceAI(dst, meta.Garment.Sports)
	}
	if meta.FPS != nil {
		dst = appendTraceAI(dst, meta.FPS.Native)
		dst = appendTraceAI(dst, meta.FPS.FPS60)
		dst = appendTraceAI(dst, meta.FPS.FPS30)
	}
	if meta.PhysBone != nil {
		dst = appendTraceAI(dst, meta.PhysBone.NatuPy)
		dst = appendTraceAI(dst, meta.PhysBone.AmpMatched)
		dst = appendTraceAI(dst, meta.PhysBone.PhaseMatched)
	}
	return dst
}

func collectAllowedAIs(meta groundedCheckMeta) []float64 {
	if meta.Mode == actionSweep {
		return meta.SweepAIs
	}
	if len(meta.CompareItems) > 0 {
		out := make([]float64, 0, len(meta.CompareItems)*2)
		for _, it := range meta.CompareItems {
			out = append(out, it.AI)
			if it.LinearPtPMM > 0 || it.LinearAI != 0 {
				out = append(out, it.LinearAI)
			}
		}
		return out
	}
	out := []float64{meta.AI}
	if meta.LinearPtPMM > 0 || meta.LinearAI != 0 || meta.Mode == actionFold {
		out = append(out, meta.LinearAI)
	}
	return collectLensAIs(out, meta)
}

func matchesAnyAI(val float64, allowed []float64) bool {
	for _, a := range allowed {
		if math.Abs(val-a) <= aiTolerance {
			return true
		}
	}
	return false
}

func checkNumericAIContradiction(ans string, meta groundedCheckMeta) (string, bool) {
	if meta.Mode == "" || meta.Mode == actionExplain {
		return "", true
	}
	normAns := norm.NFC.String(ans)
	allowed := collectAllowedAIs(meta)
	for _, loc := range aiValueRe.FindAllStringSubmatchIndex(normAns, -1) {
		if len(loc) < 4 {
			continue
		}
		after := normAns[loc[3]:]
		if hasDisallowedAIUnitSuffix(after) {
			continue
		}
		val, ok := parseMMValue(normAns[loc[2]:loc[3]])
		if !ok || isAIRangeDefinition(val, after) {
			continue
		}
		if val < -1.0 || val > 1.0 {
			return fmt.Sprintf("AI out of physical range [-1.0, 1.0]: %+.3f", val), false
		}
		if len(allowed) > 0 && !matchesAnyAI(val, allowed) {
			return fmt.Sprintf("AI mismatch: cited %+.3f not in grounded metrics", val), false
		}
	}
	return "", true
}

func validateGroundedAnswer(ans string, meta groundedCheckMeta) (reason string, ok bool) {
	if reason, ok := checkGenerationCollapse(ans); !ok {
		return reason, false
	}
	if reason, ok := checkEvidenceContradiction(ans, meta); !ok {
		return reason, false
	}
	if reason, ok := checkConditionMismatch(ans, meta); !ok {
		return reason, false
	}
	if reason, ok := checkMultiVolCoverage(ans, meta); !ok {
		return reason, false
	}
	if reason, ok := checkNumericMMContradiction(ans, meta); !ok {
		return reason, false
	}
	if reason, ok := checkNumericAIContradiction(ans, meta); !ok {
		return reason, false
	}
	return "", true
}

func evidenceNoteText(meta groundedCheckMeta, en bool) string {
	label := meta.evidenceLabel()
	if meta.isInterp() {
		lo, hi := meta.interpBounds()
		rng := fmt.Sprintf("%s–%s mL", physics.FormatVolume(lo), physics.FormatVolume(hi))
		if en {
			if meta.isDoubt() {
				return fmt.Sprintf("%s (linearly interpolated from %s; adjacent FEM endpoint is DOUBTFUL, not FEM-verified)", label, rng)
			}
			return fmt.Sprintf("%s (linearly interpolated from %s; not directly FEM-verified)", label, rng)
		}
		if meta.isDoubt() {
			return fmt.Sprintf("%s（%s から線形補間・隣接FEMに要確認[DOUBTFUL]あり・FEM未検証）", label, rng)
		}
		return fmt.Sprintf("%s（%s から線形補間・FEM未検証）", label, rng)
	}
	return label
}

func formatVerifiedHeaderLine(meta groundedCheckMeta, lang string) string {
	en := isEnglishLang(lang)
	ev := evidenceNoteText(meta, en)
	if len(meta.CompareItems) >= 2 {
		vols := make([]string, len(meta.CompareItems))
		for i, it := range meta.CompareItems {
			vols[i] = physics.FormatVolume(it.VolumeML) + " mL [" + it.Evidence + "]"
		}
		if en {
			return fmt.Sprintf("[Verified] compare volumes=%s condition=%s motion=%s", strings.Join(vols, " vs "), meta.Condition, meta.Motion)
		}
		return fmt.Sprintf("[確定値] 複数体積比較: %s 条件=%s 運動=%s", strings.Join(vols, " vs "), meta.Condition, meta.Motion)
	}
	cond := meta.Condition
	if cond == "" {
		cond = "none/bra/sports"
	}
	switch meta.Mode {
	case actionFold:
		if en {
			return fmt.Sprintf("[Verified] %s mL / %s / fold(axis=%s %.2fHz %.1fm/s²) | Evidence: %s",
				physics.FormatVolume(meta.VolumeML), cond, meta.Axis, meta.FoldFreqHz, meta.FoldAmpMS2, ev)
		}
		return fmt.Sprintf("[確定値] %s mL / %s / fold(axis=%s %.2fHz %.1fm/s²) | 根拠: %s",
			physics.FormatVolume(meta.VolumeML), cond, meta.Axis, meta.FoldFreqHz, meta.FoldAmpMS2, ev)
	case actionSweep:
		if en {
			return fmt.Sprintf("[Verified] %s mL / %s / sweep(axis=%s) | Evidence: %s",
				physics.FormatVolume(meta.VolumeML), cond, meta.Axis, ev)
		}
		return fmt.Sprintf("[確定値] %s mL / %s / sweep(axis=%s) | 根拠: %s",
			physics.FormatVolume(meta.VolumeML), cond, meta.Axis, ev)
	default:
		if en {
			return fmt.Sprintf("[Verified] %s mL / %s / %s | Evidence: %s",
				physics.FormatVolume(meta.VolumeML), cond, meta.Motion, ev)
		}
		return fmt.Sprintf("[確定値] %s mL / %s / %s | 根拠: %s",
			physics.FormatVolume(meta.VolumeML), cond, meta.Motion, ev)
	}
}

func formatCompareDeterministicSummary(meta groundedCheckMeta, en bool) string {
	var b strings.Builder
	b.WriteString(formatVerifiedHeaderLine(meta, map[bool]string{true: langEN, false: langJA}[en]))
	for _, it := range meta.CompareItems {
		ev := it.Evidence
		if it.Interpolated {
			ev += fmt.Sprintf(" (%s–%s mL)", physics.FormatVolume(it.InterpLoML), physics.FormatVolume(it.InterpHiML))
		}
		if en {
			fmt.Fprintf(&b, "\n- %s mL [%s]: N3 y %+.1f/%+.1f mm (PtP %.1f mm, Δvs ref %+.1f%%, AI %+.3f)",
				physics.FormatVolume(it.VolumeML), ev, it.N3MaxYMM, it.N3MinYMM, it.N3PtPMM, it.DeltaRefPct, it.AI)
			if it.HasFEM {
				fmt.Fprintf(&b, " RMSE=%.2f mm", it.RMSEMM)
			}
		} else {
			fmt.Fprintf(&b, "\n- %s mL [%s]: 上下変位 %+.1f/%+.1f mm（PtP %.1f mm、基準比 %+.1f%%、非対称度 AI=%+.3f）",
				physics.FormatVolume(it.VolumeML), ev, it.N3MaxYMM, it.N3MinYMM, it.N3PtPMM, it.DeltaRefPct, it.AI)
			if it.HasFEM {
				fmt.Fprintf(&b, " RMSE=%.2f mm", it.RMSEMM)
			}
		}
	}
	b.WriteString("\n" + map[bool]string{true: caveatEN, false: caveatJA}[en])
	return b.String()
}

func formatSweepDeterministicSummary(meta groundedCheckMeta, en bool) string {
	lang := langJA
	caveat := caveatJA
	if en {
		lang = langEN
		caveat = caveatEN
	}
	var b strings.Builder
	b.WriteString(formatVerifiedHeaderLine(meta, lang))
	if en {
		fmt.Fprintf(&b, "\nLow drive (%.0f m/s²): peak %.2f Hz (gain %.2f). High drive (%.0f m/s²): peak %.2f Hz (gain %.2f).",
			meta.SweepLowAmp, meta.SweepLowHz, meta.SweepLowGain, meta.SweepHighAmp, meta.SweepHighHz, meta.SweepHighGain)
	} else {
		fmt.Fprintf(&b, "\n小振幅（%.0f m/s²）のピークは %.2f Hz（gain %.2f）、大振幅（%.0f m/s²）のピークは %.2f Hz（gain %.2f）です。",
			meta.SweepLowAmp, meta.SweepLowHz, meta.SweepLowGain, meta.SweepHighAmp, meta.SweepHighHz, meta.SweepHighGain)
	}
	b.WriteString("\n" + caveat)
	return b.String()
}

func formatLensExtra(meta groundedCheckMeta, en bool) string {
	switch {
	case meta.Garment != nil:
		g := meta.Garment
		if en {
			return fmt.Sprintf(" Garment PtP: none=%.1f mm, bra=%.1f mm (%+.1f%%), sports=%.1f mm (%+.1f%%).",
				g.NonePtPMM, g.BraPtPMM, g.BraDeltaPct, g.SportsPtPMM, g.SportsDeltaPct)
		}
		return fmt.Sprintf(" 着衣別 PtP: none=%.1f mm / bra=%.1f mm（%+.1f%%）/ sports=%.1f mm（%+.1f%%）。",
			g.NonePtPMM, g.BraPtPMM, g.BraDeltaPct, g.SportsPtPMM, g.SportsDeltaPct)
	case meta.FPS != nil:
		f := meta.FPS
		if en {
			return fmt.Sprintf(" FPS PtP: native(%.0ffps)=%.1f mm, 60fps=%.1f mm (%+.1f%%), 30fps=%.1f mm (%+.1f%%).",
				f.NativeFPS, f.NativePtPMM, f.FPS60PtPMM, f.Delta60Pct, f.FPS30PtPMM, f.Delta30Pct)
		}
		return fmt.Sprintf(" FPS別 PtP: native(%.0ffps)=%.1f mm / 60fps=%.1f mm（%+.1f%%）/ 30fps=%.1f mm（%+.1f%%）。",
			f.NativeFPS, f.NativePtPMM, f.FPS60PtPMM, f.Delta60Pct, f.FPS30PtPMM, f.Delta30Pct)
	case meta.PhysBone != nil:
		p := meta.PhysBone
		if en {
			return fmt.Sprintf(" PhysBone: amp-match k=%.1fx (lag %+.0f ms, PtP %.0f%%), phase-match k=%.1fx (lag %+.0f ms, PtP %.0f%%).",
				p.AmpKScale, p.AmpLagMS, p.AmpPtPRatio*100, p.PhaseKScale, p.PhaseLagMS, p.PhasePtPRatio*100)
		}
		return fmt.Sprintf(" PhysBone: 振幅一致 k=%.1fx（遅れ %+.0f ms、PtP %.0f%%）/ 位相一致 k=%.1fx（遅れ %+.0f ms、PtP %.0f%%）。",
			p.AmpKScale, p.AmpLagMS, p.AmpPtPRatio*100, p.PhaseKScale, p.PhaseLagMS, p.PhasePtPRatio*100)
	case meta.LensSummary != "":
		return " " + meta.LensSummary
	default:
		return ""
	}
}

func pickLang(en bool, ja, enStr string) string {
	if en {
		return enStr
	}
	return ja
}

func formatDeterministicSummary(meta groundedCheckMeta, lang string) string {
	en := isEnglishLang(lang)
	if len(meta.CompareItems) >= 2 {
		return formatCompareDeterministicSummary(meta, en)
	}
	if meta.Mode == actionSweep {
		return formatSweepDeterministicSummary(meta, en)
	}
	var b strings.Builder
	b.WriteString(formatVerifiedHeaderLine(meta, lang))
	fmt.Fprintf(&b, pickLang(en,
		"\n上下変位（先端N3）: %+.1f / %+.1f mm（PtP %.1f mm、非対称度 AI=%+.3f）。",
		"\nN3 vertical displacement: %+.1f / %+.1f mm (PtP %.1f mm, AI %+.3f)."),
		meta.N3MaxYMM, meta.N3MinYMM, meta.N3PtPMM, meta.AI)
	if meta.LinearPtPMM > 0 {
		fmt.Fprintf(&b, pickLang(en,
			" 線形双子: %+.1f / %+.1f mm（PtP %.1f mm、AI=%+.3f）。",
			" Linear twin: %+.1f / %+.1f mm (PtP %.1f mm, AI %+.3f)."),
			meta.LinearMaxYMM, meta.LinearMinYMM, meta.LinearPtPMM, meta.LinearAI)
	}
	if meta.HasFEM {
		fmt.Fprintf(&b, pickLang(en, " 19点RMSE（対FEM）: %.2f mm", " 19-pt RMSE vs FEM: %.2f mm"), meta.RMSEMM)
		if meta.FEMPtPMM > 0 {
			fmt.Fprintf(&b, pickLang(en, "（PtP 対FEM %+.1f%%）", " (PtP vs FEM %+.1f%%)"), meta.DeltaPtPPct)
		}
		b.WriteString(pickLang(en, "。", "."))
	}
	if meta.HasTime {
		fmt.Fprintf(&b, pickLang(en, " 現在フレーム: t=%.3fs, y=%+.1f mm。", " Frame: t=%.3fs, y=%+.1f mm."), meta.TimeSec, meta.CurrentN3YMM)
	}
	if len(meta.TopStraps) > 0 {
		fmt.Fprintf(&b, pickLang(en, " 主な稼働ストラップ: %s。", " Top straps: %s."), strings.Join(meta.TopStraps, ", "))
	}
	b.WriteString(formatLensExtra(meta, en))
	b.WriteString("\n" + pickLang(en, caveatJA, caveatEN))
	return b.String()
}

func trimVolMatchStart(q string, start, end int) (newStart int, raw string, isNeg, skip bool) {
	raw = q[start:end]
	isNeg = strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, "−")
	if start == 0 {
		return start, raw, isNeg, false
	}
	prev, _ := utf8.DecodeLastRuneInString(q[:start])
	if prev == '.' || isASCIIAlpha(prev) {
		return 0, "", false, true
	}
	if isNeg && isASCIIAlphaNum(prev) {
		_, signSize := utf8.DecodeRuneInString(raw)
		start += signSize
		return start, q[start:end], false, false
	}
	return start, raw, isNeg, false
}

func checkOutOfRangeMatch(q string, start, end int) (rawTok string, val float64, found bool) {
	start, raw, isNeg, skip := trimVolMatchStart(q, start, end)
	if skip {
		return "", 0, false
	}
	normTok := strings.Replace(raw, "−", "-", 1)
	v, err := strconv.ParseFloat(normTok, 64)
	if err != nil {
		return "", 0, false
	}
	afterRaw := q[end:]
	afterTrim := strings.TrimSpace(afterRaw)
	hasUnit := hasVolumeUnitPrefix(afterTrim)
	if !hasUnit && (!hasVolumeContextCue(q[:start]) || hasDisallowedUnitSuffix(afterRaw, afterTrim)) {
		return "", 0, false
	}
	if !isNeg {
		if _, ok := snapDiscreteVolume(normTok, v); ok {
			return "", 0, false
		}
	}
	if !math.IsNaN(v) && !math.IsInf(v, 0) && v >= physics.MinVolumeML && v <= physics.MaxVolumeML {
		return "", 0, false
	}
	return raw, v, true
}

func detectOutOfRangeExplicitVolume(query string) (rawTok string, val float64, found bool) {
	q := strings.ToLower(norm.NFC.String(query))
	for _, loc := range signedVolNumRe.FindAllStringIndex(q, -1) {
		if tok, v, bad := checkOutOfRangeMatch(q, loc[0], loc[1]); bad {
			return tok, v, true
		}
	}
	return "", 0, false
}

func extractExplicitMotion(query string) (string, bool) {
	q := strings.ToLower(norm.NFC.String(query))
	switch {
	case containsAny(q, "未学習") || hasAnyASCIIWord(q, "run_unseen", "unseen"):
		return string(physics.MotionRunUnseen), true
	case containsAny(q, "学習済み", "学習済") || hasAnyASCIIWord(q, "run_fitted", "fitted"):
		return string(physics.MotionRunFitted), true
	case containsAny(q, "ダンス") || hasAnyASCIIWord(q, "dance"):
		return string(physics.MotionDance), true
	case containsAny(q, "正弦波", "サイン波") || hasAnyASCIIWord(q, "sine_y", "sine"):
		return string(physics.MotionSineY), true
	default:
		return "", false
	}
}

func extractDistinctVolumesForCompare(query string) []float64 {
	cands := extractVolumeCandidates(strings.ToLower(norm.NFC.String(query)))
	var distinct []float64
	anyExplicit := false
	for _, c := range cands {
		if c.explicit {
			anyExplicit = true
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
	if len(distinct) < 2 || !anyExplicit {
		return nil
	}
	if len(distinct) > 4 {
		distinct = distinct[:4]
	}
	return distinct
}

func buildMultiVolCaseItem(meta groundedCheckMeta, refPtP float64) multiVolCase {
	var lo, hi float64
	if meta.isInterp() {
		lo, hi = meta.interpBounds()
	}
	var deltaRef float64
	if refPtP > 1e-9 {
		deltaRef = (meta.N3PtPMM - refPtP) / refPtP * 100.0
	}
	return multiVolCase{
		VolumeML:     meta.VolumeML,
		Condition:    meta.Condition,
		Motion:       meta.Motion,
		Axis:         meta.Axis,
		Evidence:     meta.evidenceLabel(),
		Doubtful:     meta.isDoubt(),
		Interpolated: meta.isInterp(),
		InterpLoML:   lo,
		InterpHiML:   hi,
		N3MaxYMM:     round2(meta.N3MaxYMM),
		N3MinYMM:     round2(meta.N3MinYMM),
		N3PtPMM:      round2(meta.N3PtPMM),
		AI:           round3(meta.AI),
		LinearMaxYMM: round2(meta.LinearMaxYMM),
		LinearMinYMM: round2(meta.LinearMinYMM),
		LinearPtPMM:  round2(meta.LinearPtPMM),
		LinearAI:     round3(meta.LinearAI),
		HasFEM:       meta.HasFEM,
		RMSEMM:       round3(meta.RMSEMM),
		LinearRMSEMM: round3(meta.LinearRMSEMM),
		FEMPtPMM:     round3(meta.FEMPtPMM),
		DeltaPtPPct:  round2(meta.DeltaPtPPct),
		DeltaRefPct:  round2(deltaRef),
	}
}

func executeMultiVolumeCompare(plan ExperimentPlan, vols []float64, useColor bool, lang string) (visual, metricsJSON string, meta groundedCheckMeta, err error) {
	en := isEnglishLang(lang)
	items := make([]multiVolCase, 0, len(vols))
	figs := make([]string, 0, len(vols))
	var refPtP float64
	var anyInterp, anyDoubt bool

	for i, v := range vols {
		sub := plan
		sub.VolumeML = v
		subVis, _, subMeta, runErr := executePlanWithMeta(sub, useColor)
		if runErr != nil {
			return "", "", groundedCheckMeta{}, runErr
		}
		if i == 0 {
			refPtP = subMeta.N3PtPMM
		}
		if subMeta.isInterp() {
			anyInterp = true
		}
		if subMeta.isDoubt() {
			anyDoubt = true
		}
		items = append(items, buildMultiVolCaseItem(subMeta, refPtP))
		figs = append(figs, fmt.Sprintf("── %s mL [%s] ──\n%s", physics.FormatVolume(v), subMeta.evidenceLabel(), subVis))
	}

	var vis strings.Builder
	if en {
		fmt.Fprintf(&vis, "MULTI-VOLUME COMPARISON (%s / %s / %s)\n", plan.Action, plan.Condition, plan.Motion)
		vis.WriteString("| Volume | Evidence | N3 y max/min [mm] | PtP [mm] | Δ vs ref | AI | RMSE [mm] |\n")
	} else {
		fmt.Fprintf(&vis, "複数体積比較（%s / %s / %s）\n", plan.Action, plan.Condition, plan.Motion)
		vis.WriteString("| 体積 | 根拠 | 上下変位 [mm] | PtP [mm] | 基準比 | AI | RMSE [mm] |\n")
	}
	vis.WriteString("|---:|---|---:|---:|---:|---:|---:|\n")
	for _, it := range items {
		ev := it.Evidence
		if it.Interpolated {
			ev += fmt.Sprintf(" (%s–%s mL)", physics.FormatVolume(it.InterpLoML), physics.FormatVolume(it.InterpHiML))
		}
		rmseStr := "n/a"
		if it.HasFEM {
			rmseStr = fmt.Sprintf("%.2f", it.RMSEMM)
		}
		fmt.Fprintf(&vis, "| %s mL | %s | %+.1f / %+.1f | %.1f | %+.1f%% | %+.3f | %s |\n",
			physics.FormatVolume(it.VolumeML), ev, it.N3MaxYMM, it.N3MinYMM, it.N3PtPMM, it.DeltaRefPct, it.AI, rmseStr)
	}
	vis.WriteByte('\n')
	vis.WriteString(strings.Join(figs, "\n"))

	mode := plan.Action + "_compare"
	mj, err := json.Marshal(map[string]any{
		keyMode:      mode,
		keyCondition: plan.Condition,
		keyMotion:    plan.Motion,
		keyAxis:      plan.Axis,
		"volumes":    vols,
		"cases":      items,
	})
	if err != nil {
		return "", "", groundedCheckMeta{}, err
	}

	ev := physics.EvidenceModel
	if anyInterp {
		ev = physics.EvidenceInterpolated
	}
	meta = groundedCheckMeta{
		Mode:         mode,
		VolumeML:     vols[0],
		Condition:    plan.Condition,
		Motion:       plan.Motion,
		Axis:         plan.Axis,
		Evidence:     ev,
		Doubtful:     anyDoubt,
		Interpolated: anyInterp,
		CompareItems: items,
	}
	return vis.String(), string(mj), meta, nil
}
