package saweria

import (
	"errors"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestReconnectDetailReportsSafeHandshakeStatus(t *testing.T) {
	detail := reconnectDetail(&handshakeError{statusCode: 403})
	if detail != "Saweria rejected the connection (HTTP 403); retrying automatically." {
		t.Fatalf("unexpected reconnect detail: %q", detail)
	}
	if detail := reconnectDetail(errors.New("read failed")); detail != "Saweria connection was interrupted; retrying automatically." {
		t.Fatalf("unexpected generic reconnect detail: %q", detail)
	}
}

func TestParseMessageSeparatesDonationAndMediaShare(t *testing.T) {
	payload := []byte(`{"type":"donation","data":[{"id":"donation-1","donator":"Ayu","amount":"10000","currency":"IDR","message":"Spawn zombie"},{"id":"media-1","donator":"Bima","amount":25000,"message":"Play this","media":{"type":"yt","title":"Demo","url":"https://youtu.be/example"}}]}`)
	events := ParseMessage(payload, "saweria:test", time.Unix(100, 0).UTC())
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Trigger != domain.TriggerSaweriaDonation || events[0].SaweriaAmount != 10000 || events[0].User.Nickname != "Ayu" {
		t.Fatalf("unexpected donation: %+v", events[0])
	}
	if events[1].Trigger != domain.TriggerSaweriaMediaShare || events[1].MediaType != "yt" || events[1].MediaURL == "" {
		t.Fatalf("unexpected MediaShare: %+v", events[1])
	}
}

func TestParseMessageIgnoresControlReplayAndOtherProducts(t *testing.T) {
	for _, payload := range [][]byte{
		[]byte(`{"type":"queue","data":[{"target":"donation"}]}`),
		[]byte(`{"type":"donation","data":[{"id":"replay","is_replay":true}]}`),
		[]byte(`{"type":"donation","data":[{"id":"mabar","mabar":{}}]}`),
	} {
		if events := ParseMessage(payload, "saweria:test", time.Now()); len(events) != 0 {
			t.Fatalf("expected payload to be ignored, got %+v", events)
		}
	}
}
