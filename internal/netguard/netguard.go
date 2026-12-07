package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"code.dny.dev/ssrf"
)

// ErrBlocked indicates an outbound network request was blocked by SSRF policy.
var ErrBlocked = errors.New("outbound request blocked by SSRF protection")

// AllowPrivateFunc dynamically determines whether private/LAN targets are permitted.
type AllowPrivateFunc func() bool

// Guard wraps code.dny.dev/ssrf to enforce socket-level SSRF protection across HTTP, TCP, TLS, and IMAP.
type Guard struct {
	guardian     *ssrf.Guardian
	allowPrivate AllowPrivateFunc
}

// New creates a socket-level SSRF guard allowing any port on public IPv4/IPv6 while blocking
// loopback, RFC1918 private networks, link-local (169.254/fe80), CGNAT, and IPv6 ULA unless allowPrivate returns true.
func New(allowPrivate AllowPrivateFunc) *Guard {
	g := ssrf.New(
		ssrf.WithAnyPort(),
		ssrf.WithNetworks("tcp4", "tcp6"),
	)
	return &Guard{
		guardian:     g,
		allowPrivate: allowPrivate,
	}
}

func (g *Guard) isPrivateAllowed() bool {
	return g.allowPrivate != nil && g.allowPrivate()
}

func (g *Guard) controlFunc() func(network, address string, c syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		if g.isPrivateAllowed() {
			return nil
		}
		if err := g.guardian.Safe(network, address, c); err != nil {
			return fmt.Errorf("%w: %v", ErrBlocked, err)
		}
		return nil
	}
}

// Dialer returns a net.Dialer armed with socket-level SSRF protection.
func (g *Guard) Dialer(timeout time.Duration) *net.Dialer {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &net.Dialer{
		Timeout: timeout,
		Control: g.controlFunc(),
	}
}

// DialContext connects to network/address using the SSRF-guarded dialer.
func (g *Guard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return g.Dialer(10 * time.Second).DialContext(ctx, network, address)
}

// HTTPClient returns an *http.Client whose transport enforces SSRF checks on the initial connection and every redirect hop.
func (g *Guard) HTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialer := g.Dialer(timeout)
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          32,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// ValidateTarget resolves hostOrURL and verifies all resolved IPs against the SSRF policy before saving or probing.
func (g *Guard) ValidateTarget(ctx context.Context, hostOrURL string) error {
	if g.isPrivateAllowed() {
		return nil
	}
	target := strings.TrimSpace(hostOrURL)
	if target == "" {
		return fmt.Errorf("%w: empty target", ErrBlocked)
	}

	host := target
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil {
			return fmt.Errorf("%w: invalid URL %q", ErrBlocked, target)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("%w: unsupported URL scheme %q", ErrBlocked, u.Scheme)
		}
		host = u.Hostname()
	} else if h, _, err := net.SplitHostPort(target); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return fmt.Errorf("%w: missing hostname", ErrBlocked)
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return fmt.Errorf("%w: localhost is prohibited", ErrBlocked)
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		return checkAddrPublic(ip)
	}

	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return fmt.Errorf("resolve host %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("no IP addresses resolved for %q", host)
	}
	for _, ip := range addrs {
		if err := checkAddrPublic(ip); err != nil {
			return err
		}
	}
	return nil
}

func checkAddrPublic(addr netip.Addr) error {
	ip := addr.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return fmt.Errorf("%w: non-public IP address %s", ErrBlocked, ip.String())
	}
	for _, p := range ssrf.IPv4DeniedPrefixes {
		if ip.Is4() && p.Contains(ip) {
			return fmt.Errorf("%w: denied IPv4 range %s (%s)", ErrBlocked, ip.String(), p.String())
		}
	}
	for _, p := range ssrf.IPv6DeniedPrefixes {
		if ip.Is6() && p.Contains(ip) {
			return fmt.Errorf("%w: denied IPv6 range %s (%s)", ErrBlocked, ip.String(), p.String())
		}
	}
	return nil
}
