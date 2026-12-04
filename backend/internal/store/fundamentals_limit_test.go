package store

import "testing"

func TestClampSyncLimit(t *testing.T) {
	for in, want := range map[int]int{0: 20, -3: 20, 5: 5, 40: 40, 45: 45, 60: 60, 500: MaxFundamentalsSyncLimit} {
		if got := clampSyncLimit(in); got != want {
			t.Errorf("clampSyncLimit(%d) = %d, want %d", in, got, want)
		}
	}
}
