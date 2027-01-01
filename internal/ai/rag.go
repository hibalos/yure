package ai

import (
	"embed"
	"sort"
	"strings"
	"unicode"
)

//go:embed knowledge/*.md
var knowledgeFS embed.FS

// Chunk is one retrievable section from the embedded OpenOPPAI knowledge base.
type Chunk struct {
	Title string
	Body  string
}

var cachedChunks []Chunk

func LoadChunks() []Chunk {
	if cachedChunks != nil {
		return cachedChunks
	}
	entries, err := knowledgeFS.ReadDir("knowledge")
	if err != nil {
		return nil
	}
	var chunks []Chunk
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := knowledgeFS.ReadFile("knowledge/" + e.Name())
		if err != nil {
			continue
		}
		sections := strings.Split(string(raw), "\n## ")
		for i, sec := range sections {
			sec = strings.TrimSpace(sec)
			if sec == "" {
				continue
			}
			lines := strings.SplitN(sec, "\n", 2)
			title := strings.TrimPrefix(lines[0], "# ")
			body := sec
			if i == 0 && len(lines) == 2 {
				body = strings.TrimSpace(lines[1])
			}
			if body != "" {
				chunks = append(chunks, Chunk{Title: title, Body: body})
			}
		}
	}
	cachedChunks = chunks
	return chunks
}

func tokenize(s string) map[string]struct{} {
	s = strings.ToLower(s)
	out := map[string]struct{}{}
	// Word tokens (ASCII/Latin/digits)
	var cur strings.Builder
	var runes []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			runes = append(runes, r)
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			out[cur.String()] = struct{}{}
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		out[cur.String()] = struct{}{}
	}
	// Character bigrams (handles Japanese queries without external tokenizers)
	for i := 0; i+1 < len(runes); i++ {
		out[string(runes[i:i+2])] = struct{}{}
	}
	return out
}

// RetrieveTopK returns the top-k most relevant knowledge chunks for a Japanese/English query.
func RetrieveTopK(query string, k int) []Chunk {
	chunks := LoadChunks()
	if len(chunks) == 0 || k <= 0 {
		return nil
	}
	qTok := tokenize(query)

	// Lightweight Japanese->English domain bridge hints for compact local RAG
	bridges := [][2]string{
		{"ストラップ", "strap"},
		{"バネ", "linear"},
		{"非対称", "asymmetry"},
		{"下", "downward"},
		{"上", "upward"},
		{"共振", "resonance"},
		{"周波数", "frequency"},
		{"スイープ", "sweep"},
		{"ブラ", "bra"},
		{"スポブラ", "sports"},
		{"履歴", "history"},
		{"モード", "mode"},
		{"8の字", "figure-of-eight"},
		{"論文", "scurr"},
		{"evolved", "evolved bra"},
		{"tawawa", "tawawa"},
		{"fem", "fem"},
		{"体積", "volume"},
	}
	qLow := strings.ToLower(query)
	for _, b := range bridges {
		if strings.Contains(qLow, b[0]) {
			qTok[b[1]] = struct{}{}
		}
	}

	type scored struct {
		chunk Chunk
		score int
	}
	list := make([]scored, 0, len(chunks))
	for _, ch := range chunks {
		cTok := tokenize(ch.Title + " " + ch.Body)
		sc := 0
		for t := range qTok {
			if _, ok := cTok[t]; ok {
				sc++
			}
		}
		list = append(list, scored{chunk: ch, score: sc})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].score > list[j].score
	})
	if k > len(list) {
		k = len(list)
	}
	out := make([]Chunk, k)
	for i := 0; i < k; i++ {
		out[i] = list[i].chunk
	}
	return out
}
