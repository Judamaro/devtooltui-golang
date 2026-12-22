package match

import (
	"slices"
	"testing"
)

func TestFind(t *testing.T) {
	entries := []Entry{
		{Names: []string{"JSON ↔ YAML", "json-yaml"}, Keywords: []string{"yaml", "json", "convert"}},
		{Names: []string{"JSONPath", "jsonpath"}, Keywords: []string{"json", "path", "query"}},
		{Names: []string{"JSON", "json-format"}, Keywords: []string{"json", "pretty"}},
		{Names: []string{"Hash", "hash"}, Keywords: []string{"md5", "sha"}},
		{Names: []string{"Base64", "base64"}, Keywords: []string{"b64"}},
	}
	tests := []struct {
		q    string
		want []int
	}{
		{"", []int{0, 1, 2, 3, 4}},
		{"json", []int{2, 0, 1}}, // the exact name first
		{" JSON ", []int{2, 0, 1}},
		{"hash", []int{3}}, // not JSONPath: its letters span several words
		{"b64", []int{4}},
		{"jsonp", []int{1}},
		{"bs64", []int{4}},
		{"json pretty", []int{2}},
		{"zzz", nil},
	}
	for _, tt := range tests {
		if got := Find(tt.q, entries); !slices.Equal(got, tt.want) {
			t.Errorf("Find(%q) = %v, want %v", tt.q, got, tt.want)
		}
	}
}
