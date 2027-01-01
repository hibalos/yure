// Package dataset generates deterministic, NFC-normalized training, eval, and
// blind-test JSONL datasets directly from yure's prompts, schemas, RAG chunks, and physics engine.
package dataset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

const (
	// TaskLabControl maps JP/EN TUI commands to 1-line ai.LabCommand JSON.
	TaskLabControl = "lab_control"
	// TaskAskPlan maps yure ask questions to 1-line ai.ExperimentPlan JSON.
	TaskAskPlan = "ask_plan"
	// TaskGroundedExplain maps real physics metrics + RAG chunks to grounded Japanese explanations.
	TaskGroundedExplain = "grounded_explain"
	// TaskEncyclopedia maps OpenOPPAI ecosystem & literature queries + RAG chunks to Japanese explanations.
	TaskEncyclopedia = "openoppai_encyclopedia"

	// SplitTrain is the training split (~80%).
	SplitTrain = "train"
	// SplitEval is the validation split (~10%).
	SplitEval = "eval"
	// SplitBlindTest is the held-out blind test split (~10%, unseen phrasings).
	SplitBlindTest = "blind_test"

	roleSystem          = "system"
	roleUser            = "user"
	roleAssistant       = "assistant"
	defaultSeed         = 42
	metaCategory        = "category"
	metaTopics          = "topics"
	metaExpectedKW      = "expected_keywords"
	metaExactNouns      = "exact_nouns"
	metaExpectedCaveats = "expected_caveats"
	metaEvidenceLevel   = "evidence_level"
	metaSubmode         = "submode"
	metaRequiredNumbers = "required_numbers"
	metaRequiresCaveat  = "requires_human_caveat"
	metaVolumeML        = "volume_ml"
	metaCondition       = "condition"
)

// Message represents one ChatML conversation turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Record represents a single JSONL dataset record.
type Record struct {
	ID       string         `json:"id"`
	Task     string         `json:"task"`
	Split    string         `json:"split"`
	Messages []Message      `json:"messages"`
	Meta     map[string]any `json:"meta"`
}

// Options configures deterministic dataset generation.
type Options struct {
	Seed  int64
	Adult bool
}

// Manifest summarizes the generated dataset splits, tasks, and coverage metadata.
type Manifest struct {
	Seed               int64                     `json:"seed"`
	GeneratedBy        string                    `json:"generated_by"`
	Total              int                       `json:"total"`
	Splits             map[string]int            `json:"splits"`
	Tasks              map[string]int            `json:"tasks"`
	SplitTaskCounts    map[string]map[string]int `json:"split_task_counts"`
	EvidenceCounts     map[string]int            `json:"evidence_counts"`
	EncyclopediaTopics []string                  `json:"encyclopedia_topics"`
	Files              map[string]string         `json:"files"`
}

// Result holds generated split slices and the manifest summary.
type Result struct {
	Train     []Record
	Eval      []Record
	BlindTest []Record
	Manifest  Manifest
}

type dedupKey struct {
	task string
	user string
}

type taskPool struct {
	task  string
	main  []Record
	blind []Record
}

func nfc(s string) string {
	return norm.NFC.String(s)
}

func normalizeValue(v any) any {
	switch tv := v.(type) {
	case string:
		return nfc(tv)
	case []string:
		out := make([]string, len(tv))
		for i, s := range tv {
			out[i] = nfc(s)
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = normalizeValue(item)
		}
		return out
	case map[string]any:
		return normalizeMeta(tv)
	default:
		return v
	}
}

func normalizeMeta(m map[string]any) map[string]any {
	if len(m) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[nfc(k)] = normalizeValue(v)
	}
	return out
}

func makeRecord(task, sysPrompt, userPrompt, assistantText string, meta map[string]any) Record {
	return Record{
		Task: nfc(task),
		Messages: []Message{
			{Role: roleSystem, Content: nfc(sysPrompt)},
			{Role: roleUser, Content: nfc(userPrompt)},
			{Role: roleAssistant, Content: nfc(assistantText)},
		},
		Meta: normalizeMeta(meta),
	}
}

func userContent(rec Record) string {
	for _, m := range rec.Messages {
		if m.Role == roleUser {
			return m.Content
		}
	}
	return ""
}

func marshalCompactJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return nfc(strings.TrimSuffix(buf.String(), "\n")), nil
}

func newRNG(seed int64) *rand.Rand {
	s := uint64(seed)                                     //nolint:gosec // deterministic seed conversion for reproducible dataset generation
	return rand.New(rand.NewPCG(s, s^0x9e3779b97f4a7c15)) //nolint:gosec // deterministic PRNG required for reproducible dataset generation
}

func dedupRecords(recs []Record, seen map[dedupKey]struct{}) []Record {
	out := make([]Record, 0, len(recs))
	for _, r := range recs {
		k := dedupKey{task: r.Task, user: userContent(r)}
		if _, exists := seen[k]; exists {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, r)
	}
	return out
}

