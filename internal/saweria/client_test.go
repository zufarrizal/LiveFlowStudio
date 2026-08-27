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
	if events[0].Trigger != domain.TriggerSaweriaDonation || events[0].SaweriaAmount != 10000 || events[0].SaweriaCurrency != "IDR" || events[0].User.Nickname != "Ayu" || events[0].Comment != "Spawn zombie" {
		t.Fatalf("unexpected donation: %+v", events[0])
	}
	if events[1].Trigger != domain.TriggerSaweriaMediaShare || events[1].MediaType != "yt" || events[1].MediaURL == "" {
		t.Fatalf("unexpected MediaShare: %+v", events[1])
	}
}

func TestParseMessageKeepsSaweriaDashboardAlertTestAsDonation(t *testing.T) {
	payload := []byte(`{"type":"donation","data":[{"amount":"69420","donator":"Someguy","message":"THIS IS A FAKE MESSAGE! HAVE A GOOD ONE","media":{"src":["https://example.com/alert.webp","https://example.com/alert.gif"],"tag":"picture"}}]}`)
	events := ParseMessage(payload, "saweria:test", time.Unix(100, 0).UTC())
	if len(events) != 1 {
		t.Fatalf("expected 1 Saweria Alert test event, got %d", len(events))
	}
	if events[0].Trigger != domain.TriggerSaweriaDonation {
		t.Fatalf("Saweria Alert artwork was misclassified as MediaShare: %+v", events[0])
	}
	if events[0].SaweriaAmount != 69420 || events[0].User.Nickname != "Someguy" {
		t.Fatalf("unexpected Saweria Alert test event: %+v", events[0])
	}
	repeated := ParseMessage(payload, "saweria:test", time.Unix(101, 0).UTC())
	if len(repeated) != 1 {
		t.Fatalf("expected repeated Saweria Alert test event, got %d", len(repeated))
	}
	if events[0].ProviderEventID == repeated[0].ProviderEventID {
		t.Fatalf("repeated no-ID Saweria dashboard tests must remain independently executable")
	}
}

func TestParseMessageKeepsSaweriaDashboardMediaShareTestAsMediaShare(t *testing.T) {
	payload := []byte(`{"type":"donation","data":[{"amount":"69420","donator":"Someguy","message":"THIS IS A FAKE MESSAGE! HAVE A GOOD ONE","media":{"end":10,"id":"RRKPkwBkz_0","start":0,"type":"yt"}}]}`)
	events := ParseMessage(payload, "saweria:test", time.Unix(100, 0).UTC())
	if len(events) != 1 {
		t.Fatalf("expected 1 Saweria MediaShare test event, got %d", len(events))
	}
	if events[0].Trigger != domain.TriggerSaweriaMediaShare || events[0].MediaType != "yt" {
		t.Fatalf("Saweria MediaShare test was not classified correctly: %+v", events[0])
	}
	if events[0].MediaURL != "https://www.youtube.com/watch?v=RRKPkwBkz_0" {
		t.Fatalf("MediaShare URL = %q, want canonical YouTube URL", events[0].MediaURL)
	}
}

func TestMediaURLPrefersExplicitURLOverYouTubeID(t *testing.T) {
	media := map[string]interface{}{
		"type": "yt",
		"id":   "RRKPkwBkz_0",
		"url":  "https://youtu.be/explicit-url",
	}
	if got := mediaURL(media); got != "https://youtu.be/explicit-url" {
		t.Fatalf("mediaURL() = %q, want explicit payload URL", got)
	}
}

func TestMediaURLRejectsUnsafeYouTubeID(t *testing.T) {
	media := map[string]interface{}{
		"type": "yt",
		"id":   "RRKPkwBkz_0&list=malicious",
	}
	if got := mediaURL(media); got != "" {
		t.Fatalf("mediaURL() = %q, want unsafe media ID rejected", got)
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
