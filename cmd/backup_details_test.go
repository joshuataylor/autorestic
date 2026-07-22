package cmd

import "testing"

func TestParseSize(t *testing.T) {
	ok := map[string]uint64{
		"0":      0,
		"512":    512,
		"512b":   512,
		"1k":     1 << 10,
		"1K":     1 << 10,
		"1kb":    1 << 10,
		"1KiB":   1 << 10,
		"10M":    10 << 20,
		"1.5M":   1.5 * (1 << 20),
		"2g":     2 << 30,
		"1T":     1 << 40,
		" 4M ":   4 << 20,
		"10 mib": 10 << 20,
	}
	for in, want := range ok {
		got, err := parseSize(in)
		if err != nil {
			t.Errorf("parseSize(%q) returned error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("parseSize(%q) = %d, want %d", in, got, want)
		}
	}

	bad := []string{"", "abc", "10X", "M", "1.2.3M", "10GG"}
	for _, in := range bad {
		if _, err := parseSize(in); err == nil {
			t.Errorf("parseSize(%q) expected an error, got none", in)
		}
	}
}
