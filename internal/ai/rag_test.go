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

func TestRetrieveTopK(t *testing.T) {
	t.Parallel()
	if got := RetrieveTopK("strap", 0); got != nil {
		t.Fatalf("expected nil for k=0, got %v", got)
	}
	all := LoadChunks()
	if got := RetrieveTopK("strap", 999); len(got) != len(all) {
		t.Fatalf("expected capped len=%d, got %d", len(all), len(got))
	}

	tests := []struct {
		name      string
		query     string
		wantTitle string
	}{
		{name: "ja_strap_asymmetry", query: "ストラップで非対称になる理由", wantTitle: "Strap"},
		{name: "ja_resonance_sweep", query: "共振周波数スイープの特徴", wantTitle: "Resonance"},
		{name: "en_scurr_literature", query: "Scurr 2009 figure-of-eight", wantTitle: "Literature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := RetrieveTopK(tt.query, 2)
			if len(got) != 2 {
				t.Fatalf("expected 2 chunks, got %d", len(got))
			}
			if !strings.Contains(got[0].Title, tt.wantTitle) {
				t.Fatalf("top chunk title = %q, want substring %q", got[0].Title, tt.wantTitle)
			}
		})
	}
}
