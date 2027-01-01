package dataset

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

func TestGenerateRequiresAdult(t *testing.T) {
	t.Parallel()
	_, err := Generate(Options{Seed: 42, Adult: false})
	if !errors.Is(err, physics.ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
}

func assertAllRecordsNFC(t *testing.T, recs []Record) {
	t.Helper()
	for _, r := range recs {
		if !norm.NFC.IsNormalString(r.ID) || !norm.NFC.IsNormalString(r.Task) || !norm.NFC.IsNormalString(r.Split) {
			t.Fatalf("non-NFC metadata fields on %s", r.ID)
		}
		for _, m := range r.Messages {
			if !norm.NFC.IsNormalString(m.Role) || !norm.NFC.IsNormalString(m.Content) {
				t.Fatalf("non-NFC message on %s (%s)", r.ID, m.Role)
			}
		}
		assertMetaNFC(t, r.ID, r.Meta)
	}
}

func assertMetaNFC(t *testing.T, id string, v any) {
	t.Helper()
	switch tv := v.(type) {
	case string:
		if !norm.NFC.IsNormalString(tv) {
			t.Fatalf("non-NFC meta string on %s: %q", id, tv)
		}
	case []string:
		for _, s := range tv {
			if !norm.NFC.IsNormalString(s) {
				t.Fatalf("non-NFC meta slice item on %s: %q", id, s)
			}
		}
	case map[string]any:
		for k, val := range tv {
			if !norm.NFC.IsNormalString(k) {
				t.Fatalf("non-NFC meta key on %s: %q", id, k)
			}
			assertMetaNFC(t, id, val)
		}
	}
}

func validateJSONRecord[T interface{ Validate() error }](t *testing.T, r Record, wantSys, label string) {
	t.Helper()
	if r.Messages[0].Content != wantSys {
		t.Fatalf("%s %s system prompt mismatch", label, r.ID)
	}
	var parsed T
	if err := json.Unmarshal([]byte(r.Messages[2].Content), &parsed); err != nil {
		t.Fatalf("%s %s invalid JSON %q: %v", label, r.ID, r.Messages[2].Content, err)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("%s %s failed Validate: %v", label, r.ID, err)
	}
}

func validateGroundedRecord(t *testing.T, r Record, seenEv, seenSub map[string]int) {
	t.Helper()
	sys := r.Messages[0].Content
	asst := r.Messages[2].Content
	if sys != ai.AskExplainSystemPrompt && sys != ai.LabExplainSystemPrompt {
		t.Fatalf("grounded_explain %s unexpected system prompt", r.ID)
	}
	ev, _ := r.Meta[metaEvidenceLevel].(string)
	sub, _ := r.Meta[metaSubmode].(string)
	if ev == "" || sub == "" {
		t.Fatalf("grounded_explain %s missing evidence_level or submode", r.ID)
	}
	seenEv[ev]++
	seenSub[sub]++
	if !strings.Contains(asst, ev) {
		t.Fatalf("grounded_explain %s answer missing evidence %q: %s", r.ID, ev, asst)
	}
	if !strings.Contains(asst, "人体") || !strings.Contains(asst, "FEM") {
		t.Fatalf("grounded_explain %s answer missing human/FEM caveat: %s", r.ID, asst)
	}
	reqNums, _ := r.Meta[metaRequiredNumbers].([]string)
	if len(reqNums) == 0 {
		t.Fatalf("grounded_explain %s missing required_numbers", r.ID)
	}
	for _, n := range reqNums {
		if !strings.Contains(asst, n) {
			t.Fatalf("grounded_explain %s answer missing required number %q: %s", r.ID, n, asst)
		}
	}
}

func validateEncyclopediaRecord(t *testing.T, r Record, seenTopics map[string]int) {
	t.Helper()
	usr := r.Messages[1].Content
	asst := r.Messages[2].Content
	if r.Messages[0].Content != ai.EncyclopediaSystemPrompt {
		t.Fatalf("encyclopedia %s unexpected system prompt", r.ID)
	}
	if !strings.Contains(usr, "知識:\n[") {
		t.Fatalf("encyclopedia %s missing retrieved RAG chunk in user prompt: %s", r.ID, usr)
	}
	kws, _ := r.Meta[metaExpectedKW].([]string)
	if len(kws) == 0 {
		t.Fatalf("encyclopedia %s missing expected_keywords", r.ID)
	}
	for _, kw := range kws {
		if !strings.Contains(strings.ToLower(asst), strings.ToLower(kw)) {
			t.Fatalf("encyclopedia %s missing expected keyword %q in %s", r.ID, kw, asst)
		}
	}
	nouns, _ := r.Meta[metaExactNouns].([]string)
	if len(nouns) == 0 {
		t.Fatalf("encyclopedia %s missing exact_nouns", r.ID)
	}
	for _, n := range nouns {
		if !strings.Contains(usr, n) {
			t.Fatalf("encyclopedia %s exact_noun %q not present in user RAG prompt:\n%s", r.ID, n, usr)
		}
		if !strings.Contains(asst, n) {
			t.Fatalf("encyclopedia %s exact_noun %q not present in answer:\n%s", r.ID, n, asst)
		}
	}
	cavs, _ := r.Meta[metaExpectedCaveats].([]string)
	if len(cavs) == 0 {
		t.Fatalf("encyclopedia %s missing expected_caveats", r.ID)
	}
	for _, c := range cavs {
		if !strings.Contains(asst, c) {
			t.Fatalf("encyclopedia %s expected caveat %q not present in answer:\n%s", r.ID, c, asst)
		}
	}
	topics, _ := r.Meta[metaTopics].([]string)
	for _, topic := range topics {
		seenTopics[topic]++
	}
}

func validateTaskRecord(t *testing.T, r Record, seenEv, seenSub, seenTopics map[string]int) {
	t.Helper()
	if len(r.Messages) != 3 {
		t.Fatalf("record %s has %d messages, want 3", r.ID, len(r.Messages))
	}
	switch r.Task {
	case TaskLabControl:
		validateJSONRecord[ai.LabCommand](t, r, ai.LabCommandSystemPrompt, TaskLabControl)
	case TaskAskPlan:
		validateJSONRecord[ai.ExperimentPlan](t, r, ai.PlannerSystemPrompt, TaskAskPlan)
		var plan ai.ExperimentPlan
		if err := json.Unmarshal([]byte(r.Messages[2].Content), &plan); err == nil && plan.Action == "fold" {
			usr := r.Messages[1].Content
			if strings.Contains(usr, "m/s") && strings.Contains(usr, "Hz") {
				wantAmp := formatCompactNum(plan.AmpMS2) + "m/s"
				wantFreq := formatCompactNum(plan.FreqHz) + "Hz"
				if !strings.Contains(usr, wantAmp) || !strings.Contains(usr, wantFreq) {
					t.Fatalf("ask_plan %s amp/freq mismatch: prompt=%q want=%s,%s", r.ID, usr, wantAmp, wantFreq)
				}
			}
		}
	case TaskGroundedExplain:
		validateGroundedRecord(t, r, seenEv, seenSub)
	case TaskEncyclopedia:
		validateEncyclopediaRecord(t, r, seenTopics)
	default:
		t.Fatalf("unexpected task %q on %s", r.Task, r.ID)
	}
}

func assertLabExplainNoControl(t *testing.T, r Record) {
	t.Helper()
	var cmd ai.LabCommand
	if err := json.Unmarshal([]byte(r.Messages[2].Content), &cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.HasControl() {
		t.Fatalf("lab_control explain record %s mutated controls: %+v", r.ID, cmd)
	}
}

func assertV2Distributions(t *testing.T, res *Result, all []Record) {
	t.Helper()
	askPlanTotal, askPlanExplain := 0, 0
	labExplainCount, synthBlindCount := 0, 0
	for _, r := range all {
		switch r.Task {
		case TaskAskPlan:
			askPlanTotal++
			if r.Meta["action"] == "explain" {
				askPlanExplain++
			}
		case TaskLabControl:
			if r.Meta["intent"] == ai.IntentExplain {
				labExplainCount++
				assertLabExplainNoControl(t, r)
			}
		case TaskEncyclopedia:
			cat, _ := r.Meta[metaCategory].(string)
			if r.Split == SplitBlindTest && strings.HasPrefix(cat, encCatSynthBase) {
				synthBlindCount++
			}
		}
	}
	encCount := res.Manifest.Tasks[TaskEncyclopedia]
	if encCount < 900 || encCount > 1200 {
		t.Fatalf("openoppai_encyclopedia count=%d out of [900, 1200]", encCount)
	}
	if synthBlindCount < 8 {
		t.Fatalf("expected >=8 synthetic copy records in blind_test, got %d", synthBlindCount)
	}
	explainRatio := float64(askPlanExplain) / float64(max(1, askPlanTotal))
	if explainRatio < 0.17 || explainRatio > 0.22 {
		t.Fatalf("ask_plan explain ratio=%.3f (%d/%d) out of [0.17, 0.22]", explainRatio, askPlanExplain, askPlanTotal)
	}
	if labExplainCount < 150 {
		t.Fatalf("lab_control explain count=%d < 150", labExplainCount)
	}
}

func assertAllSplitsAndTopics(t *testing.T, res *Result, seenEv, seenSub, seenTopics map[string]int) {
	t.Helper()
	for _, split := range []string{SplitTrain, SplitEval, SplitBlindTest} {
		for _, task := range []string{TaskLabControl, TaskAskPlan, TaskGroundedExplain, TaskEncyclopedia} {
			if res.Manifest.SplitTaskCounts[split][task] == 0 {
				t.Fatalf("split %s has 0 records for task %s", split, task)
			}
		}
	}
	for _, ev := range []physics.EvidenceLevel{
		physics.EvidenceFEM,
		physics.EvidenceModel,
		physics.EvidenceDoubtful,
		physics.EvidenceDoubtfulModel,
	} {
		if seenEv[string(ev)] == 0 {
			t.Fatalf("missing evidence level %q (seen=%v)", ev, seenEv)
		}
	}
	for _, sub := range []string{"fig", "lab_ablation", "fold", "sweep"} {
		if seenSub[sub] == 0 {
			t.Fatalf("missing grounded_explain submode %q (seen=%v)", sub, seenSub)
		}
	}
	wantTopics := []string{
		topicNatuPy, topicStrap, topicResonance, topicSpatial, topicBPM168,
		topicNeDO, topicOpenOppaiNyx, topicGMstudent, topicEvolvedBra,
		topicNatuRust, topicSymplect3d, topicOpenOppaiHon, topicFORM, topicComfyUI,
		topicYure, topicRTX5080, topicEnginePorts, topicTawawa, topicOtherParts,
		topicPhysBone, topicBraDirection, topicSilkMotion, topicSportsWeak, topicFPSOpen,
		topicScurr, topicZhou,
	}
	for _, topic := range wantTopics {
		if seenTopics[topic] == 0 {
			t.Fatalf("missing encyclopedia topic %q (seen=%v)", topic, seenTopics)
		}
	}
}

func TestGenerateIntegrityAndCoverage(t *testing.T) {
	t.Parallel()
	res, err := Generate(Options{Seed: 42, Adult: true})
	if err != nil {
		t.Fatal(err)
	}
	total := res.Manifest.Total
	if total < 3000 || total > 4800 {
		t.Fatalf("total=%d out of target [3000, 4800] (splits=%v tasks=%v)", total, res.Manifest.Splits, res.Manifest.Tasks)
	}
	all := make([]Record, 0, total)
	all = append(all, res.Train...)
	all = append(all, res.Eval...)
	all = append(all, res.BlindTest...)
	assertAllRecordsNFC(t, all)

	seen := make(map[dedupKey]string, len(all))
	seenEv := map[string]int{}
	seenSub := map[string]int{}
	seenTopics := map[string]int{}
	for _, r := range all {
		k := dedupKey{task: r.Task, user: userContent(r)}
		if prev, dup := seen[k]; dup {
			t.Fatalf("duplicate (task, user) between %s and %s: task=%s user=%q", prev, r.ID, k.task, k.user)
		}
		seen[k] = r.ID
		validateTaskRecord(t, r, seenEv, seenSub, seenTopics)
	}
	assertV2Distributions(t, res, all)
	assertAllSplitsAndTopics(t, res, seenEv, seenSub, seenTopics)
}

func TestGenerateDeterminismAndWrite(t *testing.T) {
	t.Parallel()
	r1, err := Generate(Options{Seed: 42, Adult: true})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := Generate(Options{Seed: 42, Adult: true})
	if err != nil {
		t.Fatal(err)
	}

	d1 := filepath.Join(t.TempDir(), "run1")
	d2 := filepath.Join(t.TempDir(), "run2")
	if err := Write(d1, r1); err != nil {
		t.Fatal(err)
	}
	if err := Write(d2, r2); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"train.jsonl", "eval.jsonl", "blind_test.jsonl", "manifest.json"} {
		b1, err := os.ReadFile(filepath.Join(d1, name)) //nolint:gosec // test reads generated file from t.TempDir()
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(filepath.Join(d2, name)) //nolint:gosec // test reads generated file from t.TempDir()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output in %s", name)
		}
		if strings.HasSuffix(name, ".jsonl") {
			sc := bufio.NewScanner(bytes.NewReader(b1))
			sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			lines := 0
			for sc.Scan() {
				var rec Record
				if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
					t.Fatalf("invalid JSONL in %s line %d: %v", name, lines+1, err)
				}
				lines++
			}
			if err := sc.Err(); err != nil {
				t.Fatal(err)
			}
			if lines == 0 {
				t.Fatalf("%s is empty", name)
			}
		}
	}
}
