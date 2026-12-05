package macro

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestParseFREDCSV(t *testing.T) {
	raw, err := os.ReadFile("testdata/fred_dcoilbrenteu.csv")
	if err != nil {
		t.Fatal(err)
	}
	pts, err := ParseFREDCSV(raw)
	if err != nil {
		t.Fatal(err)
	}
	last := pts[len(pts)-1]
	if last.Date != "2026-12-01" || last.Value != 98.28 {
		t.Fatalf("last = %+v", last)
	}
	if pts[0].Date != "2026-10-01" || pts[0].Value != 114.82 {
		t.Fatalf("first = %+v", pts[0])
	}
	got, err := ParseFREDCSV([]byte("observation_date,DCOILBRENTEU\n2026-12-24,80.5\n2026-12-25,.\n"))
	if err != nil || len(got) != 1 {
		t.Fatalf("holiday rows must be dropped: %v %v", got, err)
	}
	if _, err := ParseFREDCSV([]byte("<html>blocked</html>")); err == nil {
		t.Error("want an error for a non-CSV body")
	}
}

func TestParseDCSNCPI(t *testing.T) {
	raw, err := os.ReadFile("testdata/dcs_ncpi_excerpt.html")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseDCSNCPI(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if r.Month != "2026-10-31" || r.Index != 225.1 || r.YoYPct != 8.5 {
		t.Fatalf("got %+v", r)
	}
	if _, err := ParseDCSNCPI("<p>nothing</p>"); err == nil {
		t.Error("want an error when the statement is missing")
	}
	neg, err := ParseDCSNCPI("NCPI for the month of February 2025 was 190.2 and the year on year inflation has reported as -0.6%")
	if err != nil || neg.YoYPct != -0.6 || neg.Month != "2025-02-28" {
		t.Fatalf("deflation print: %+v %v", neg, err)
	}
}

func TestExternalClientFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/brent":
			if r.URL.Query().Get("cosd") != "2026-11-01" {
				t.Errorf("cosd = %q", r.URL.Query().Get("cosd"))
			}
			_, _ = w.Write([]byte("observation_date,DCOILBRENTEU\n2026-11-03,95.1\n"))
		case "/ncpi":
			_, _ = w.Write([]byte("<!--NCPI for the month of October 2026 was 225.1 and the year on year inflation has reported as 8.5% -->"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewExternalClient().WithURLs(srv.URL+"/brent", srv.URL+"/ncpi")
	pts, err := c.FetchBrent(context.Background(), "2026-11-01")
	if err != nil || len(pts) != 1 || pts[0].Value != 95.1 {
		t.Fatalf("brent %v %v", pts, err)
	}
	n, err := c.FetchNCPI(context.Background())
	if err != nil || n.YoYPct != 8.5 {
		t.Fatalf("ncpi %v %v", n, err)
	}
}
