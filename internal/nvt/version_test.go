package nvt

import "testing"

func TestNormalizeVersion(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"22":        "v22",
		"v22.1.0":   "v22.1.0",
		"V22.1.0":   "v22.1.0",
		" 20.11.1 ": "v20.11.1",
	}
	for in, want := range cases {
		if got := NormalizeVersion(in); got != want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v22.1.0", "v22.1.1", -1},
		{"v22.2.0", "v22.1.9", 1},
		{"v9.0.0", "v10.0.0", -1},
		{"v20.0.0", "v20.0.0", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestMatchVersion(t *testing.T) {
	installed := []string{"v20.11.0", "v22.1.0", "v22.10.0", "v18.19.1"}

	cases := map[string]string{
		"latest":   "v22.10.0",
		"v22":      "v22.10.0",
		"22.1":     "v22.1.0",
		"18":       "v18.19.1",
		"v20.11.0": "v20.11.0",
	}
	for req, want := range cases {
		got, err := MatchVersion(installed, req)
		if err != nil {
			t.Fatalf("MatchVersion(%q) error: %v", req, err)
		}
		if got != want {
			t.Errorf("MatchVersion(%q) = %q, want %q", req, got, want)
		}
	}

	if _, err := MatchVersion(installed, "v16"); err == nil {
		t.Error("expected error for missing version")
	}
}

func TestIsFullVersion(t *testing.T) {
	full := []string{"v22.1.0", "22.1.0", "0.0.1"}
	partial := []string{"22", "22.1", "latest", "v22.", ""}
	for _, v := range full {
		if !IsFullVersion(v) {
			t.Errorf("IsFullVersion(%q) = false, want true", v)
		}
	}
	for _, v := range partial {
		if IsFullVersion(v) {
			t.Errorf("IsFullVersion(%q) = true, want false", v)
		}
	}
}
