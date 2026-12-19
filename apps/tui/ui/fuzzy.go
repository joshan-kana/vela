package ui

import (
	"sort"
	"strings"
	"unicode"
)

// fuzzyScore ranks exact and contiguous matches above ordered character matches.
// All query words must match. Matching is case-insensitive and local to the
// currently available collection; it does not imply a server-side search.
func fuzzyScore(query, candidate string) (int, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	candidate = strings.ToLower(candidate)
	if query == "" {
		return 0, true
	}
	total := 0
	for _, word := range strings.Fields(query) {
		index := strings.Index(candidate, word)
		if index >= 0 {
			score := 100 - min(index, 60)
			if index == 0 || !unicode.IsLetter(rune(candidate[index-1])) && !unicode.IsDigit(rune(candidate[index-1])) {
				score += 40
			}
			if candidate == word {
				score += 100
			}
			total += score
			continue
		}
		remaining := []rune(word)
		prev := -2
		score := 0
		for i, r := range []rune(candidate) {
			if len(remaining) == 0 {
				break
			}
			if r != remaining[0] {
				continue
			}
			if i == prev+1 {
				score += 8
			} else {
				score += 2
			}
			if i == 0 || !unicode.IsLetter(rune([]rune(candidate)[i-1])) {
				score += 10
			}
			remaining = remaining[1:]
			prev = i
		}
		if len(remaining) > 0 {
			return 0, false
		}
		total += score
	}
	return total, true
}

type fuzzyResult[T any] struct {
	value T
	score int
}

func fuzzyFilter[T any](items []T, query string, label func(T) string) []T {
	matches := make([]fuzzyResult[T], 0, len(items))
	for _, item := range items {
		if score, ok := fuzzyScore(query, label(item)); ok {
			matches = append(matches, fuzzyResult[T]{item, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	result := make([]T, 0, len(matches))
	for _, match := range matches {
		result = append(result, match.value)
	}
	return result
}
