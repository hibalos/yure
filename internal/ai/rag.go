package ai

import (
	"cmp"
	"embed"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/hibalos/yure/internal/physics"
	"golang.org/x/text/unicode/norm"
)

const (
	maxCardRunes   = 305
	nyxCardMarker  = "@NyxYujin版"
	honCardMarker  = "honsunrise/openoppai"
	aliasPrefix    = "<!-- aliases:"
	aliasSuffix    = "-->"
	titleAliasW    = 6.0
	bodyW          = 1.0
	lengthNormBase = 8.0
)

//go:embed knowledge/*.md
var knowledgeFS embed.FS

// Chunk is one retrievable atomic knowledge card from the embedded knowledge base.
type Chunk struct {
	Title   string
	Aliases []string
	Body    string
}

type indexedChunk struct {
	chunk         Chunk
	titleAliasTok map[string]struct{}
	bodyTok       map[string]struct{}
	tokenCount    int
}

type ragIndex struct {
	chunks    []indexedChunk
	idf       map[string]float64
	nyxIdx    int
	honIdx    int
	natupyIdx int
}

var asciiStopWords = map[string]struct{}{
	"vs":     {},
	"versus": {},
}

var jpStop2Grams = map[string]struct{}{
	"とは": {}, "につ": {}, "つい": {}, "いて": {}, "教え": {}, "えて": {},
	"違い": {}, "比較": {}, "特徴": {}, "説明": {}, "まと": {}, "とめ": {},
	"めて": {}, "くだ": {}, "ださ": {}, "さい": {}, "です": {}, "ます": {},
	"する": {}, "して": {}, "ある": {}, "いる": {}, "こと": {}, "もの": {},
	"どの": {}, "どう": {}, "なに": {}, "何で": {}, "何の": {}, "なぜ": {},
	"てく": {}, "て下": {}, "下さ": {}, "整理": {}, "解説": {}, "要約": {},
	"の違": {}, "いを": {}, "いが": {}, "いは": {}, "いの": {},
}

var loadChunksOnce = sync.OnceValue(loadChunks)

var loadRAGIndexOnce = sync.OnceValue(buildRAGIndex)

func parseAliasLine(line string) ([]string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, aliasPrefix) || !strings.HasSuffix(trimmed, aliasSuffix) {
		return nil, false
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(trimmed, aliasPrefix), aliasSuffix)
	var aliases []string
	for part := range strings.SplitSeq(inner, ",") {
		if a := strings.TrimSpace(part); a != "" {
			aliases = append(aliases, a)
		}
	}
	return aliases, true
}

func finalizeCard(title string, aliases []string, bodyLines []string) (Chunk, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Chunk{}, false
	}
	body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
	if body == "" {
		return Chunk{}, false
	}
	return Chunk{
		Title:   title,
		Aliases: aliases,
		Body:    body,
	}, true
}

func parseCardsFromMarkdown(raw string) []Chunk {
	var cards []Chunk
	inCard := false
	var title string
	var aliases []string
	var bodyLines []string

	flush := func() {
		if !inCard {
			return
		}
		if ch, ok := finalizeCard(title, aliases, bodyLines); ok {
			cards = append(cards, ch)
		}
		inCard = false
		title = ""
		aliases = nil
		bodyLines = nil
	}

	for rawLine := range strings.SplitSeq(raw, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "### "):
			flush()
			inCard = true
			title = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
		case strings.HasPrefix(trimmed, "# "), strings.HasPrefix(trimmed, "## "):
			flush()
		case !inCard:
			continue
		default:
			if parsed, ok := parseAliasLine(trimmed); ok {
				aliases = append(aliases, parsed...)
				continue
			}
			bodyLines = append(bodyLines, line)
		}
	}
	flush()
	return cards
}

func loadChunks() []Chunk {
	entries, err := knowledgeFS.ReadDir("knowledge")
	if err != nil {
		return nil
	}
	var chunks []Chunk
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := knowledgeFS.ReadFile("knowledge/" + e.Name())
		if err != nil {
			continue
		}
		chunks = append(chunks, parseCardsFromMarkdown(string(raw))...)
	}
	return chunks
}

