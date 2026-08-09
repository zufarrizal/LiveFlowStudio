package monitor

import (
	"strings"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestAddRedactsSensitiveDetailBeforeStorageAndPublish(t *testing.T) {
	var published string
	actual := New(5, func(item domain.MonitorItem) { published = item.Detail })
	actual.Add("network", "Request failed", "Get https://private.example/path?access_token=secret Bearer eyJabc.def.ghi", "warning")
	items := actual.List()
	if len(items) != 1 {
		t.Fatalf("items=%d, want 1", len(items))
	}
	for _, detail := range []string{items[0].Detail, published} {
		if strings.Contains(detail, "private.example") || strings.Contains(detail, "secret") || strings.Contains(detail, "eyJabc") {
			t.Fatalf("monitor exposed sensitive detail: %s", detail)
		}
	}
}
