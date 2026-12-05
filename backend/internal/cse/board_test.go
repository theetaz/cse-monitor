package cse

import (
	"os"
	"testing"
)

func TestParseBoardFromProfile(t *testing.T) {
	raw, err := os.ReadFile("testdata/company_profile_HAYL.N0000.json")
	if err != nil {
		t.Fatal(err)
	}
	board, err := ParseBoard(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(board) != 11 {
		t.Fatalf("want 11 directors, got %d", len(board))
	}
	first := board[0]
	if first.Name != "S.C. Ganegoda" || first.Role != "Executive Director" || first.DirectorID != 3784 {
		t.Fatalf("first: %+v", first)
	}
	for _, b := range board {
		if b.Name == "" || b.Role == "" {
			t.Fatalf("incomplete member %+v", b)
		}
	}
}
