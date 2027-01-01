package ai

import (
	"strings"
	"testing"
)

func TestLoadChunks(t *testing.T) {
	t.Parallel()
	chunks := LoadChunks()
	if len(chunks) < 3 {
		t.Fatalf("expected >= 3 knowledge chunks, got %d", len(chunks))
	}
	for i, ch := range chunks {
		if strings.TrimSpace(ch.Title) == "" || strings.TrimSpace(ch.Body) == "" {
			t.Fatalf("chunk %d has empty title/body: %+v", i, ch)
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

	jpTok := tokenize("非対称性")
	for _, want := range []string{"非対", "対称", "称性"} {
		if _, ok := jpTok[want]; !ok {
			t.Fatalf("expected CJK 2-gram token %q in %v", want, jpTok)
		}
	}
}

func TestRetrieveTopK(t *testing.T) {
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
		name      string
		query     string
		wantTitle string
	}{
		{name: "ja_strap_asymmetry", query: "ストラップで非対称になる理由", wantTitle: "Strap"},
		{name: "ja_resonance_sweep", query: "共振周波数スイープの特徴", wantTitle: "Resonance"},
		{name: "en_scurr_literature", query: "Scurr 2009 figure-of-eight", wantTitle: "Literature"},
		{name: "ecosystem_naturust", query: "NatuRust", wantTitle: "エコシステム"},
		{name: "ecosystem_symplect3d", query: "symplect3d", wantTitle: "エコシステム"},
		{name: "ecosystem_comfyui", query: "ComfyUI", wantTitle: "エコシステム"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := RetrieveTopK(tt.query, 2)
			if len(got) == 0 {
				t.Fatalf("expected >=1 chunk for %q, got 0", tt.query)
			}
			if !strings.Contains(got[0].Title, tt.wantTitle) {
				t.Fatalf("top chunk title = %q, want substring %q", got[0].Title, tt.wantTitle)
			}
		})
	}
}