func buildRAGIndex() ragIndex {
	chunks := LoadChunks()
	idx := ragIndex{
		chunks:    make([]indexedChunk, 0, len(chunks)),
		idf:       map[string]float64{},
		nyxIdx:    -1,
		honIdx:    -1,
		natupyIdx: -1,
	}
	df := map[string]int{}
	for i, ch := range chunks {
		titleAlias := ch.Title
		if len(ch.Aliases) > 0 {
			titleAlias += " " + strings.Join(ch.Aliases, " ")
		}
		taTok := tokenize(titleAlias)
		bTok := tokenize(ch.Body)
		union := make(map[string]struct{}, len(taTok)+len(bTok))
		for t := range taTok {
			union[t] = struct{}{}
		}
		for t := range bTok {
			union[t] = struct{}{}
		}
		for t := range union {
			df[t]++
		}
		if strings.Contains(ch.Title, nyxCardMarker) {
			idx.nyxIdx = i
		}
		if strings.Contains(ch.Title, honCardMarker) {
			idx.honIdx = i
		}
		if strings.Contains(ch.Title, "NatuPy v0.1.0") {
			idx.natupyIdx = i
		}
		idx.chunks = append(idx.chunks, indexedChunk{
			chunk:         ch,
			titleAliasTok: taTok,
			bodyTok:       bTok,
			tokenCount:    len(union),
		})
	}
	n := float64(len(chunks))
	for t, d := range df {
		idx.idf[t] = math.Log((n+1.0)/(float64(d)+1.0)) + 1.0
	}
	return idx
}

// LoadChunks returns the embedded atomic knowledge cards.
func LoadChunks() []Chunk {
	return loadChunksOnce()
}

func isCJKOrKana(r rune) bool {
	return r == 'ー' || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func isASCIITokenRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' || r == '@'
}

func flushJP(out map[string]struct{}, jp []rune) {
	switch len(jp) {
	case 0:
		return
	case 1:
		out[string(jp)] = struct{}{}
	default:
		for i := range len(jp) - 1 {
			bg := string(jp[i : i+2])
			if _, isStop := jpStop2Grams[bg]; isStop {
				continue
			}
			out[bg] = struct{}{}
		}
	}
}

func addTokenIfAllowed(out map[string]struct{}, tok string) {
	if tok == "" || tok == "@" {
		return
	}
	if _, isStop := asciiStopWords[tok]; isStop {
		return
	}
	out[tok] = struct{}{}
}

