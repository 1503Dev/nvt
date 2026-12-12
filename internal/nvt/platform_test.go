package nvt

import "testing"

func TestDistributionFor(t *testing.T) {
	cases := []struct {
		version string
		goos    string
		goarch  string
		want    string
	}{
		{"v22.1.0", "linux", "amd64", "node-v22.1.0-linux-x64.tar.gz"},
		{"v22.1.0", "linux", "arm64", "node-v22.1.0-linux-arm64.tar.gz"},
		{"v22.1.0", "windows", "amd64", "node-v22.1.0-win-x64.zip"},
		{"v22.1.0", "windows", "386", "node-v22.1.0-win-x86.zip"},
		{"v22.1.0", "darwin", "arm64", "node-v22.1.0-darwin-arm64.tar.gz"},
	}
	for _, c := range cases {
		got, err := distributionFor(c.version, c.goos, c.goarch)
		if err != nil {
			t.Fatalf("distributionFor(%s, %s): %v", c.goos, c.goarch, err)
		}
		if got.FileName != c.want {
			t.Errorf("distributionFor(%s, %s) = %s, want %s", c.goos, c.goarch, got.FileName, c.want)
		}
	}

	if _, err := distributionFor("v22.1.0", "plan9", "amd64"); err == nil {
		t.Error("expected error for unsupported OS")
	}
	if _, err := distributionFor("v22.1.0", "linux", "mips"); err == nil {
		t.Error("expected error for unsupported arch")
	}
}
