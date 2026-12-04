package api

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

// proxyTrust controls whether X-Forwarded-* headers are believed.
// TRUST_PROXY_HEADERS: "auto" (default) trusts them only when the direct peer
// is a loopback or private address (a reverse proxy on the same host or
// network), "true" always, "false" never.
func proxyTrust(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_PROXY_HEADERS"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	peer := peerAddr(r)
	return peer.IsValid() && !netguard.IsPublicAddr(peer)
}

func peerAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}

// clientIP returns the address used for rate limiting. Behind trusted
// proxies it walks X-Forwarded-For from the right (the entries our own
// proxies appended) and returns the first public address; when every hop is
// private (LAN or tailnet users) it returns the left-most entry.
func clientIP(r *http.Request) string {
	if proxyTrust(r) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			var valid []netip.Addr
			for _, p := range parts {
				if a, err := netip.ParseAddr(strings.TrimSpace(p)); err == nil {
					valid = append(valid, a.Unmap())
				}
			}
			for i := len(valid) - 1; i >= 0; i-- {
				if netguard.IsPublicAddr(valid[i]) {
					return valid[i].String()
				}
			}
			if len(valid) > 0 {
				return valid[0].String()
			}
		}
		if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
			if a, err := netip.ParseAddr(xr); err == nil {
				return a.Unmap().String()
			}
		}
	}
	if a := peerAddr(r); a.IsValid() {
		return a.String()
	}
	return r.RemoteAddr
}

// requestIsHTTPS reports whether the browser reached us over HTTPS, either
// directly or through a trusted TLS-terminating proxy. COOKIE_SECURE=true
// forces Secure cookies; COOKIE_SECURE=false disables them.
func requestIsHTTPS(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	if r.TLS != nil {
		return true
	}
	if proxyTrust(r) {
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			first := strings.TrimSpace(strings.Split(proto, ",")[0])
			if strings.EqualFold(first, "https") {
				return true
			}
		}
		if strings.Contains(strings.ToLower(r.Header.Get("Forwarded")), "proto=https") {
			return true
		}
	}
	// A browser only sends an https Origin/Referer from an https page, and
	// only such a page can use a Secure cookie anyway.
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Origin")), "https://") {
		return true
	}
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Referer")), "https://") {
		return true
	}
	return false
}

// originAllowed is a CSRF defence-in-depth check for cookie-authenticated
// writes (session cookies are already SameSite=Lax). Requests without an
// Origin header (curl, the TUI) are allowed; browser requests must come from
// the same host name, FRONTEND_URL, or an ALLOWED_ORIGINS entry.
func originAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	ou, err := url.Parse(origin)
	if err != nil || ou.Hostname() == "" {
		return false
	}
	oh := strings.ToLower(ou.Hostname())
	hosts := []string{r.Host}
	if proxyTrust(r) {
		if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
			hosts = append(hosts, strings.Split(fh, ",")...)
		}
	}
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if hn, _, err := net.SplitHostPort(h); err == nil {
			h = hn
		}
		if strings.EqualFold(strings.Trim(h, "[]"), oh) {
			return true
		}
	}
	allowed := []string{strings.TrimSpace(os.Getenv("FRONTEND_URL")), "http://localhost:5180"}
	allowed = append(allowed, strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",")...)
	for _, a := range allowed {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if au, err := url.Parse(a); err == nil && strings.EqualFold(au.Hostname(), oh) {
			return true
		}
	}
	return false
}
