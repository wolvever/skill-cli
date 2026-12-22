package capability

import "strings"

func apiCorrectionWord(word string) bool {
	if len(word) < 4 || len(word) > 18 {
		return false
	}
	for i := range len(word) {
		if word[i] < 'a' || word[i] > 'z' {
			return false
		}
	}
	return true
}

func (index *APISearchIndex) correctWord(word string) string {
	if len(index.terms[word].rows) > 0 || !apiCorrectionWord(word) {
		return word
	}
	best, frequency := word, 1
	consider := func(candidate string) {
		count := len(index.terms[candidate].rows)
		if count > frequency || count == frequency && count >= 2 && candidate < best {
			best, frequency = candidate, count
		}
	}
	// A deletion signature finds insertions and substitution candidates. A
	// direct lookup also covers deletions and adjacent transpositions.
	for _, candidate := range index.corrections[word] {
		consider(candidate)
	}
	for i := range len(word) {
		key := word[:i] + word[i+1:]
		if len(word) > 4 {
			consider(key)
		}
		for _, candidate := range index.corrections[key] {
			if len(candidate) == len(word) && apiSingleSubstitution(candidate, word) {
				consider(candidate)
			}
		}
		if i > 0 && word[i] != word[i-1] {
			var swapped strings.Builder
			swapped.Grow(len(word))
			swapped.WriteString(word[:i-1])
			swapped.WriteByte(word[i])
			swapped.WriteByte(word[i-1])
			swapped.WriteString(word[i+1:])
			consider(swapped.String())
		}
	}
	return best
}

func apiSingleSubstitution(a, b string) bool {
	for i := range len(a) {
		if a[i] != b[i] {
			return a[i+1:] == b[i+1:]
		}
	}
	return false
}
