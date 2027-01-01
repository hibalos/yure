package ai

import (
	"slices"
	"strings"
	"testing"
)

func TestLoadChunks(t *testing.T) {
	t.Parallel()
	chunks := LoadChunks()
	if len(chunks) != 26 {
		t.Fatalf("expected 26 atomic knowledge cards, got %d", len(chunks))
	}
	for i, ch := range chunks {
		if strings.TrimSpace(ch.Title) == "" || strings.TrimSpace(ch.Body) == "" {
			t.Fatalf("chunk %d has empty title/body: %+v", i, ch)
		}
		if strings.Contains(ch.Body, "<!--") || strings.Contains(ch.Body, "### ") {
			t.Fatalf("chunk %d (%q) leaks markdown metadata in body: %q", i, ch.Title, ch.Body)
		}
		for _, slot := range []string{"- 正規ID:", "- 状態:", "- 要点:", "- 注意:"} {
			if !strings.Contains(ch.Body, slot) {
				t.Fatalf("chunk %d (%q) missing slot %q", i, ch.Title, slot)
			}
		}
		if strings.Contains(ch.Body, "表示") && strings.Contains(ch.Body, "ブックマーク") {
			t.Fatalf("chunk %d (%q) must not include X metrics", i, ch.Title)
		}
	}
}

func TestTokenizeASCIIWordsAndCJK2Grams(t *testing.T) {
	t.Parallel()
	asciiTok := tokenize("in on the strap")
	for _, want := range []string{"in", "on", "the", "strap"} {
		if _, ok := asciiTok[want]; !ok {
			t.Fatalf("expected ASCII word token %q in %v", want, asciiTok)
		}
	}
	for _, forbid := range []string{"st", "tr", "ra", "ap", "no"} {
		if _, ok := asciiTok[forbid]; ok {
			t.Fatalf("unexpected ASCII 2-gram token %q in %v", forbid, asciiTok)
		}
	}

	specialTok := tokenize("symplect3d v0.4.0. evolved-bra @_clip_out_")
	for _, want := range []string{"v0.4.0", "evolved-bra", "evolved", "bra", "@_clip_out_", "_clip_out_", "clip_out"} {
		if _, ok := specialTok[want]; !ok {
			t.Fatalf("expected special token %q in %v", want, specialTok)
		}
	}

	jpTok := tokenize("非対称性とは教えて")
	for _, want := range []string{"非対", "対称", "称性"} {
		if _, ok := jpTok[want]; !ok {
			t.Fatalf("expected CJK 2-gram token %q in %v", want, jpTok)
		}
	}
	for _, stop := range []string{"とは", "教え", "えて"} {
		if _, ok := jpTok[stop]; ok {
			t.Fatalf("expected JP stopword %q to be excluded from %v", stop, jpTok)
		}
	}
}

const topicNatuRust = "NatuRust"

func TestRetrieveTopK_All26Topics(t *testing.T) {
	t.Parallel()
	if got := RetrieveTopK("strap", 0); got != nil {
		t.Fatalf("expected nil for k=0, got %v", got)
	}
	all := LoadChunks()
	if got := RetrieveTopK("strap", 999); len(got) == 0 || len(got) > len(all) {
		t.Fatalf("expected 1..%d matching chunks for strap, got %d", len(all), len(got))
	}
	if got := RetrieveTopK("zzzunrelatedtoken999", 5); len(got) != 0 {
		t.Fatalf("expected 0 chunks for unrelated query, got %v", got)
	}

	tests := []struct {
		query     string
		wantTitle string
	}{
		{"NatuPy v0.1.0 アーキテクチャ", "NatuPy v0.1.0"},
		{"ストラップで非対称になる理由", "片方向ストラップ"},
		{"共振周波数スイープの特徴", "非線形共振"},
		{"空間モードと根拠レベル", "空間モード"},
		{"BPM 168 固有振動数 2.8Hz", "BPM 168"},
		{"NeDO UE5 布 双方向接触", "NeDO"},
		{"@NyxYujin OpenOPPAI 開発休止中", "OpenOPPAI（@NyxYujin版"},
		{"@GMstudent016 独自 FEM 自己評価", "GMstudent016"},
		{"evolved-bra 遺伝的アルゴリズム", "evolved-bra"},
		{topicNatuRust, topicNatuRust},
		{"symplect3d v0.4.0", "symplect3d"},
		{"honsunrise/openoppai WASM", "honsunrise/openoppai"},
		{"FORM-SoftBody Unity 6", "FORM-SoftBody"},
		{"ComfyUI-NatuPy", "ComfyUI"},
		{"yure Pure Go TUI", "yure（Pure Go"},
		{"CUDA RTX 5080 @PyRIN3", "RTX 5080"},
		{"PlotPhysics natupy-motion @haribote0073", "PlotPhysics"},
		{"Tawawa Engine", "Tawawa Engine"},
		{"スカート 腰布 MomoPhys", "MomoPhys"},
		{"PhysBone @_clip_out_", "PhysBone"},
		{"@mechamacha0120 ブラ効果 方向依存", "mechamacha0120"},
		{"Silk Motion @paipiange 襟元追跡", "Silk Motion"},
		{"スポーツブラ走行の弱点 -38.7%", "スポーツブラ走行の弱点"},
		{"30fps vs 60fps 縮小", "30fps vs 60fps"},
		{"Scurr 2009 8の字軌道", "Scurr"},
		{"Zhou 2012 蝶形軌道", "Zhou"},
	}

	seenTitles := map[string]bool{}
	for _, tt := range tests {
		t.Run(tt.wantTitle, func(t *testing.T) {
			t.Parallel()
			got := RetrieveTopK(tt.query, 4)
			if len(got) == 0 {
				t.Fatalf("expected >=1 card for %q, got 0", tt.query)
			}
			if !strings.Contains(got[0].Title, tt.wantTitle) {
				t.Fatalf("query %q top title = %q, want substring %q", tt.query, got[0].Title, tt.wantTitle)
			}
		})
		for _, ch := range all {
			if strings.Contains(ch.Title, tt.wantTitle) {
				seenTitles[ch.Title] = true
			}
		}
	}
	if len(seenTitles) != len(all) {
		t.Fatalf("topic test covered %d/%d cards", len(seenTitles), len(all))
	}
}

