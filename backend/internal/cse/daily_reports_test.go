package cse

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestParseDailyReports(t *testing.T) {
	raw, err := os.ReadFile("testdata/cse_daily_new.json")
	if err != nil {
		t.Fatal(err)
	}
	reps, err := ParseDailyReports(raw, "https://cdn.cse.lk/cmt/")
	if err != nil {
		t.Fatal(err)
	}
	// The latest report plus the five listed ones.
	if len(reps) != 6 {
		t.Fatalf("want 6 reports, got %d: %+v", len(reps), reps)
	}
	r := reps[0]
	if r.ReportDate != "2026-12-04" || r.ID != 14609 || r.FileText != "04_12_2026 Report" {
		t.Fatalf("latest %+v", r)
	}
	if r.URL != "https://cdn.cse.lk/cmt/upload_report_file/0hfAlD22TsktOS0u_4Dec2026111800GMT_1796383080683.pdf" {
		t.Fatalf("url %s", r.URL)
	}
	if r.UploadedAt.IsZero() || r.UploadedAt.Year() != 2026 {
		t.Fatalf("uploaded %v", r.UploadedAt)
	}
	if reps[5].ReportDate != "2026-11-27" {
		t.Fatalf("oldest %s", reps[5].ReportDate)
	}
	for i := 1; i < len(reps); i++ {
		if reps[i].ReportDate >= reps[i-1].ReportDate {
			t.Fatalf("not newest first at %d", i)
		}
	}
}

func TestParseDailyReportsSkipsOddEntries(t *testing.T) {
	raw := `{"reqCseDailyLatestNew":{"id":1,"path":"upload_report_file/a.pdf","file_text":"04_12_2026 Report","report_type":9},
	"reqCseDailyNew":[{"id":1,"path":"upload_report_file/a.pdf","file_text":"04_12_2026 Report","report_type":9},
	{"id":2,"path":"upload_report_file/b.pdf","file_text":"Weekly","report_type":9},
	{"id":3,"path":"upload_report_file/c.pdf","file_text":"03_12_2026 Report","report_type":4},
	{"id":4,"path":"upload_report_file/d.pdf","file_text":"02_12_2026 Report","report_type":9,"deleted":1}]}`
	reps, err := ParseDailyReports([]byte(raw), "https://x/")
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 1 || reps[0].ID != 1 {
		t.Fatalf("want only the de-duplicated latest report, got %+v", reps)
	}
}

func TestDownloadReport(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cmt/ok.pdf":
			_, _ = w.Write([]byte("%PDF-1.7 hello"))
		case "/cmt/big.pdf":
			_, _ = w.Write([]byte("%PDF-" + strings.Repeat("x", 100)))
		case "/cmt/html.pdf":
			_, _ = w.Write([]byte("<Error>NoSuchKey</Error>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient()
	c.cdnURL = srv.URL + "/cmt/"
	ctx := context.Background()
	b, err := c.DownloadReport(ctx, srv.URL+"/cmt/ok.pdf", 1024)
	if err != nil || string(b) != "%PDF-1.7 hello" {
		t.Fatalf("ok: %q %v", b, err)
	}
	if _, err := c.DownloadReport(ctx, srv.URL+"/cmt/big.pdf", 50); !errors.Is(err, ErrReportTooLarge) {
		t.Fatalf("big: want ErrReportTooLarge, got %v", err)
	}
	if _, err := c.DownloadReport(ctx, srv.URL+"/cmt/html.pdf", 1024); err == nil {
		t.Fatal("html: want an error for a non-PDF body")
	}
	if _, err := c.DownloadReport(ctx, srv.URL+"/cmt/missing.pdf", 1024); err == nil {
		t.Fatal("missing: want an http error")
	}
	if _, err := c.DownloadReport(ctx, "https://evil.example/x.pdf", 1024); err == nil {
		t.Fatal("foreign host: want a refusal")
	}
}
