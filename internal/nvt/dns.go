//go:build !shim

package nvt

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	dnsFallbackOnce sync.Once
	dnsFallback     *net.Resolver
)

// newHTTPClient returns an HTTP client that falls back to the nameservers in
// the Termux/Unix resolv.conf when the system resolver cannot be used. This
// matters for statically linked binaries running in Termux: Go's pure resolver
// looks for /etc/resolv.conf, which does not exist on Android, and otherwise
// tries the unusable [::1]:53.
func newHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = activeProxy.dialContext
	if activeProxy.httpURL != nil {
		transport.Proxy = http.ProxyURL(activeProxy.httpURL)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func resilientDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := dialer.DialContext(ctx, network, address)
	if err == nil {
		return conn, nil
	}

	// Only retry name-resolution failures. Connection failures must be
	// reported as-is.
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) {
		return nil, err
	}

	host, port, splitErr := net.SplitHostPort(address)
	if splitErr != nil {
		return nil, err
	}
	ips, lookupErr := fallbackLookupHost(ctx, host)
	if lookupErr != nil {
		return nil, fmt.Errorf("%w (%s: %v)", err, T("dns.fallback.dns.also.failed"), lookupErr)
	}

	var lastErr error
	for _, ip := range ips {
		target := net.JoinHostPort(ip, port)
		c, dialErr := dialer.DialContext(ctx, network, target)
		if dialErr == nil {
			return c, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, err
}

func fallbackLookupHost(ctx context.Context, host string) ([]string, error) {
	initDNSFallback()
	return dnsFallback.LookupHost(ctx, host)
}

func initDNSFallback() {
	dnsFallbackOnce.Do(func() {
		servers := dnsServersFromConfig()
		if len(servers) == 0 {
			// Last-resort public resolvers. IPv4 addresses avoid the broken
			// IPv6 loopback resolver used by Android's static binaries.
			servers = []string{"8.8.8.8:53", "1.1.1.1:53", "9.9.9.9:53"}
		}
		dnsFallback = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var lastErr error
				for _, server := range servers {
					dialer := &net.Dialer{Timeout: 5 * time.Second}
					conn, err := dialer.DialContext(ctx, network, server)
					if err == nil {
						return conn, nil
					}
					lastErr = err
				}
				if lastErr == nil {
					lastErr = fmt.Errorf("%s", T("dns.no.dns.server.is.available"))
				}
				return nil, lastErr
			},
		}
	})
}

// dnsServersFromConfig reads the first resolv.conf that contains nameservers.
// On Termux, /etc/resolv.conf is absent but $PREFIX/etc/resolv.conf exists.
func dnsServersFromConfig() []string {
	paths := []string{"/etc/resolv.conf"}
	if prefix := os.Getenv("PREFIX"); prefix != "" {
		paths = append(paths, filepath.Join(prefix, "etc", "resolv.conf"))
	}
	paths = append(paths, "/system/etc/resolv.conf")

	for _, path := range paths {
		servers := parseResolvConf(path)
		if len(servers) > 0 {
			return servers
		}
	}
	return nil
}

func parseResolvConf(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var servers []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		server := normalizeDNSServer(fields[1])
		if server == "" || seen[server] {
			continue
		}
		seen[server] = true
		servers = append(servers, server)
		if len(servers) >= 3 {
			break
		}
	}
	return servers
}

func normalizeDNSServer(server string) string {
	server = strings.TrimSpace(server)
	if server == "" {
		return ""
	}
	// Already host:port (IPv4 or bracketed IPv6).
	if _, _, err := net.SplitHostPort(server); err == nil {
		return server
	}
	if strings.Contains(server, ":") {
		return net.JoinHostPort(strings.Trim(server, "[]"), "53")
	}
	return net.JoinHostPort(server, "53")
}