func TestRetrieveTopK_OpenOPPAIDisambiguationAndMultiCompare(t *testing.T) {
	t.Parallel()
	both := RetrieveTopK("openoppaiとは？", 4)
	titles := make([]string, len(both))
	for i, ch := range both {
		titles[i] = ch.Title
	}
	hasNyx := slices.ContainsFunc(titles, func(s string) bool { return strings.Contains(s, "@NyxYujin版") })
	hasHon := slices.ContainsFunc(titles, func(s string) bool { return strings.Contains(s, "honsunrise/openoppai") })
	if !hasNyx || !hasHon {
		t.Fatalf("expected both homonym OpenOPPAI cards for ambiguous query, got %v", titles)
	}

	honOnly := RetrieveTopK("honsunrise/openoppai WASM デモ", 2)
	if len(honOnly) == 0 || !strings.Contains(honOnly[0].Title, "honsunrise/openoppai") {
		t.Fatalf("expected honsunrise/openoppai first for explicit WASM query, got %v", honOnly)
	}

	threeWayQ := "NatuRust と symplect3d と yure の違いを比較して"
	k := EncyclopediaTopK(threeWayQ)
	if k != 5 {
		t.Fatalf("expected encyclopediaTopK=5 for 3-way compare, got %d", k)
	}
	three := RetrieveTopK(threeWayQ, k)
	var gotTitles []string
	for _, ch := range three {
		gotTitles = append(gotTitles, ch.Title)
	}
	for _, want := range []string{topicNatuRust, "symplect3d", "yure"} {
		if !slices.ContainsFunc(gotTitles, func(s string) bool { return strings.Contains(s, want) }) {
			t.Fatalf("expected 3-way comparison to retrieve %q, got %v", want, gotTitles)
		}
	}

	packed := FormatRAGContextBudget(three, EncyclopediaRAGRunes)
	if len([]rune(packed)) > EncyclopediaRAGRunes {
		t.Fatalf("packed context exceeded %d runes: %d", EncyclopediaRAGRunes, len([]rune(packed)))
	}
	for _, want := range []string{topicNatuRust, "symplect3d", "yure"} {
		if !strings.Contains(packed, want) {
			t.Fatalf("expected card-unit packing to retain %q in:\n%s", want, packed)
		}
	}
}

func TestRetrieveTopK_StopWordsAndNatuPyAnchor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query string
		wants []string
	}{
		{
			query: "NatuPy と NatuRust を比較して",
			wants: []string{"NatuPy v0.1.0", topicNatuRust},
		},
		{
			query: "NatuRust vs symplect3d v0.4.0 vs honsunrise/openoppai",
			wants: []string{topicNatuRust, "symplect3d v0.4.0", "honsunrise/openoppai"},
		},
		{
			query: "ComfyUI-NatuPy vs yure",
			wants: []string{"ComfyUI-NatuPy", "yure（Pure Go"},
		},
	}
	for _, tc := range cases {
		chunks := RetrieveTopK(tc.query, EncyclopediaTopK(tc.query))
		packed := FormatRAGContextBudget(chunks, EncyclopediaRAGRunes)
		for _, want := range tc.wants {
			if !strings.Contains(packed, want) {
				t.Fatalf("query %q missing %q in packed context:\n%s", tc.query, want, packed)
			}
		}
	}
	single := RetrieveTopK("ComfyUI-NatuPy", EncyclopediaTopK("ComfyUI-NatuPy"))
	if len(single) == 0 || !strings.Contains(single[0].Title, "ComfyUI-NatuPy") {
		t.Fatalf("expected ComfyUI-NatuPy ranked first, got %+v", single)
	}
}
