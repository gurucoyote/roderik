package cmd

import (
	"fmt"
	"sort"
	"strings"
)

func closestSuggestions(input string, candidates []string, limit int) []string {
	name := strings.TrimSpace(strings.ToLower(input))
	if name == "" || len(candidates) == 0 || limit <= 0 {
		return nil
	}

	type scored struct {
		name     string
		distance int
	}
	scoredList := make([]scored, 0, len(candidates))
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		normalized := strings.TrimSpace(strings.ToLower(candidate))
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		scoredList = append(scoredList, scored{
			name:     normalized,
			distance: levenshtein(name, normalized),
		})
	}

	sort.Slice(scoredList, func(i, j int) bool {
		if scoredList[i].distance == scoredList[j].distance {
			return scoredList[i].name < scoredList[j].name
		}
		return scoredList[i].distance < scoredList[j].distance
	})

	maxDistance := 2
	if len(name) >= 12 {
		maxDistance = 3
	}
	out := make([]string, 0, limit)
	for _, item := range scoredList {
		if item.distance > maxDistance {
			break
		}
		out = append(out, item.name)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func formatUnknownWithSuggestions(scope, unknown string, suggestions []string) error {
	base := fmt.Sprintf("%s unknown command %q", scope, unknown)
	if len(suggestions) == 0 {
		return fmt.Errorf("%s; run `roderik agent-client help` for available actions", base)
	}
	if len(suggestions) == 1 {
		return fmt.Errorf("%s; did you mean %q?", base, suggestions[0])
	}
	return fmt.Errorf("%s; did you mean one of %q?", base, strings.Join(suggestions, `", "`))
}

func levenshtein(a, b string) int {
	if a == b {
		return 0
	}
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := 0; j <= len(b); j++ {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			curr[j] = min3(
				prev[j]+1,
				curr[j-1]+1,
				prev[j-1]+cost,
			)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	if a <= b && a <= c {
		return a
	}
	if b <= a && b <= c {
		return b
	}
	return c
}