func addASCIIToken(out map[string]struct{}, raw string) {
	tok := strings.TrimRight(raw, ".")
	tok = strings.Trim(tok, "-")
	if tok == "" || tok == "@" {
		return
	}
	if _, isStop := asciiStopWords[tok]; isStop {
		return
	}
	out[tok] = struct{}{}
	if stripped, ok := strings.CutPrefix(tok, "@"); ok {
		stripped = strings.Trim(strings.TrimRight(stripped, "."), "-")
		addTokenIfAllowed(out, stripped)
		if trimmed := strings.Trim(stripped, "_"); trimmed != stripped {
			addTokenIfAllowed(out, trimmed)
		}
		tok = stripped
	}
	if strings.Contains(tok, "-") {
		for part := range strings.SplitSeq(tok, "-") {
			addTokenIfAllowed(out, strings.TrimRight(part, "."))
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
			addASCIIToken(out, ascii.String())
			ascii.Reset()
		}
	}

	for _, r := range s {
		switch {
		case isASCIITokenRune(r):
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

var ragBridges = [][2]string{
	{"ストラップ", "strap"},
	{"バネ", "linear"},
	{"非対称", "asymmetry"},
	{"下に", "downward"},
	{"上に", "upward"},
	{"上下", "asymmetry downward upward"},
	{"沈み", "downward"},
	{"共振", "resonance"},
	{"周波数", "frequency"},
	{"スイープ", actionSweep},
	{"スポブラ", physics.CondSports},
	{"スポーツブラ", physics.CondSports},
	{"履歴", "history"},
	{"モード", keyMode},
	{"8の字", "scurr figure-of-eight"},
	{"蝶形", "zhou butterfly-like"},
	{"論文", "scurr zhou"},
	{"文献", "scurr zhou"},
	{"evolved", topicEvolvedBra},
	{"tawawa", "tawawa"},
	{"fem", "fem"},
	{"体積", "volume"},
	{"歩調", "bpm 168"},
	{"固有振動数", "natural frequency 2.8hz"},
	{"弱点", "38.7 sports"},
	{"休止", "nyxyujin"},
	{"襟元", "silk motion"},
	{"お尻", "momophys"},
	{"太もも", "momophys"},
	{"ギャザー", "symplect3d"},
	{"二層布", "symplect3d"},
	{"過圧縮", topicEvolvedBra},
	{"締め付け", topicEvolvedBra},
}

func queryTokens(normQuery string) map[string]struct{} {
	qTok := tokenize(normQuery)
	qLow := strings.ToLower(normQuery)
	for _, b := range ragBridges {
		if strings.Contains(qLow, b[0]) {
			for tok := range tokenize(b[1]) {
				qTok[tok] = struct{}{}
			}
		}
	}
	return qTok
}

type scoredChunk struct {
	idx   int
	chunk Chunk
	score float64
}

func insertChunkAfter(cur []scoredChunk, targetIdx, afterIdx int, ch Chunk) []scoredChunk {
	if slices.ContainsFunc(cur, func(sc scoredChunk) bool { return sc.idx == targetIdx }) {
		return cur
	}
	item := scoredChunk{idx: targetIdx, chunk: ch, score: 1e-6}
	insertAt := len(cur)
	for i, sc := range cur {
		if sc.idx == afterIdx {
			insertAt = i + 1
			break
		}
	}
	return slices.Insert(cur, insertAt, item)
}

func promoteChunkNear(list []scoredChunk, fromPos, anchorPos, k int) []scoredChunk {
	item := list[fromPos]
	list = slices.Delete(list, fromPos, fromPos+1)
	return slices.Insert(list, min(anchorPos+1, k-1), item)
}

func indexByChunkID(list []scoredChunk, targetID int) int {
	return slices.IndexFunc(list, func(sc scoredChunk) bool { return sc.idx == targetID })
}

func isAmbiguousOpenOPPAI(qLow string) bool {
	if !strings.Contains(qLow, "openoppai") {
		return false
	}
	hasNyx := containsAny(qLow, "nyxyujin", "openoppai.com", "休止", "ハンドトラッキング", "オリジナル")
	hasHon := containsAny(qLow, "honsunrise", "wasm", "webassembly", "ジェスチャー", "ブラウザ")
	return hasNyx == hasHon
}

func applyOpenOPPAIDisambiguation(qLow string, idx ragIndex, list []scoredChunk, k int) []scoredChunk {
	if k < 2 || idx.nyxIdx < 0 || idx.honIdx < 0 || !isAmbiguousOpenOPPAI(qLow) {
		return list
	}
	posNyx := indexByChunkID(list, idx.nyxIdx)
	posHon := indexByChunkID(list, idx.honIdx)
	switch {
	case posNyx >= 0 && posHon < 0:
		return insertChunkAfter(list, idx.honIdx, idx.nyxIdx, idx.chunks[idx.honIdx].chunk)
	case posHon >= 0 && posNyx < 0:
		return insertChunkAfter(list, idx.nyxIdx, idx.honIdx, idx.chunks[idx.nyxIdx].chunk)
	case posNyx < 0 && posHon < 0:
		return append([]scoredChunk{
			{idx: idx.nyxIdx, chunk: idx.chunks[idx.nyxIdx].chunk, score: 1e-6},
			{idx: idx.honIdx, chunk: idx.chunks[idx.honIdx].chunk, score: 1e-6},
		}, list...)
	case posNyx >= k && posHon < k:
		return promoteChunkNear(list, posNyx, posHon, k)
	case posHon >= k && posNyx < k:
		return promoteChunkNear(list, posHon, posNyx, k)
	default:
		return list
	}
}

// EncyclopediaTopK chooses how many atomic knowledge cards to retrieve for an encyclopedia query.
func EncyclopediaTopK(query string) int {
	normQuery := norm.NFC.String(query)
	qLow := strings.ToLower(normQuery)
	if containsAny(qLow, "比較", "違い", "差", "一覧", "使い分け", "まとめ", "versus", "compare", "や", "と") ||
		hasASCIIWord(qLow, "vs") {
		return 5
	}
	idx := loadRAGIndexOnce()
	qTok := queryTokens(normQuery)
	matchedCards := 0
	for _, ic := range idx.chunks {
		for t := range qTok {
			if _, ok := ic.titleAliasTok[t]; ok {
				matchedCards++
				break
			}
		}
		if matchedCards >= 2 {
			return 5
		}
	}
	return 4
}

func hasStandaloneNatuPy(qLow string) bool {
	cleaned := strings.ReplaceAll(qLow, "comfyui-natupy", "")
	cleaned = strings.ReplaceAll(cleaned, "natupy-motion", "")
	return hasASCIIWord(cleaned, "natupy")
}

// RetrieveTopK returns the top-k most relevant atomic knowledge cards for a JP/EN query.
// Cards with zero token overlap are excluded; if none match, an empty slice is returned.
func RetrieveTopK(query string, k int) []Chunk {
	idx := loadRAGIndexOnce()
	if len(idx.chunks) == 0 || k <= 0 {
		return nil
	}
	normQuery := norm.NFC.String(query)
	qLow := strings.ToLower(normQuery)
	qTok := queryTokens(normQuery)
	if len(qTok) == 0 {
		return []Chunk{}
	}
	tokens := make([]string, 0, len(qTok))
	for t := range qTok {
		tokens = append(tokens, t)
	}
	slices.Sort(tokens)
	standaloneNatuPy := hasStandaloneNatuPy(qLow)

	list := make([]scoredChunk, 0, len(idx.chunks))
	for i, ic := range idx.chunks {
		sc := 0.0
		for _, t := range tokens {
			idf := idx.idf[t]
			if idf == 0 {
				continue
			}
			if _, ok := ic.titleAliasTok[t]; ok {
				sc += titleAliasW * idf
			} else if _, ok := ic.bodyTok[t]; ok {
				sc += bodyW * idf
			}
		}
		if i == idx.natupyIdx && standaloneNatuPy {
			sc += titleAliasW * idx.idf["natupy"]
		}
		if sc > 0 {
			sc /= math.Sqrt(float64(ic.tokenCount) + lengthNormBase)
			list = append(list, scoredChunk{idx: i, chunk: ic.chunk, score: sc})
		}
	}
	if len(list) == 0 {
		return []Chunk{}
	}
	slices.SortStableFunc(list, func(a, b scoredChunk) int {
		return cmp.Compare(b.score, a.score)
	})
	list = applyOpenOPPAIDisambiguation(qLow, idx, list, k)
	k = min(k, len(list))
	out := make([]Chunk, k)
	for i := range k {
		out[i] = list[i].chunk
	}
	return out
}

// FormatRAGContextBudget packs whole atomic knowledge cards within maxRunes
// so a single long card cannot truncate subsequent cards.
func FormatRAGContextBudget(chunks []Chunk, maxRunes int) string {
	if len(chunks) == 0 || maxRunes <= 0 {
		return ""
	}
	var out strings.Builder
	curRunes := 0
	for i, ch := range chunks {
		card := fmt.Sprintf("[%s]\n%s", ch.Title, strings.TrimSpace(ch.Body))
		cardLimit := min(maxCardRunes, maxRunes)
		card = truncateRunes(card, cardLimit)
		cardRunes := len([]rune(card))
		sep := ""
		sepRunes := 0
		if i > 0 {
			sep = "\n\n"
			sepRunes = 2
		}
		if i > 0 && curRunes+sepRunes+cardRunes > maxRunes {
			continue
		}
		out.WriteString(sep)
		out.WriteString(card)
		curRunes += sepRunes + cardRunes
	}
	return strings.TrimSpace(out.String())
}
