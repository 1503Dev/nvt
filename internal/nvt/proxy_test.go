package nvt

import "testing"

func TestParseHTTPProxyURL(t *testing.T) {
	u, err := parseHTTPProxyURL("127.0.0.1:7890")
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "http" || u.Host != "127.0.0.1:7890" {
		t.Errorf("unexpected URL: %s", u)
	}

	u, err = parseHTTPProxyURL("https://proxy.example:8443")
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "proxy.example:8443" {
		t.Errorf("unexpected URL: %s", u)
	}

	if _, err := parseHTTPProxyURL("socks5://127.0.0.1:1080"); err == nil {
		t.Error("expected error for unsupported scheme")
	}
	if _, err := parseHTTPProxyURL("http://"); err == nil {
		t.Error("expected error for missing host")
	}
}

func TestParseSocks5ProxyURL(t *testing.T) {
	addr, auth, err := parseSocks5ProxyURL("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if addr != "127.0.0.1:1080" || auth != nil {
		t.Errorf("addr = %s, auth = %v", addr, auth)
	}

	addr, auth, err = parseSocks5ProxyURL("socks5://user:pass@127.0.0.1:1081")
	if err != nil {
		t.Fatal(err)
	}
	if addr != "127.0.0.1:1081" {
		t.Errorf("addr = %s", addr)
	}
	if auth == nil || auth.User != "user" || auth.Password != "pass" {
		t.Errorf("auth = %+v", auth)
	}

	if _, _, err := parseSocks5ProxyURL("http://127.0.0.1:8080"); err == nil {
		t.Error("expected error for unsupported scheme")
	}
}

func TestConfigureProxy(t *testing.T) {
	old := activeProxy
	defer func() { activeProxy = old }()

	t.Setenv("NVT_PROXY", "")
	t.Setenv("ALL_PROXY", "")

	if err := ConfigureProxy("http://127.0.0.1:7890"); err != nil {
		t.Fatal(err)
	}
	if activeProxy.httpURL == nil || activeProxy.httpURL.Host != "127.0.0.1:7890" {
		t.Errorf("http proxy = %+v", activeProxy.httpURL)
	}
	if activeProxy.socks5Addr != "" {
		t.Errorf("socks5 addr = %s", activeProxy.socks5Addr)
	}

	if err := ConfigureProxy("socks5://127.0.0.1:7891"); err != nil {
		t.Fatal(err)
	}
	if activeProxy.socks5Addr != "127.0.0.1:7891" || activeProxy.httpURL != nil {
		t.Errorf("socks5 proxy = %+v", activeProxy)
	}

	if err := ConfigureProxy("socks5h://127.0.0.1:7892"); err != nil {
		t.Fatal(err)
	}
	if activeProxy.socks5Addr != "127.0.0.1:7892" {
		t.Errorf("socks5h proxy = %+v", activeProxy)
	}

	// A bare address is treated as an HTTP proxy.
	if err := ConfigureProxy("127.0.0.1:7893"); err != nil {
		t.Fatal(err)
	}
	if activeProxy.httpURL == nil || activeProxy.httpURL.Host != "127.0.0.1:7893" {
		t.Errorf("bare proxy = %+v", activeProxy.httpURL)
	}

	if err := ConfigureProxy("ftp://127.0.0.1:1"); err == nil {
		t.Error("expected unsupported scheme error")
	}
	if err := ConfigureProxy("http://"); err == nil {
		t.Error("expected invalid proxy error")
	}

	t.Setenv("NVT_PROXY", "socks5://127.0.0.1:1082")
	if err := ConfigureProxy(""); err != nil {
		t.Fatal(err)
	}
	if activeProxy.socks5Addr != "127.0.0.1:1082" {
		t.Errorf("env proxy = %+v", activeProxy)
	}

	t.Setenv("NVT_PROXY", "")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1083")
	if err := ConfigureProxy(""); err != nil {
		t.Fatal(err)
	}
	if activeProxy.socks5Addr != "127.0.0.1:1083" {
		t.Errorf("ALL_PROXY socks5 = %+v", activeProxy)
	}
}
