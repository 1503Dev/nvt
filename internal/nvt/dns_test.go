package nvt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseResolvConf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resolv.conf")
	content := "# comment\nnameserver 8.8.8.8\nnameserver 1.1.1.1\nnameserver 8.8.8.8\noptions edns0\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	servers := parseResolvConf(path)
	want := []string{"8.8.8.8:53", "1.1.1.1:53"}
	if len(servers) != len(want) {
		t.Fatalf("servers = %v, want %v", servers, want)
	}
	for i := range want {
		if servers[i] != want[i] {
			t.Errorf("servers[%d] = %s, want %s", i, servers[i], want[i])
		}
	}
}

func TestNormalizeDNSServer(t *testing.T) {
	cases := map[string]string{
		"8.8.8.8":              "8.8.8.8:53",
		"8.8.8.8:5353":         "8.8.8.8:5353",
		"2001:4860:4860::8888": "[2001:4860:4860::8888]:53",
	}
	for in, want := range cases {
		if got := normalizeDNSServer(in); got != want {
			t.Errorf("normalizeDNSServer(%q) = %q, want %q", in, got, want)
		}
	}
}
