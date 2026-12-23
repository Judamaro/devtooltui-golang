// Package match ranks names against what the user types in the palette and in
// the sidebar filter.
package match

import (
	"math"
	"slices"
	"strings"

	"github.com/sahilm/fuzzy"
)

// Entry is something to find: its names (title, ID) and other words for it.
type Entry struct {
	Names    []string
	Keywords []string
}

// Tiers, from the best match to the worst.
const (
	exactName = iota
	exactKeyword
	namePrefix
	fuzzyMatch
	none
)

// Find returns the indexes of the entries that match query, best first: an
// exact name, an exact keyword, the start of a name and then by fuzzy score.
// Ties keep the order of entries, and an empty query matches everything.
// Each name or keyword is matched on its own, so letters scattered over
// several of them are not a match.
func Find(query string, entries []Entry) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	type hit struct{ index, tier, score int }
	var hits []hit
	for i, e := range entries {
		if tier, score := rank(q, e); tier != none {
			hits = append(hits, hit{i, tier, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		return b.score - a.score
	})
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.index
	}
	return out
}

func rank(q string, e Entry) (tier, score int) {
	if q == "" {
		return exactName, 0
	}
	is := func(s string) bool { return strings.ToLower(s) == q }
	switch {
	case slices.ContainsFunc(e.Names, is):
		return exactName, 0
	case slices.ContainsFunc(e.Keywords, is):
		return exactKeyword, 0
	case slices.ContainsFunc(e.Names, func(s string) bool { return strings.HasPrefix(strings.ToLower(s), q) }):
		return namePrefix, 0
	}
	fields := slices.Concat(e.Names, e.Keywords)
	if score, ok := best(q, fields); ok {
		return fuzzyMatch, score
	}
	// Several words may each match a different field ("json pretty").
	words := strings.Fields(q)
	if len(words) < 2 {
		return none, 0
	}
	for _, w := range words {
		s, ok := best(w, fields)
		if !ok {
			return none, 0
		}
		score += s
	}
	return fuzzyMatch, score
}

// best is the highest fuzzy score of q in fields.
func best(q string, fields []string) (score int, ok bool) {
	score = math.MinInt
	for _, m := range fuzzy.Find(q, fields) {
		score, ok = max(score, m.Score), true
	}
	return score, ok
}
