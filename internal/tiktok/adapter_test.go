package tiktok

import (
	"testing"

	"LiveFlowStudio/internal/domain"
	"github.com/PirateTok/live-go/events"
	"github.com/PirateTok/live-go/helpers"
	pb "github.com/PirateTok/live-go/proto"
)

func TestNormalizeFollowPreservesProviderMetadata(t *testing.T) {
	evt := events.Event{Type: events.EventFollow, MessageID: 99, Data: &pb.WebcastSocialMessage{Common: &pb.Common{MsgId: 88}, User: &pb.User{Id: 123, UniqueId: "viewer"}}}
	normalized, ok := normalize(evt, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok {
		t.Fatal("expected event")
	}
	if normalized.Trigger != domain.TriggerFollow || normalized.ProviderMessageID != 99 || normalized.User.ID != "123" {
		t.Fatalf("unexpected normalized event: %+v", normalized)
	}
}

func TestNormalizeGiftUsesGiftStreakTracker(t *testing.T) {
	tracker := helpers.NewGiftStreakTracker()
	msg := &pb.WebcastGiftMessage{Common: &pb.Common{MsgId: 1}, GiftId: 5655, RepeatCount: 2, RepeatEnd: 1, GroupId: 10, Gift: &pb.GiftStruct{Name: "Rose", Type: 1, DiamondCount: 1}, User: &pb.User{Id: 1}}
	normalized, ok := normalize(events.Event{Type: events.EventGift, Data: msg}, "room", tracker, helpers.NewLikeAccumulator())
	if !ok {
		t.Fatal("expected gift")
	}
	if !normalized.GiftFinal || normalized.GiftName != "Rose" || normalized.GiftCoins != 2 || normalized.GiftCount != 2 {
		t.Fatalf("unexpected gift: %+v", normalized)
	}
}

func TestNormalizeViewerCount(t *testing.T) {
	msg := &pb.WebcastRoomUserSeqMessage{Common: &pb.Common{MsgId: 42}, Total: 321}
	normalized, ok := normalize(events.Event{Type: events.EventRoomUserSeq, Data: msg}, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok || normalized.Trigger != domain.TriggerViewerCount || normalized.ViewerCount != 321 {
		t.Fatalf("unexpected viewer event: %+v", normalized)
	}
}

func TestSubscriberEmoteRequiresSubscriberIdentity(t *testing.T) {
	message := &pb.WebcastEmoteChatMessage{Common: &pb.Common{MsgId: 1}, User: &pb.User{Id: 1}, EmoteList: []*pb.Emote{{EmoteId: "wave"}}}
	if _, ok := normalize(events.Event{Type: events.EventEmoteChat, Data: message}, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator()); ok {
		t.Fatal("expected non-subscriber emote to be ignored")
	}
	message.UserIdentity = &pb.UserIdentity{IsSubscriberOfAnchor: true}
	normalized, ok := normalize(events.Event{Type: events.EventEmoteChat, Data: message}, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok || normalized.EmoteID != "wave" {
		t.Fatalf("unexpected subscriber emote: %+v", normalized)
	}
}

func TestFanStickerIsNormalizedWithoutSubscriberIdentity(t *testing.T) {
	message := &pb.WebcastEmoteChatMessage{
		Common: &pb.Common{MsgId: 2}, User: &pb.User{Id: 2},
		EmoteList: []*pb.Emote{{EmoteId: "fan-sticker-1", EmoteType: pb.EmoteType_EMOTE_WITH_STICKER, Image: &pb.Image{UrlList: []string{"https://example.invalid/sticker.png"}}}},
	}
	normalized, ok := normalize(events.Event{Type: events.EventEmoteChat, Data: message}, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok || normalized.Trigger != domain.TriggerFanSticker || normalized.EmoteID != "fan-sticker-1" || normalized.EmoteImageURL == "" {
		t.Fatalf("unexpected fan sticker: %+v", normalized)
	}
}
