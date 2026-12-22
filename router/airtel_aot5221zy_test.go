package router

import "testing"

func TestAirtelTimer(t *testing.T) {
	for asked, want := range map[int]int{0: 0, 5: 30, 30: 30, 90: 180, 361: 1440, 1440: 1440, 1441: 0} {
		if got := airtelTimer(asked); got != want {
			t.Errorf("airtelTimer(%d) = %d, want %d", asked, got, want)
		}
	}
}
