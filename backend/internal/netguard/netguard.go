// Package netguard protects outbound HTTP requests whose destination is chosen
// by a user (alert webhooks, bring-your-own-key LLM base URLs) against
// server-side request forgery. It rejects loopback, private, link-local,
// carrier-grade NAT, multicast and other non-public addresses, and it checks
// the address actually dialled, so DNS rebinding and redirects to internal
// hosts are blocked as well.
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
)

// ErrBlockedAddress is returned when a destination resolves to a non-public address.
var ErrBlockedAddress = errors.New("destination address is not a public internet address")

var blockedPrefixes = mustPrefixes(
	"0.0.0.0/8",       // "this" network
	"10.0.0.0/8",      // RFC 1918
	"100.64.0.0/10",   // carrier-grade NAT (also Tailscale)
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local, cloud metadata
	"172.16.0.0/12",   // RFC 1918
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // TEST-NET-1
	"192.88.99.0/24",  // 6to4 relay anycast
	"192.168.0.0/16",  // RFC 1918
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // TEST-NET-2
	"203.0.113.0/24",  // TEST-NET-3
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved, broadcast
	"::/128",          // unspecified
	"::1/128",         // loopback
	"64:ff9b:1::/48",  // local-use NAT64
	"100::/64",        // discard
	"2001:db8::/32",   // documentation
	"fc00::/7",        // unique local
	"fe80::/10",       // link-local
	"ff00::/8",        // multicast
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// IsPublicAddr reports whether addr is a globally routable unicast address.
func IsPublicAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() ||
		addr.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

// IsPublicIP is IsPublicAddr for a net.IP.
func IsPublicIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	return IsPublicAddr(addr)
}

// Options controls which destinations are acceptable.
type Options struct {
	// AllowPrivate permits loopback and private destinations (for example a
	// local Ollama server). It must only be set from operator configuration.
	AllowPrivate bool
	// AllowHTTP permits plain http:// URLs. https:// is always allowed.
	AllowHTTP bool
	// AllowedHosts, when non-empty, restricts destinations to these host
	// names (exact match or a subdomain of an entry).
	AllowedHosts []string
}

// HostAllowed reports whether host matches an allowlist entry exactly or as a subdomain.
func HostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(a, ".")))
		if a == "" {
			continue
		}
		if host == a || strings.HasSuffix(host, "."+a) {
			return true
		}
	}
	return false
}

// ValidateURL checks the syntax, scheme, host allowlist and (when the host is
// an IP literal or a well-known local name) the address of a user-supplied URL.
// It does not resolve DNS; use ResolveCheck or a guarded client for that.
func ValidateURL(raw string, opt Options) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("url is empty")
	}
	if len(raw) > 2048 {
		return nil, errors.New("url is too long")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !opt.AllowHTTP && !opt.AllowPrivate {
			return nil, errors.New("url must use https")
		}
	default:
		return nil, errors.New("url must use http or https")
	}
	if u.User != nil {
		return nil, errors.New("url must not contain credentials")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("url has no host")
	}
	if len(opt.AllowedHosts) > 0 && !HostAllowed(host, opt.AllowedHosts) {
		return nil, fmt.Errorf("host %q is not in the allowlist", host)
	}
	if opt.AllowPrivate {
		return u, nil
	}
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".local") || strings.HasSuffix(lower, ".internal") ||
		strings.HasSuffix(lower, ".ts.net") || !strings.Contains(lower, ".") && net.ParseIP(lower) == nil {
		return nil, fmt.Errorf("host %q is a local or internal name: %w", host, ErrBlockedAddress)
	}
	if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil && !IsPublicAddr(addr) {
		return nil, fmt.Errorf("host %s: %w", host, ErrBlockedAddress)
	}
	return u, nil
}

// ResolveCheck resolves host and fails if any resulting address is not public.
func ResolveCheck(ctx context.Context, host string) error {
	if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		if !IsPublicAddr(addr) {
			return ErrBlockedAddress
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("resolve %s: no addresses", host)
	}
	for _, a := range addrs {
		if !IsPublicAddr(a) {
			return fmt.Errorf("host %s resolves to %s: %w", host, a, ErrBlockedAddress)
		}
	}
	return nil
}

// dialControl runs after DNS resolution, immediately before connect, so it sees
// the exact address being dialled.
func dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("unexpected dial address %q", address)
	}
	if !IsPublicAddr(addr) {
		return fmt.Errorf("dial %s: %w", address, ErrBlockedAddress)
	}
	return nil
}

// NewClient returns an HTTP client for user-chosen destinations. Unless
// allowPrivate is set, every dialled address must be public. Environment
// proxies are ignored so the check applies to the real destination, and at
// most three redirects are followed (each one re-checked at dial time).
func NewClient(timeout time.Duration, allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	if !allowPrivate {
		dialer.Control = dialControl
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
				return errors.New("redirect to unsupported scheme")
			}
			return nil
		},
	}
}
