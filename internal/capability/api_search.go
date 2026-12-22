package capability

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

const (
	apiTermLimit     = 32
	apiRouteLimit    = 96
	apiLexicalLimit  = 96
	apiPostingBudget = 2048
)

type apiIntent struct {
	provider     string
	resource     string
	action       string
	subjectWords int
	actionOnly   bool
}

type apiContract struct {
	resource string
	action   string
}

type apiSearchDoc struct {
	cap    Capability
	intent apiIntent
	effect operationEffect
}

type apiPosting struct {
	row    int
	weight float32
}

type apiTerm struct {
	rows []apiPosting
	idf  float64
}

// APISearchIndex is a read-only index over the discoverable operation catalog.
// Its labels affect ranking only. They do not grant permission or replace a schema.
type APISearchIndex struct {
	docs         []apiSearchDoc
	exact        map[string][]int
	short        map[string][]int
	terms        map[string]apiTerm
	providers    map[string][]int
	resources    map[string][]int
	contracts    map[apiContract][]int
	corrections  map[string][]string
	aliases      map[string][]string
	aliasSources []string
}

// NewAPISearchIndex builds postings from operation IDs, descriptions, known
// protocol metadata, schema field names, and local provider search metadata.
func NewAPISearchIndex(caps []Capability, providers map[string]ProviderConfig, aliases map[string][]string) (*APISearchIndex, error) {
	if err := ValidateSearchAliases(aliases); err != nil {
		return nil, err
	}
	index := &APISearchIndex{
		docs: make([]apiSearchDoc, 0, len(caps)), exact: make(map[string][]int, len(caps)), short: make(map[string][]int, len(caps)),
		terms: make(map[string]apiTerm), providers: make(map[string][]int),
		resources: make(map[string][]int), contracts: make(map[apiContract][]int),
		corrections: make(map[string][]string), aliases: make(map[string][]string, len(aliases)),
	}
	for source, targets := range aliases {
		index.aliases[source] = slices.Clone(targets)
		index.aliasSources = append(index.aliasSources, source)
	}
	slices.Sort(index.aliasSources)
	ordered := slices.Clone(caps)
	slices.SortStableFunc(ordered, func(a, b Capability) int { return cmp.Compare(a.ID, b.ID) })
	type providerSearchMetadata struct {
		words []string
		key   string
	}
	providerMetadata := make(map[string]providerSearchMetadata)
	for row, cap := range ordered {
		provider, op, ok := strings.Cut(cap.ID, ".")
		if !ok {
			op = provider
			provider = ""
		}
		cfg := providers[provider]
		meta, exists := providerMetadata[provider]
		if !exists {
			meta.words = apiSearchWords(cfg.Description + " " + strings.Join(cfg.Keywords, " ") + " " + strings.Join(cfg.SkillDescriptions, " "))
			meta.key = newAPIText(provider).providerKey()
			if meta.key == "" {
				meta.key = strings.ToLower(provider)
			}
			providerMetadata[provider] = meta
		}
		method, path := apiRouteMetadata(cap)
		var inputs, output string
		if cap.InputSchema != nil {
			inputs = schemaSearchText(cap.InputSchema)
		}
		if cap.OutputSchema != nil {
			output = schemaSearchText(cap.OutputSchema)
		}
		intent := apiDocumentIntent(meta.key, op, path, method, cap.Description, inputs, output)
		index.docs = append(index.docs, apiSearchDoc{cap: cap, intent: intent, effect: capabilityEffect(cap, cfg)})
		key := apiFold(cap.ID)
		index.exact[key] = append(index.exact[key], row)
		if ok {
			shortKey := apiFold(op)
			index.short[shortKey] = append(index.short[shortKey], row)
		}
		if intent.provider != "" {
			index.providers[intent.provider] = append(index.providers[intent.provider], row)
		}
		if intent.resource != "" {
			index.resources[intent.resource] = append(index.resources[intent.resource], row)
			if intent.action != "" {
				key := apiContract{intent.resource, intent.action}
				index.contracts[key] = append(index.contracts[key], row)
			}
		}
		words := make(map[string]float32)
		addAPITerms(words, apiSearchWords(cap.ID), 1.35)
		addAPITerms(words, apiSearchWords(path), 1.10)
		addAPITerms(words, apiSearchWords(cap.Description), 1)
		addAPITerms(words, apiSearchWords(inputs+" "+output), .55)
		addAPITerms(words, meta.words, .35)
		for word, weight := range words {
			term := index.terms[word]
			term.rows = append(term.rows, apiPosting{row: row, weight: weight})
			index.terms[word] = term
		}
	}
	for word, term := range index.terms {
		term.idf = math.Log1p(float64(len(caps)) / float64(len(term.rows)))
		index.terms[word] = term
		// A typo must have support from the catalog. Exclude singleton
		// entries to keep generated record IDs out of the dictionary.
		if len(term.rows) >= 2 && apiCorrectionWord(word) {
			for i := range len(word) {
				key := word[:i] + word[i+1:]
				index.corrections[key] = append(index.corrections[key], word)
			}
		}
	}
	return index, nil
}

