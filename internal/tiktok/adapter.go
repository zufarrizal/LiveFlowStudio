package tiktok

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
	golive "github.com/PirateTok/live-go"
	"github.com/PirateTok/live-go/events"
	"github.com/PirateTok/live-go/helpers"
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
			if evt.IsHistory {
				continue
			}
			normalized, ok := normalize(evt, sessionID, gifts, likes)
			if !ok {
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
	case events.EventShare:
		msg, ok := evt.Data.(*pb.WebcastSocialMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerShare
		n.User = toUser(msg.User, nil)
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
	case events.EventRoomUserSeq:
		msg, ok := evt.Data.(*pb.WebcastRoomUserSeqMessage)
		if !ok {
			return n, false
		}
		common = msg.Common
		n.Trigger = domain.TriggerViewerCount
		n.ViewerCount = int(msg.Total)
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
	text := err.Error()
	if len(text) > 180 {
		text = text[:180]
	}
	return fmt.Sprintf("connector error: %s", text)
}
