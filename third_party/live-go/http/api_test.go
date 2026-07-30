package http

import (
	"net/http"
	"testing"
	"time"
)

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

func TestParseRetryAfterSupportsSecondsAndHTTPDate(t *testing.T) {
	if got := parseRetryAfter("45"); got != 45*time.Second {
		t.Fatalf("seconds Retry-After=%s want=45s", got)
	}
	future := time.Now().Add(2 * time.Minute).UTC().Truncate(time.Second)
	got := parseRetryAfter(future.Format(http.TimeFormat))
	if got < 119*time.Second || got > 2*time.Minute {
		t.Fatalf("date Retry-After=%s want approximately 2m", got)
	}
	if got := parseRetryAfter("invalid"); got != 0 {
		t.Fatalf("invalid Retry-After=%s want=0", got)
	}
}
