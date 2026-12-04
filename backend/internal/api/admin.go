package api

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
)

// requireAdmin guards routes that change data every user shares, such as the
// candle history behind all charts. A normal or guest session is not enough:
// the caller must send the ADMIN_TOKEN value in the X-Admin-Token header. When
// ADMIN_TOKEN is unset the route is disabled.
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	want := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))
	if len(want) < 16 {
		writeError(w, http.StatusForbidden, "this route is disabled: set ADMIN_TOKEN (16+ characters) on the server to enable it")
		return false
	}
	got := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		writeError(w, http.StatusForbidden, "admin token required (X-Admin-Token header)")
		return false
	}
	return true
}
