package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestPreferencesLanguage(t *testing.T) {
	srv := newDBServer(t)
	https := map[string]string{"X-Forwarded-Proto": "https"}

	anon := &client{t: t, srv: srv}
	if rec := anon.do("GET", "/api/v1/preferences", "", nil); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"personal":false`) || !strings.Contains(rec.Body.String(), `"language":"en"`) {
		t.Fatalf("anonymous preferences = %d %s", rec.Code, rec.Body.String())
	}
	if rec := anon.do("POST", "/api/v1/preferences", `{"language":"si"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous save = %d", rec.Code)
	}

	a := &client{t: t, srv: srv}
	if rec := a.do("POST", "/api/v1/auth/guest", "", https); rec.Code != http.StatusCreated {
		t.Fatalf("guest = %d", rec.Code)
	}
	rec := a.do("GET", "/api/v1/preferences", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"personal":true`) ||
		!strings.Contains(rec.Body.String(), `"language":"en"`) || !strings.Contains(rec.Body.String(), `"updatedAt":null`) {
		t.Fatalf("fresh preferences = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", "/api/v1/preferences", `{"language":"fr"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unsupported language = %d", rec.Code)
	}
	if rec := a.do("POST", "/api/v1/preferences", `{"language":"ta-LK"}`, nil); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"language":"ta"`) {
		t.Fatalf("save ta = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", "/api/v1/preferences", `{"language":"si"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("save si = %d", rec.Code)
	}
	rec = a.do("GET", "/api/v1/preferences", "", nil)
	if !strings.Contains(rec.Body.String(), `"language":"si"`) || strings.Contains(rec.Body.String(), `"updatedAt":null`) {
		t.Fatalf("saved preferences = %s", rec.Body.String())
	}

	// Another user's choice is separate.
	b := &client{t: t, srv: srv}
	if rec := b.do("POST", "/api/v1/auth/guest", "", https); rec.Code != http.StatusCreated {
		t.Fatalf("guest b = %d", rec.Code)
	}
	if rec := b.do("GET", "/api/v1/preferences", "", nil); !strings.Contains(rec.Body.String(), `"language":"en"`) {
		t.Fatalf("user b preferences = %s", rec.Body.String())
	}
}
