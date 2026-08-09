package tiktok

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/redact"
	golive "github.com/PirateTok/live-go"
	"github.com/PirateTok/live-go/events"
	"github.com/PirateTok/live-go/helpers"
	livehttp "github.com/PirateTok/live-go/http"
	pb "github.com/PirateTok/live-go/proto"
)

var ErrLiveEnded = errors.New("tiktok live ended")

type Lifecycle struct {
	State     string
	SessionID string
	Detail    string
}

type Adapter struct {
	onLifecycle func(Lifecycle)
}

func New(onLifecycle func(Lifecycle)) *Adapter { return &Adapter{onLifecycle: onLifecycle} }

// CheckOnline performs one bounded HTTP status check without opening a LIVE
// WebSocket or loading room gifts. An offline account is a normal result.
func CheckOnline(ctx context.Context, username string) (bool, error) {
	username = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	if username == "" {
		return false, errors.New("tiktok username is required")
	}
	result := make(chan error, 1)
	go func() {
		_, err := golive.CheckOnline(username, 12*time.Second)
		result <- err
	}()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case err := <-result:
		if err == nil {
			return true, nil
		}
		var offline *livehttp.HostNotOnlineError
		if errors.As(err, &offline) {
			return false, nil
		}
		return false, err
	}
}

func Capabilities() domain.CapabilitySet {
	return domain.CapabilitySet{
		domain.TriggerJoin: true, domain.TriggerFirstActivity: true, domain.TriggerShare: true,
		domain.TriggerFollow: true, domain.TriggerSubscribe: true, domain.TriggerLikes: true,
		domain.TriggerChat: true, domain.TriggerCommand: true, domain.TriggerGiftMinimum: true,
		domain.TriggerGiftSpecific: true, domain.TriggerSubscriberEmote: true,
		domain.TriggerFanSticker: true, domain.TriggerShopPurchase: false,
	}
}

func (a *Adapter) emit(state, session, detail string) {
	if a.onLifecycle != nil {
		a.onLifecycle(Lifecycle{State: state, SessionID: session, Detail: detail})
	}
}

