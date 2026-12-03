package server

import "testing"

func TestParseByteRange(t *testing.T) {
	cases := []struct {
		h          string
		start, end int64
		ok         bool
	}{
		{"bytes=0-99", 0, 99, true},
		{"bytes=100-", 100, 999, true},
		{"bytes=-100", 900, 999, true},
		{"bytes=500-5000", 500, 999, true},
		{"bytes=0-1,5-6", 0, 999, true},
		{"bytes=1000-", 0, 0, false},
		{"bytes=9-3", 0, 0, false},
		{"items=0-1", 0, 0, false},
	}
	for _, c := range cases {
		s, e, ok := parseByteRange(c.h, 1000)
		if ok != c.ok || (ok && (s != c.start || e != c.end)) {
			t.Errorf("parseByteRange(%q) = %d,%d,%v; mau %d,%d,%v", c.h, s, e, ok, c.start, c.end, c.ok)
		}
	}
}
