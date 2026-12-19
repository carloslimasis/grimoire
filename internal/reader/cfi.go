package reader

import (
	"strconv"
	"strings"
)

// compareLocations orders two annotation locations in reading order, the Go
// twin of web/src/lib/annotations.ts's compareLocations: PDF pages
// numerically, EPUB CFIs by position. Anything it can't parse falls back to
// plain string order, so a malformed location never breaks a Notebook.
func compareLocations(a, b string) int {
	pa, errA := strconv.Atoi(a)
	pb, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		return pa - pb
	}
	ka, okA := cfiKey(a)
	kb, okB := cfiKey(b)
	if !okA || !okB {
		return strings.Compare(a, b)
	}
	for i := 0; i < len(ka) && i < len(kb); i++ {
		if ka[i] != kb[i] {
			return ka[i] - kb[i]
		}
	}
	return len(ka) - len(kb)
}

// cfiKey turns an EPUB CFI into the sequence of numbers that orders it: every
// step index, with a character offset as the last element. A range CFI
// ("epubcfi(/6/4!/4,/2/1:0,/2/1:9)") is ordered by where it starts — its
// parent path followed by its start. Assertions ("[id]") and temporal or
// spatial offsets ("~", "@") don't affect order and are skipped.
func cfiKey(cfi string) ([]int, bool) {
	s, ok := strings.CutPrefix(cfi, "epubcfi(")
	if !ok || !strings.HasSuffix(s, ")") {
		return nil, false
	}
	s = strings.TrimSuffix(s, ")")
	if parts := strings.Split(s, ","); len(parts) == 3 {
		s = parts[0] + parts[1]
	}
	var key []int
	for i := 0; i < len(s); {
		switch c := s[i]; c {
		case '/', ':':
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			n, err := strconv.Atoi(s[i+1 : j])
			if err != nil {
				return nil, false
			}
			key = append(key, n)
			i = j
		case '[':
			// Skip the assertion, honouring "^" escapes inside it.
			j := i + 1
			for j < len(s) && s[j] != ']' {
				if s[j] == '^' {
					j++
				}
				j++
			}
			i = j + 1
		default:
			i++
		}
	}
	return key, len(key) > 0
}
