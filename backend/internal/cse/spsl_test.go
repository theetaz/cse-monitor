package cse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestSPSL20ConstituentsFromSample(t *testing.T) {
	raw, err := os.ReadFile("testdata/spsl.json")
	if err != nil {
		t.Fatal(err)
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	c := NewClient()
	c.baseURL = srv.URL + "/"
	got, err := c.SPSL20Constituents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/spsl" {
		t.Fatalf("path %s", path)
	}
	// The December 2026 sample lists 20 companies over 23 share lines.
	if len(got) != 23 {
		t.Fatalf("got %d constituents", len(got))
	}
	want := map[string]bool{"AEL.N0000": false, "COMB.N0000": false, "CIC.X0000": false}
	for _, c := range got {
		if _, ok := want[c.Symbol]; ok {
			want[c.Symbol] = true
		}
	}
	for s, ok := range want {
		if !ok {
			t.Fatalf("%s missing", s)
		}
	}
}

func TestSPSL20ConstituentsEmptyIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"reqSNPIndices":[]}`))
	}))
	defer srv.Close()
	c := NewClient()
	c.baseURL = srv.URL + "/"
	if _, err := c.SPSL20Constituents(context.Background()); err == nil {
		t.Fatal("expected an error for an empty basket")
	}
}
