package ai

import (
	"cmp"
	"embed"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

//go:embed knowledge/*.md
var knowledgeFS embed.FS

// Chunk is one retrievable section from the embedded OpenOPPAI knowledge base.
type Chunk struct {
	Title string
	Body  string
}

var loadChunksOnce = sync.OnceValue(loadChunks)

func loadChunks() []Chunk {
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
		i := 0
		for sec := range strings.SplitSeq(string(raw), "\n## ") {
			sec = strings.TrimSpace(sec)
			if sec == "" {
				continue
			}
			title, rest, hasRest := strings.Cut(sec, "\n")
			title = strings.TrimPrefix(title, "# ")
			body := sec
			if i == 0 && hasRest {
				body = strings.TrimSpace(rest)
			}
			if body != "" {
				chunks = append(chunks, Chunk{Title: title, Body: body})
			}
			i++
		}
	}
	return chunks
}

// LoadChunks returns the embedded OpenOPPAI knowledge base sections.
func LoadChunks() []Chunk {
	return loadChunksOnce()
}

func isCJKOrKana(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func flushJP(out map[string]struct{}, jp []rune) {
	switch len(jp) {
	case 0:
		return
	case 1:
		out[string(jp)] = struct{}{}
	default:
		for i := range len(jp) - 1 {
			out[string(jp[i:i+2])] = struct{}{}
		}
	}
}

func tokenize(s string) map[string]struct{} {
	s = strings.ToLower(norm.NFC.String(s))
	out := map[string]struct{}{}
	var ascii strings.Builder
	var jp []rune

	flushASCII := func() {
		if ascii.Len() > 0 {
			out[ascii.String()] = struct{}{}
			ascii.Reset()
		}
	}

	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.':
			flushJP(out, jp)
			jp = jp[:0]
			ascii.WriteRune(r)
		case isCJKOrKana(r):
			flushASCII()
			jp = append(jp, r)
		default:
			flushASCII()
			flushJP(out, jp)
			jp = jp[:0]
		}
	}
	flushASCII()
	flushJP(out, jp)
	return out
}

// RetrieveTopK returns the top-k most relevant knowledge chunks for a Japanese/English query.
// Chunks with zero token overlap are excluded; if none match, an empty slice is returned.
func RetrieveTopK(query string, k int) []Chunk {
	chunks := LoadChunks()
	if len(chunks) == 0 || k <= 0 {
		return nil
	}
	normQuery := norm.NFC.String(query)
	qTok := tokenize(normQuery)

	bridges := [][2]string{
		{"ストラップ", "strap"},
		{"バネ", "linear"},
		{"非対称", "asymmetry"},
		{"下", "downward"},
		{"上", "upward"},
		{"共振", "resonance"},
		{"周波数", "frequency"},
		{"スイープ", actionSweep},
		{"ブラ", physics.CondBra},
		{"スポブラ", physics.CondSports},
		{"履歴", "history"},
		{"モード", keyMode},
		{"8の字", "figure-of-eight"},
		{"論文", "scurr"},
		{"evolved", "evolved bra"},
		{"tawawa", "tawawa"},
		{"fem", "fem"},
		{"体積", "volume"},
	}
	qLow := strings.ToLower(normQuery)
	for _, b := range bridges {
		if strings.Contains(qLow, b[0]) {
			for tok := range tokenize(b[1]) {
				qTok[tok] = struct{}{}
			}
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
		if sc > 0 {
			list = append(list, scored{chunk: ch, score: sc})
		}
	}
	if len(list) == 0 {
		return []Chunk{}
	}
	slices.SortStableFunc(list, func(a, b scored) int {
		return cmp.Compare(b.score, a.score)
	})
	k = min(k, len(list))
	out := make([]Chunk, k)
	for i := range k {
		out[i] = list[i].chunk
	}
	return out
}
