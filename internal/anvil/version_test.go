package anvil

import "testing"

func TestParseVersion(t *testing.T) {
	for out, want := range map[string]string{
		"anvil Version: 1.5.1-stable\nCommit SHA: b0a9dd9\nBuild Profile: maxperf\n": "1.5.1-stable",
		"anvil 0.2.0 (5b7e4cb 2024-01-01T00:16:20.427463000Z)":                       "0.2.0",
		"anvil Version: 1.0.0-nightly":                                               "1.0.0-nightly",
		"Hardhat 2.22.0":                                                             "",
		"":                                                                           "",
	} {
		if got := ParseVersion(out); got != want {
			t.Errorf("ParseVersion(%q) = %q, want %q", out, got, want)
		}
	}
}

func TestOutdated(t *testing.T) {
	for v, want := range map[string]bool{"0.2.0": true, "1.5.1-stable": false, "2.0.0": false, "junk": false} {
		if got := Outdated(v); got != want {
			t.Errorf("Outdated(%q) = %v, want %v", v, got, want)
		}
	}
}
