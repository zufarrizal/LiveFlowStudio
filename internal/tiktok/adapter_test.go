package tiktok

import (
	"context"
	"errors"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/PirateTok/live-go/events"
	"github.com/PirateTok/live-go/helpers"
	livehttp "github.com/PirateTok/live-go/http"
	pb "github.com/PirateTok/live-go/proto"
)

func TestNormalizeFollowPreservesProviderMetadata(t *testing.T) {
	evt := events.Event{Type: events.EventFollow, MessageID: 99, Data: &pb.WebcastSocialMessage{Common: &pb.Common{MsgId: 88}, User: &pb.User{Id: 123, UniqueId: "viewer"}, FollowCount: 42, ShareCount: 17}}
	normalized, ok := normalize(evt, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok {
		t.Fatal("expected event")
	}
	if normalized.Trigger != domain.TriggerFollow || normalized.ProviderMessageID != 99 || normalized.User.ID != "123" || normalized.FollowTotal != 42 || normalized.ShareTotal != 17 {
		t.Fatalf("unexpected normalized event: %+v", normalized)
	}
}

func TestNormalizeLikePreservesActualRoomTotal(t *testing.T) {
	likes := helpers.NewLikeAccumulator()
	first, ok := normalize(events.Event{Type: events.EventLike, Data: &pb.WebcastLikeMessage{Count: 12, Total: 540}}, "room", helpers.NewGiftStreakTracker(), likes)
	if !ok || first.LikeCount != 12 || first.LikeTotal != 540 {
		t.Fatalf("unexpected first like event: %+v", first)
	}
	second, ok := normalize(events.Event{Type: events.EventLike, Data: &pb.WebcastLikeMessage{Count: 8, Total: 530}}, "room", helpers.NewGiftStreakTracker(), likes)
	if !ok || second.LikeCount != 8 || second.LikeTotal != 540 {
		t.Fatalf("like total moved backwards: %+v", second)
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
	msg := &pb.WebcastRoomUserSeqMessage{Common: &pb.Common{MsgId: 42}, Total: 321, RanksList: []*pb.WebcastRoomUserSeqMessage_Contributor{{
		Score: 1250, Rank: 1, User: &pb.User{Id: 5, UniqueId: "top_gifter", Nickname: "Top Gifter", AvatarThumb: &pb.Image{UrlList: []string{"https://example.com/gifter.jpg"}}},
	}}}
	normalized, ok := normalize(events.Event{Type: events.EventRoomUserSeq, Data: msg}, "room", helpers.NewGiftStreakTracker(), helpers.NewLikeAccumulator())
	if !ok || normalized.Trigger != domain.TriggerViewerCount || normalized.ViewerCount != 321 {
		t.Fatalf("unexpected viewer event: %+v", normalized)
	}
	if normalized.WidgetSnapshot == nil || normalized.WidgetSnapshot.Kind != domain.WidgetTopGifter || len(normalized.WidgetSnapshot.Entries) != 1 || normalized.WidgetSnapshot.Entries[0].Value != 1250 || normalized.WidgetSnapshot.Entries[0].AvatarURL == "" {
		t.Fatalf("top-gifter snapshot was not normalized: %+v", normalized.WidgetSnapshot)
	}
}

func TestEmitRoomSnapshotRetriesTransientFailure(t *testing.T) {
	out := make(chan domain.NormalizedEvent, 1)
	attempts := 0
	fetch := func(roomID string, timeout time.Duration, cookies string) (*livehttp.RoomInfo, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("temporary TikTok response")
		}
		return &livehttp.RoomInfo{Likes: 12_345, Shares: 89, Follows: 45, Viewers: 67}, nil
	}

	emitRoomSnapshotWithRetry(context.Background(), "room-1", out, fetch, []time.Duration{0, 0})

	if attempts != 2 {
		t.Fatalf("snapshot attempts=%d, want 2", attempts)
	}
	event := <-out
	if event.SessionID != "room-1" || event.Trigger != domain.TriggerViewerCount || event.LikeTotal != 12_345 || event.ShareTotal != 89 || event.FollowTotal != 45 || event.ViewerCount != 67 {
		t.Fatalf("unexpected room snapshot: %+v", event)
	}
}

func TestOnlyWidgetRelevantHistoryIsForwarded(t *testing.T) {
	for _, event := range []domain.NormalizedEvent{{Trigger: domain.TriggerChat}, {Trigger: domain.TriggerLikes}, {Trigger: domain.TriggerGiftSpecific}, {WidgetSnapshot: &domain.OverlayWidgetState{Kind: domain.WidgetTopGifter}}} {
		if !forwardHistoricalWidgetEvent(event) {
			t.Fatalf("widget history was dropped: %+v", event)
		}
	}
	if forwardHistoricalWidgetEvent(domain.NormalizedEvent{Trigger: domain.TriggerFollow}) {
		t.Fatal("unrelated history would trigger the live pipeline")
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
