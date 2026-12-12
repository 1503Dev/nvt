package nvt

import "testing"

func TestMatchVersionRanges(t *testing.T) {
	installed := []string{
		"v18.19.1",
		"v20.11.0",
		"v20.11.9",
		"v22.0.0-rc.1",
		"v22.1.0",
		"v22.10.0",
		"v24.0.0",
		"v26.5.3",
		"v26.5.11",
		"v26.11.2",
		"v27.0.0",
	}

	cases := map[string]string{
		"latest":       "v27.0.0",
		"lts":          "v27.0.0",
		"=26":          "v26.11.2",
		"26":           "v26.11.2",
		"26.5.11":      "v26.5.11",
		"26.5":         "v26.5.11",
		"26.5.*":       "v26.5.11",
		"26.x":         "v26.11.2",
		">26":          "v27.0.0",
		">=26":         "v27.0.0",
		">26.11.2":     "v27.0.0",
		"<=26":         "v26.11.2",
		"<26":          "v24.0.0",
		"<=26.11.*":    "v26.11.2",
		"26.11.*":      "v26.11.2",
		">=20 <22":     "v20.11.9",
		">=20, <22":    "v20.11.9",
		">=26.5 <26.6": "v26.5.11",
		"20 || 24":     "v24.0.0",
		"^20":          "v20.11.9",
		"~26.5":        "v26.5.11",
		"20.11 - 22":   "v22.10.0",
		"*":            "v27.0.0",
		"!=27.0.0":     "v26.11.2",
		"22.0.0-rc.1":  "v22.0.0-rc.1",
	}
	for req, want := range cases {
		got, err := MatchVersion(installed, req)
		if err != nil {
			t.Fatalf("MatchVersion(%q): %v", req, err)
		}
		if got != want {
			t.Errorf("MatchVersion(%q) = %s, want %s", req, got, want)
		}
	}

	invalid := []string{"", ">=", "26..1", "26.*.1", ">=26 ||", "27.0.0-"}
	for _, req := range invalid {
		if _, err := MatchVersion(installed, req); err == nil {
			t.Errorf("MatchVersion(%q) expected error", req)
		}
	}

	if _, err := MatchVersion(installed, ">=99"); err == nil {
		t.Error("expected no matching version error")
	}
}

func TestMatchVersionPicksLargestPatch(t *testing.T) {
	installed := []string{"v20.11.2", "v20.11.10", "v20.11.9"}
	got, err := MatchVersion(installed, "20.11")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v20.11.10" {
		t.Errorf("got %s, want v20.11.10", got)
	}

	got, err = MatchVersion(installed, "=20")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v20.11.10" {
		t.Errorf("got %s, want v20.11.10", got)
	}
}

func TestParsePartialVersion(t *testing.T) {
	cases := []struct {
		in        string
		precision int
		major     int
		minor     int
		patch     int
		pre       string
	}{
		{"*", 0, 0, 0, 0, ""},
		{"26", 1, 26, 0, 0, ""},
		{"26.5", 2, 26, 5, 0, ""},
		{"v26.5.11", 3, 26, 5, 11, ""},
		{"26.5.x", 2, 26, 5, 0, ""},
		{"26.5.11-rc.1", 3, 26, 5, 11, "rc.1"},
	}
	for _, c := range cases {
		p, err := parsePartialVersion(c.in)
		if err != nil {
			t.Fatalf("parsePartialVersion(%q): %v", c.in, err)
		}
		if p.Precision != c.precision || p.Major != c.major || p.Minor != c.minor || p.Patch != c.patch || p.Pre != c.pre {
			t.Errorf("parsePartialVersion(%q) = %+v", c.in, p)
		}
	}
}