func (a *Adapter) Run(ctx context.Context, username string, out chan<- domain.NormalizedEvent) error {
	username = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	if username == "" {
		return errors.New("tiktok username is required")
	}
	connectorCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.emit("connecting", "", "connecting to @"+username)
	channel, err := golive.NewClient(username).MaxRetries(8).StaleTimeout(75 * time.Second).Connect(connectorCtx)
	if err != nil {
		a.emit("error", "", safeError(err))
		return err
	}
	gifts := helpers.NewGiftStreakTracker()
	likes := helpers.NewLikeAccumulator()
	sessionID := ""
	for {
		select {
		case <-ctx.Done():
			a.emit("disconnected", sessionID, "connection stopped")
			return ctx.Err()
		case evt, ok := <-channel:
			if !ok {
				a.emit("disconnected", sessionID, "connector channel closed")
				return nil
			}
			switch evt.Type {
			case events.EventConnected:
				sessionID = evt.RoomID
				gifts.Reset()
				likes.Reset()
				a.emit("connected", sessionID, "connected")
				go emitRoomSnapshot(connectorCtx, sessionID, out)
				continue
			case events.EventReconnecting:
				a.emit("reconnecting", sessionID, "connector retrying")
				continue
			case events.EventDisconnected:
				a.emit("disconnected", sessionID, "connector disconnected")
				continue
			case events.EventLiveEnded:
				a.emit("ended", sessionID, "live ended")
				return ErrLiveEnded
			}
			normalized, ok := normalize(evt, sessionID, gifts, likes)
			if !ok {
				continue
			}
			normalized.Historical = evt.IsHistory
			if evt.IsHistory && !forwardHistoricalWidgetEvent(normalized) {
				continue
			}
			select {
			case out <- normalized:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

func forwardHistoricalWidgetEvent(event domain.NormalizedEvent) bool {
	return event.WidgetSnapshot != nil || event.Trigger == domain.TriggerChat || event.Trigger == domain.TriggerLikes || event.Trigger == domain.TriggerGiftSpecific
}

func normalize(evt events.Event, sessionID string, gifts *helpers.GiftStreakTracker, likes *helpers.LikeAccumulator) (domain.NormalizedEvent, bool) {
	n := domain.NormalizedEvent{ProviderMessageID: evt.MessageID, SessionID: sessionID, ReceivedAt: time.Now().UTC()}
	var common *pb.Common
	switch evt.Type {
	case events.EventChat:
		msg, ok := evt.Data.(*pb.WebcastChatMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerChat
		n.Comment = msg.Content
		n.User = toUser(msg.User, msg.UserIdentity)
	case events.EventJoin:
		msg, ok := evt.Data.(*pb.WebcastMemberMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerJoin
		n.User = toUser(msg.User, nil)
	case events.EventFollow:
		msg, ok := evt.Data.(*pb.WebcastSocialMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerFollow
		n.User = toUser(msg.User, nil)
		n.FollowTotal = int64(msg.FollowCount)
		n.ShareTotal = int64(msg.ShareCount)
	case events.EventShare:
		msg, ok := evt.Data.(*pb.WebcastSocialMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerShare
		n.User = toUser(msg.User, nil)
		n.FollowTotal = int64(msg.FollowCount)
		n.ShareTotal = int64(msg.ShareCount)
	case events.EventLike:
		msg, ok := evt.Data.(*pb.WebcastLikeMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerLikes
		n.User = toUser(msg.User, nil)
		stats := likes.Process(msg)
		n.LikeCount = int(stats.EventLikeCount)
		n.LikeTotal = int64(stats.TotalLikeCount)
	case events.EventRoomUserSeq:
		msg, ok := evt.Data.(*pb.WebcastRoomUserSeqMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerViewerCount
		n.ViewerCount = int(msg.Total)
		n.WidgetSnapshot = topGifterSnapshot(msg.RanksList)
	case events.EventGift:
		msg, ok := evt.Data.(*pb.WebcastGiftMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerGiftSpecific
		n.User = toUser(msg.User, msg.UserIdentity)
		streak := gifts.Process(msg)
		n.GiftID = msg.GiftId
		n.GiftCount = int(streak.EventGiftCount)
		n.GiftCoins = streak.TotalDiamondCount
		n.GiftGroupID = msg.GroupId
		n.GiftFinal = streak.IsFinal
		if msg.Gift != nil {
			n.GiftName = msg.Gift.Name
			n.GiftImageURL = firstImageURL(msg.Gift.Image)
		}
	case events.EventSubNotify:
		msg, ok := evt.Data.(*pb.WebcastSubNotifyMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerSubscribe
		n.User = toUser(msg.User, nil)
	case events.EventEmoteChat:
		msg, ok := evt.Data.(*pb.WebcastEmoteChatMessage)
		if !ok {
			return n, false
		}
		if len(msg.EmoteList) == 0 {
			return n, false
		}
		emote := msg.EmoteList[0]
		common = msg.Common
		if emote.EmoteType == pb.EmoteType_EMOTE_WITH_STICKER {
			n.Trigger = domain.TriggerFanSticker
		} else {
			if !(msg.MsgFilter != nil && msg.MsgFilter.IsSubscribedToAnchor) && !(msg.UserIdentity != nil && msg.UserIdentity.IsSubscriberOfAnchor) {
				return n, false
			}
			n.Trigger = domain.TriggerSubscriberEmote
		}
		n.User = toUser(msg.User, msg.UserIdentity)
		n.EmoteID = emote.EmoteId
		n.EmoteImageURL = firstImageURL(emote.Image)
	default:
		return n, false
	}
	if common != nil {
		if n.ProviderMessageID == 0 {
			n.ProviderMessageID = common.MsgId
		}
		if ts := providerTime(common.CreateTime); !ts.IsZero() {
			n.ReceivedAt = ts
		}
	}
	return n, true
}

func topGifterSnapshot(contributors []*pb.WebcastRoomUserSeqMessage_Contributor) *domain.OverlayWidgetState {
	entries := make([]domain.OverlayWidgetEntry, 0, min(20, len(contributors)))
	for _, contributor := range contributors {
		if contributor == nil || contributor.User == nil || contributor.Score <= 0 {
			continue
		}
		user := toUser(contributor.User, nil)
		username := strings.TrimSpace(user.UniqueID)
		if username == "" {
			username = strings.TrimSpace(user.ID)
		}
		if username == "" {
			continue
		}
		nickname := strings.TrimSpace(user.Nickname)
		if nickname == "" {
			nickname = username
		}
		entries = append(entries, domain.OverlayWidgetEntry{
			ID: fmt.Sprintf("rank-%d-%s", contributor.Rank, username), Username: username, Nickname: nickname,
			AvatarURL: strings.TrimSpace(user.AvatarURL), Value: int64(contributor.Score),
		})
		if len(entries) == 20 {
			break
		}
	}
	if len(entries) == 0 {
		return nil
	}
	return &domain.OverlayWidgetState{Kind: domain.WidgetTopGifter, Active: true, Entries: entries}
}

func emitRoomSnapshot(ctx context.Context, roomID string, out chan<- domain.NormalizedEvent) {
	emitRoomSnapshotWithRetry(ctx, roomID, out, golive.FetchRoomInfo, []time.Duration{0, time.Second, 3 * time.Second})
}

type roomInfoFetcher func(string, time.Duration, string) (*livehttp.RoomInfo, error)

func emitRoomSnapshotWithRetry(ctx context.Context, roomID string, out chan<- domain.NormalizedEvent, fetch roomInfoFetcher, retryDelays []time.Duration) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" || fetch == nil {
		return
	}
	for _, delay := range retryDelays {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return
			}
		}
		info, err := fetch(roomID, 12*time.Second, "")
		if err != nil || info == nil {
			continue
		}
		event := domain.NormalizedEvent{
			SessionID: roomID, ReceivedAt: time.Now().UTC(), Trigger: domain.TriggerViewerCount,
			LikeTotal: max(int64(0), info.Likes), ShareTotal: max(int64(0), info.Shares), FollowTotal: max(int64(0), info.Follows),
			ViewerCount: int(max(int64(0), info.Viewers)),
		}
		select {
		case out <- event:
		case <-ctx.Done():
		}
		return
	}
}

func firstImageURL(image *pb.Image) string {
	if image == nil || len(image.UrlList) == 0 {
		return ""
	}
	return image.UrlList[0]
}

func providerTime(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	if value > 1_000_000_000_000 {
		return time.UnixMilli(value).UTC()
	}
	return time.Unix(value, 0).UTC()
}

func toUser(user *pb.User, identity *pb.UserIdentity) domain.UserContext {
	result := domain.UserContext{}
	if user != nil {
		result.ID = user.IdStr
		if result.ID == "" && user.Id != 0 {
			result.ID = strconv.FormatInt(user.Id, 10)
		}
		result.UniqueID = user.UniqueId
		if result.UniqueID == "" {
			result.UniqueID = user.DisplayId
		}
		result.Nickname = user.Nickname
		result.AvatarURL = firstImageURL(user.AvatarThumb)
		result.Follower = user.IsFollower
		result.Subscriber = user.IsSubscribe
		if user.UserAttr != nil {
			result.Moderator = user.UserAttr.IsAdmin || user.UserAttr.IsSuperAdmin
		}
		if user.FansClub != nil && user.FansClub.Data != nil {
			result.TeamLevel = int(user.FansClub.Data.Level)
		}
	}
	if identity != nil {
		result.Follower = result.Follower || identity.IsFollowerOfAnchor
		result.Subscriber = result.Subscriber || identity.IsSubscriberOfAnchor
		result.Moderator = result.Moderator || identity.IsModeratorOfAnchor
		result.Gifter = identity.IsGiftGiverOfAnchor
	}
	return result
}

func safeError(err error) string {
	if err == nil {
		return ""
	}
	text := redact.Diagnostic(err.Error())
	if len(text) > 180 {
		text = text[:180]
	}
	return fmt.Sprintf("connector error: %s", text)
}