func addAPITerms(terms map[string]float32, words []string, weight float32) {
	for _, word := range words {
		terms[word] = max(terms[word], weight)
	}
}

func apiSearchWords(value string) []string {
	// Descriptions and schemas can be large. Search uses a bounded prefix.
	value = value[:min(len(value), 8192)]
	words := searchTokens(value)
	return append(words[:min(len(words), 96)], hanFeatures(value, 1024, 96)...)
}

func apiFold(id string) string {
	for i := range len(id) {
		if id[i] >= unicode.MaxASCII {
			return strings.Map(func(r rune) rune {
				lowest := r
				for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
					lowest = min(lowest, folded)
				}
				return unicode.ToLower(lowest)
			}, id)
		}
	}
	return strings.ToLower(id)
}

type apiQueryTerm struct {
	apiTerm
	word   string
	weight float64
}

func (index *APISearchIndex) queryTerms(query string, intents []apiIntent) []apiQueryTerm {
	terms := make(map[string]apiQueryTerm)
	add := func(words []string, weight float64) {
		for _, word := range words {
			term, ok := index.terms[word]
			if ok && weight > terms[word].weight {
				terms[word] = apiQueryTerm{apiTerm: term, word: word, weight: weight}
			}
		}
	}
	words := apiSearchWords(query)
	add(words, 1)
	for _, word := range words[:min(len(words), apiTermLimit)] {
		if corrected := index.correctWord(word); corrected != word {
			add([]string{corrected}, .75)
		}
	}
	for _, intent := range intents {
		add(apiSearchWords(intent.provider+" "+intent.action+" "+strings.ReplaceAll(intent.resource, "_", " ")), .55)
		add(apiSearchWords(apiSearchForms[intent.resource]), .55)
	}
	for _, source := range index.aliasSources {
		if aliasMatches(query, source) {
			for _, target := range index.aliases[source] {
				add(apiSearchWords(target), .8)
			}
		}
	}
	result := make([]apiQueryTerm, 0, len(terms))
	for _, term := range terms {
		result = append(result, term)
	}
	slices.SortFunc(result, func(a, b apiQueryTerm) int {
		if byWeight := cmp.Compare(b.idf*b.weight, a.idf*a.weight); byWeight != 0 {
			return byWeight
		}
		return cmp.Compare(a.word, b.word)
	})
	return result[:min(len(result), apiTermLimit)]
}

type apiHit struct {
	row   int
	score float64
}

type apiEvidence struct {
	weight   float64
	direct   int
	identity bool
}

func apiHitOrder(a, b apiHit) int {
	if byScore := cmp.Compare(b.score, a.score); byScore != 0 {
		return byScore
	}
	return cmp.Compare(a.row, b.row)
}

func (index *APISearchIndex) lexicalPool(terms []apiQueryTerm, size int, all bool) []apiHit {
	pool := make(map[int]float64)
	remaining := max(apiPostingBudget, size)
	for _, term := range terms {
		rows := term.rows
		if !all && len(rows) > remaining {
			// The ordered prefix keeps the pool bounded on common terms.
			// Typed postings and rarer terms supply independent candidates.
			rows = rows[:min(len(rows), size)]
		} else {
			remaining -= len(rows)
		}
		weight := term.weight * term.idf
		for _, posting := range rows {
			pool[posting.row] += weight * float64(posting.weight)
		}
	}
	hits := make([]apiHit, 0, len(pool))
	for row, score := range pool {
		hits = append(hits, apiHit{row: row, score: score})
	}
	slices.SortFunc(hits, apiHitOrder)
	if all {
		return hits
	}
	return hits[:min(len(hits), size)]
}

