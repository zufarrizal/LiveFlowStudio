package http

import "testing"

func TestRoomStatCountSupportsTikTokResponseVariants(t *testing.T) {
	for _, test := range []struct {
		name          string
		direct, stats int64
		want          int64
	}{
		{name: "direct field", direct: 12_345, want: 12_345},
		{name: "nested stats field", stats: 54_321, want: 54_321},
		{name: "newest nonzero value", direct: 12_345, stats: 54_321, want: 54_321},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := roomStatCount(test.direct, test.stats); got != test.want {
				t.Fatalf("roomStatCount(%d, %d)=%d, want %d", test.direct, test.stats, got, test.want)
			}
		})
	}
}