func splitAndAssignIDs(
	pools []taskPool,
	rng *rand.Rand,
) (train, eval, blind []Record) {
	seen := map[dedupKey]struct{}{}
	train = []Record{}
	eval = []Record{}
	blind = []Record{}

	for _, pool := range pools {
		// Reserve blind_test phrasings first so unseen templates stay strictly isolated.
		blindDedup := dedupRecords(pool.blind, seen)
		mainDedup := dedupRecords(pool.main, seen)
		rng.Shuffle(len(mainDedup), func(i, j int) {
			mainDedup[i], mainDedup[j] = mainDedup[j], mainDedup[i]
		})
		rng.Shuffle(len(blindDedup), func(i, j int) {
			blindDedup[i], blindDedup[j] = blindDedup[j], blindDedup[i]
		})

		total := len(mainDedup) + len(blindDedup)
		evalCount := max(1, total/10)
		if evalCount >= len(mainDedup) {
			evalCount = max(0, len(mainDedup)-1)
		}
		trainCount := len(mainDedup) - evalCount

		seq := 1
		assign := func(split string, src []Record) []Record {
			dst := make([]Record, 0, len(src))
			for _, r := range src {
				r.ID = fmt.Sprintf("%s_%04d", pool.task, seq)
				r.Split = split
				seq++
				dst = append(dst, r)
			}
			return dst
		}

		train = append(train, assign(SplitTrain, mainDedup[:trainCount])...)
		eval = append(eval, assign(SplitEval, mainDedup[trainCount:])...)
		blind = append(blind, assign(SplitBlindTest, blindDedup)...)
	}
	return train, eval, blind
}

func collectManifest(seed int64, train, eval, blind []Record) Manifest {
	splits := map[string]int{
		SplitTrain:     len(train),
		SplitEval:      len(eval),
		SplitBlindTest: len(blind),
	}
	tasks := map[string]int{}
	splitTasks := map[string]map[string]int{
		SplitTrain:     {},
		SplitEval:      {},
		SplitBlindTest: {},
	}
	evidence := map[string]int{}
	topicSet := map[string]struct{}{}

	for _, group := range []struct {
		split string
		recs  []Record
	}{
		{split: SplitTrain, recs: train},
		{split: SplitEval, recs: eval},
		{split: SplitBlindTest, recs: blind},
	} {
		for _, r := range group.recs {
			tasks[r.Task]++
			splitTasks[group.split][r.Task]++
			if ev, ok := r.Meta[metaEvidenceLevel].(string); ok && ev != "" {
				evidence[ev]++
			}
			if topics, ok := r.Meta[metaTopics].([]string); ok {
				for _, t := range topics {
					topicSet[t] = struct{}{}
				}
			}
		}
	}

	topics := make([]string, 0, len(topicSet))
	for t := range topicSet {
		topics = append(topics, t)
	}
	slices.Sort(topics)

	return Manifest{
		Seed:               seed,
		GeneratedBy:        "yure dataset",
		Total:              len(train) + len(eval) + len(blind),
		Splits:             splits,
		Tasks:              tasks,
		SplitTaskCounts:    splitTasks,
		EvidenceCounts:     evidence,
		EncyclopediaTopics: topics,
		Files: map[string]string{
			SplitTrain:     "train.jsonl",
			SplitEval:      "eval.jsonl",
			SplitBlindTest: "blind_test.jsonl",
			"manifest":     "manifest.json",
		},
	}
}

// Generate deterministically builds all four yure training tasks and splits them
// into duplicate-free train (~80%), eval (~10%), and blind_test (~10%) sets.
func Generate(opts Options) (*Result, error) {
	if !opts.Adult {
		return nil, physics.ErrNotAdult
	}
	seed := opts.Seed
	if seed == 0 {
		seed = defaultSeed
	}
	rng := newRNG(seed)

	labMain, labBlind, err := buildLabControl(rng)
	if err != nil {
		return nil, fmt.Errorf("build lab_control: %w", err)
	}
	planMain, planBlind, err := buildAskPlan(rng)
	if err != nil {
		return nil, fmt.Errorf("build ask_plan: %w", err)
	}
	expMain, expBlind, err := buildGroundedExplain(rng)
	if err != nil {
		return nil, fmt.Errorf("build grounded_explain: %w", err)
	}
	encMain, encBlind, err := buildEncyclopedia(rng)
	if err != nil {
		return nil, fmt.Errorf("build openoppai_encyclopedia: %w", err)
	}

	pools := []taskPool{
		{task: TaskLabControl, main: labMain, blind: labBlind},
		{task: TaskAskPlan, main: planMain, blind: planBlind},
		{task: TaskGroundedExplain, main: expMain, blind: expBlind},
		{task: TaskEncyclopedia, main: encMain, blind: encBlind},
	}
	train, eval, blind := splitAndAssignIDs(pools, rng)
	manifest := collectManifest(seed, train, eval, blind)

	return &Result{
		Train:     train,
		Eval:      eval,
		BlindTest: blind,
		Manifest:  manifest,
	}, nil
}

func writeJSONL(path string, recs []Record) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, r := range recs {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

// Write persists train.jsonl, eval.jsonl, blind_test.jsonl, and manifest.json to outDir.
func Write(outDir string, res *Result) error {
	if res == nil {
		return errors.New("cannot write nil dataset result")
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return err
	}
	if err := writeJSONL(filepath.Join(outDir, "train.jsonl"), res.Train); err != nil {
		return err
	}
	if err := writeJSONL(filepath.Join(outDir, "eval.jsonl"), res.Eval); err != nil {
		return err
	}
	if err := writeJSONL(filepath.Join(outDir, "blind_test.jsonl"), res.BlindTest); err != nil {
		return err
	}
	var mBuf bytes.Buffer
	enc := json.NewEncoder(&mBuf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res.Manifest); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "manifest.json"), mBuf.Bytes(), 0o600)
}
