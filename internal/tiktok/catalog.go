package tiktok

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
	golive "github.com/PirateTok/live-go"
)

type GiftCatalogResult struct {
	Username string
	RoomID   string
	Online   bool
	Gifts    []domain.TikTokCatalogItem
}

// FetchProfile returns the public identity data exposed alongside TikTok's
// username-to-room response. It works for offline users with a previous room.
func FetchProfile(username string) (domain.TikTokProfile, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return domain.TikTokProfile{}, errors.New("TikTok username is required")
	}
	room, err := golive.ResolveRoomID(username, 15*time.Second)
	if err != nil {
		return domain.TikTokProfile{}, err
	}
	resolvedUsername := strings.TrimSpace(room.UniqueID)
	if resolvedUsername == "" {
		resolvedUsername = username
	}
	return domain.TikTokProfile{Username: resolvedUsername, Nickname: room.Nickname, AvatarURL: room.AvatarURL}, nil
}

// FetchGiftCatalog returns room-scoped gift metadata directly from TikTok.
// The caller owns the in-memory lifetime of the returned catalog.
func FetchGiftCatalog(roomID string) ([]domain.TikTokCatalogItem, error) {
	gifts, err := golive.FetchGiftCatalog(roomID, 15*time.Second, "")
	if err != nil {
		return nil, err
	}
	result := make([]domain.TikTokCatalogItem, 0, len(gifts))
	for _, gift := range gifts {
		result = append(result, domain.TikTokCatalogItem{
			ID: strconv.FormatInt(gift.ID, 10), Name: gift.Name,
			Coins: gift.DiamondCount, ImageURL: gift.ImageURL,
		})
	}
	sortGiftCatalog(result)
	return result, nil
}

func sortGiftCatalog(gifts []domain.TikTokCatalogItem) {
	sort.SliceStable(gifts, func(left, right int) bool {
		if gifts[left].Coins != gifts[right].Coins {
			return gifts[left].Coins < gifts[right].Coins
		}
		leftName := strings.ToLower(gifts[left].Name)
		rightName := strings.ToLower(gifts[right].Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return gifts[left].ID < gifts[right].ID
	})
}

// FetchGiftCatalogForUsername follows gotiktoklive's username-first lookup:
// resolve the user's current or most recent room, then request its gift list.
// A valid offline account can therefore load gift metadata without a LIVE
// WebSocket connection. Accounts without a previous room use TikTok's generic
// gift list after the username has still been validated.
func FetchGiftCatalogForUsername(username string) (GiftCatalogResult, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	username = strings.TrimSpace(username)
	if username == "" {
		return GiftCatalogResult{}, errors.New("TikTok username is required in Setup")
	}
	room, err := golive.ResolveRoomID(username, 15*time.Second)
	if err != nil {
		return GiftCatalogResult{}, err
	}
	gifts, err := FetchGiftCatalog(room.RoomID)
	if err != nil {
		return GiftCatalogResult{}, err
	}
	return GiftCatalogResult{Username: username, RoomID: room.RoomID, Online: room.Online, Gifts: gifts}, nil
}
