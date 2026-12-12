//go:build !shim

package nvt

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/proxy"
)

type proxySettings struct {
	httpURL    *url.URL
	socks5Addr string
	socks5Auth *proxy.Auth
}

var activeProxy proxySettings

// ConfigureProxy applies the proxy for this process. The protocol prefix of
// proxyAddr selects the proxy type:
//
//	http://  https://     HTTP(S) proxy
//	socks5:// socks5h://  SOCKS5 proxy
//
// A bare host:port is treated as an HTTP proxy. When proxyAddr is empty,
// NVT_PROXY is used, then ALL_PROXY if it is a SOCKS5 URL. Standard
// HTTPS_PROXY/HTTP_PROXY handling is left to net/http.
func ConfigureProxy(proxyAddr string) error {
	proxyAddr = strings.TrimSpace(proxyAddr)
	if proxyAddr == "" {
		proxyAddr = strings.TrimSpace(os.Getenv("NVT_PROXY"))
	}
	if proxyAddr == "" {
		if all := strings.TrimSpace(os.Getenv("ALL_PROXY")); isSocks5URL(all) {
			proxyAddr = all
		}
	}

	var settings proxySettings
	if proxyAddr != "" {
		switch proxyScheme(proxyAddr) {
		case "http", "https":
			u, err := parseHTTPProxyURL(proxyAddr)
			if err != nil {
				return fmt.Errorf("%s", T("proxy.invalid", proxyAddr, err))
			}
			settings.httpURL = u
		case "socks5", "socks5h":
			addr, auth, err := parseSocks5ProxyURL(proxyAddr)
			if err != nil {
				return fmt.Errorf("%s", T("proxy.invalid", proxyAddr, err))
			}
			settings.socks5Addr = addr
			settings.socks5Auth = auth
		default:
			return fmt.Errorf("%s", T("proxy.invalid", proxyAddr, fmt.Errorf("unsupported scheme %q (use http, https, socks5 or socks5h)", proxyScheme(proxyAddr))))
		}
	}

	activeProxy = settings
	return nil
}

func proxyScheme(raw string) string {
	if i := strings.Index(raw, "://"); i >= 0 {
		return strings.ToLower(raw[:i])
	}
	return "http"
}

func isSocks5URL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "socks5://") || strings.HasPrefix(lower, "socks5h://")
}

func parseHTTPProxyURL(raw string) (*url.URL, error) {
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing host")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u, nil
	default:
		return nil, fmt.Errorf("unsupported scheme %q (use http or https)", u.Scheme)
	}
}

func parseSocks5ProxyURL(raw string) (string, *proxy.Auth, error) {
	if !strings.Contains(raw, "://") {
		raw = "socks5://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", nil, err
	}
	if u.Hostname() == "" {
		return "", nil, fmt.Errorf("missing host")
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
	default:
		return "", nil, fmt.Errorf("unsupported scheme %q (use socks5)", u.Scheme)
	}

	port := u.Port()
	if port == "" {
		port = "1080"
	}
	addr := net.JoinHostPort(u.Hostname(), port)

	var auth *proxy.Auth
	if u.User != nil {
		password, _ := u.User.Password()
		auth = &proxy.Auth{User: u.User.Username(), Password: password}
	}
	return addr, auth, nil
}

func (p proxySettings) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if p.socks5Addr == "" {
		return resilientDialContext(ctx, network, address)
	}

	dialer, err := proxy.SOCKS5("tcp", p.socks5Addr, p.socks5Auth, proxy.Direct)
	if err != nil {
		return nil, err
	}
	if contextDialer, ok := dialer.(proxy.ContextDialer); ok {
		return contextDialer.DialContext(ctx, network, address)
	}
	return dialer.Dial(network, address)
}