// Search returns ranked operation metadata. A limit of zero returns all
// candidates. Exact IDs take precedence over inferred intent and aliases.
func (index *APISearchIndex) Search(query string, limit int) []Capability {
	query = strings.TrimSpace(query)
	if query == "" {
		out := make([]Capability, apiLimit(len(index.docs), limit))
		for i := range out {
			out[i] = index.docs[i].cap
		}
		return out
	}
	key := apiFold(query)
	if exact := index.exact[key]; len(exact) > 0 {
		return index.results(exact, limit)
	}
	if short := index.short[key]; len(short) > 0 {
		return index.results(short, limit)
	}
	query = query[:min(len(query), 8192)]
	profiles := index.queryIntents(query)
	terms := index.queryTerms(query, profiles)
	if len(terms) == 0 {
		return []Capability{}
	}
	poolSize := max(apiLexicalLimit, limit)
	pool := make(map[int]bool)
	add := func(rows []int, count int) {
		for _, row := range rows[:apiLimit(len(rows), count)] {
			pool[row] = true
		}
	}
	routeSize := max(apiRouteLimit, limit)
	if limit <= 0 {
		routeSize = 0
	}
	for _, intent := range profiles {
		add(index.contracts[apiContract{intent.resource, intent.action}], routeSize)
		add(index.resources[intent.resource], routeSize)
		add(index.providers[intent.provider], routeSize)
	}
	// Keep lexical candidates even when a route exists. An opaque tool ID or
	// an incorrect inferred label must not hide a better descriptive match.
	for _, hit := range index.lexicalPool(terms, poolSize, limit <= 0) {
		pool[hit.row] = true
	}
	var hits []apiHit
	first := make([]apiHit, len(profiles))
	for i := range first {
		first[i] = apiHit{row: -1, score: math.Inf(-1)}
	}
	for row := range pool {
		doc := index.docs[row]
		lexical, evidence := apiLexicalScore(row, terms)
		best := math.Inf(-1)
		for i, profile := range profiles {
			score, ok := apiProfileScore(doc, profile, lexical, evidence)
			if !ok {
				continue
			}
			best = max(best, score)
			if hit := (apiHit{row: row, score: score}); apiHitOrder(hit, first[i]) < 0 {
				first[i] = hit
			}
		}
		if !math.IsInf(best, -1) {
			hits = append(hits, apiHit{row: row, score: best})
		}
	}
	slices.SortFunc(hits, apiHitOrder)
	rows := make([]int, 0, len(hits))
	if len(first) > 1 {
		for _, hit := range first {
			if hit.row >= 0 && !slices.Contains(rows, hit.row) {
				rows = append(rows, hit.row)
			}
		}
	}
	prioritized := rows[:len(rows):len(rows)]
	for _, hit := range hits {
		if !slices.Contains(prioritized, hit.row) {
			rows = append(rows, hit.row)
		}
	}
	return index.results(rows, limit)
}

func apiLimit(length, limit int) int {
	if limit <= 0 {
		return length
	}
	return min(length, limit)
}

func (index *APISearchIndex) results(rows []int, limit int) []Capability {
	out := make([]Capability, apiLimit(len(rows), limit))
	for i := range out {
		out[i] = index.docs[rows[i]].cap
	}
	return out
}

func apiLexicalScore(row int, terms []apiQueryTerm) (float64, apiEvidence) {
	var score float64
	var evidence apiEvidence
	for _, term := range terms {
		position, found := slices.BinarySearchFunc(term.rows, row, func(posting apiPosting, row int) int {
			return cmp.Compare(posting.row, row)
		})
		if !found {
			continue
		}
		weight := term.weight * min(term.idf, 5) * float64(term.rows[position].weight)
		score += weight
		if !apiGenericSearchWord[term.word] {
			evidence.weight += weight
			if term.weight >= .75 {
				evidence.direct++
				evidence.identity = evidence.identity || term.rows[position].weight >= 1.1
			}
		}
	}
	return score / math.Sqrt(float64(len(terms))), evidence
}
