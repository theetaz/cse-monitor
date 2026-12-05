package refdata

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestOfficeFromCompanyProfile(t *testing.T) {
	raw, err := os.ReadFile("../cse/testdata/company_profile_jkh.json")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		ReqComSumInfo []cse.CompanyProfileSummary `json:"reqComSumInfo"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || len(body.ReqComSumInfo) == 0 {
		t.Fatalf("decode: %v", err)
	}
	office := body.ReqComSumInfo[0].Office()
	if office != "117, Sir Chittampalam A Gardiner Mawatha, Colombo 02." {
		t.Fatalf("office = %q", office)
	}
	row := OfficeRow("JKH", office)
	if row.District != "Colombo" || row.Hub != "colombo" || row.Province != "Western" || row.Matched != "colombo 02" {
		t.Fatalf("row = %+v", row)
	}
	if r := OfficeRow("X", "Somewhere unknown"); r.District != "" || r.RegisteredOffice != "Somewhere unknown" {
		t.Fatalf("unknown = %+v", r)
	}
}
