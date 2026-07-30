package http

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	roomStatusUserAgent = RandomUA()
	roomClientCache     sync.Map
)

// RoomIDResult holds the result of a successful room ID resolution.
type RoomIDResult struct {
	RoomID    string
	Online    bool
	UniqueID  string
	Nickname  string
	AvatarURL string
}

// RoomInfo holds optional metadata fetched from the room/info endpoint.
type RoomInfo struct {
	Title     string
	Viewers   int64
	Likes     int64
	Shares    int64
	Follows   int64
	TotalUser int64
	StreamURL *StreamURLs
}

// StreamURLs holds the FLV stream URLs by quality tier.
type StreamURLs struct {
	FlvOrigin string
	FlvHD     string
	FlvSD     string
	FlvLD     string
	FlvAudio  string
}

// GiftCatalogItem is gift metadata returned by TikTok for a LIVE room.
// It is configuration metadata, not an incoming LIVE event.
type GiftCatalogItem struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	DiamondCount int    `json:"diamondCount"`
	ImageURL     string `json:"imageUrl"`
}

// Error types for room resolution.
type UserNotFoundError struct{ Username string }
type HostNotOnlineError struct{ Username string }
type TikTokBlockedError struct {
	StatusCode int
	RetryAfter time.Duration
}
type TikTokAPIError struct{ Code int64 }

func (e *UserNotFoundError) Error() string { return fmt.Sprintf("user %q does not exist", e.Username) }
func (e *HostNotOnlineError) Error() string {
	return fmt.Sprintf("user %q is not currently live", e.Username)
}
func (e *TikTokBlockedError) Error() string {
	return fmt.Sprintf("tiktok blocked (HTTP %d)", e.StatusCode)
}
func (e *TikTokAPIError) Error() string {
	return fmt.Sprintf("tiktok API error: statusCode=%d", e.Code)
}

// Profile errors
type ProfilePrivateError struct{ Username string }
type ProfileNotFoundError struct{ Username string }
type ProfileScrapeError struct{ Reason string }
type ProfileError struct{ Code int64 }

func (e *ProfilePrivateError) Error() string {
	return fmt.Sprintf("profile is private: @%s", e.Username)
}
func (e *ProfileNotFoundError) Error() string {
	return fmt.Sprintf("profile not found: @%s", e.Username)
}
func (e *ProfileScrapeError) Error() string {
	return fmt.Sprintf("failed to scrape profile: %s", e.Reason)
}
func (e *ProfileError) Error() string {
	return fmt.Sprintf("profile fetch error: statusCode=%d", e.Code)
}

// AgeRestrictedError is returned when room info fails on 18+ rooms without cookies.
type AgeRestrictedError struct{}

func (e *AgeRestrictedError) Error() string {
	return "age-restricted stream: 18+ room — pass session cookies to FetchRoomInfo()"
}

// buildTransport returns an http.Transport with optional explicit proxy.
// When proxy is empty, falls back to HTTP_PROXY/HTTPS_PROXY env vars.
func buildTransport(proxy string) (*http.Transport, error) {
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment}
	if proxy != "" {
		proxyURL, err := url.Parse(proxy)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL: %w", err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return transport, nil
}

// ResolveRoomID resolves a TikTok username to its current or most recent LIVE
// room. TikTok commonly keeps the most recent room ID on an offline profile,
// which allows room-scoped metadata such as the gift catalog to be fetched
// without opening a WebSocket connection.
// Pass empty language/region to auto-detect from system locale.
// Pass empty proxy to fall back to HTTP_PROXY/HTTPS_PROXY env vars.
func ResolveRoomID(username string, timeout time.Duration, language string, region string, proxy string) (*RoomIDResult, error) {
	client, err := cachedRoomClient(timeout, proxy)
	if err != nil {
		return nil, fmt.Errorf("check online: %w", err)
	}
	lang, reg := resolveLocale(language, region)
	browserLang := lang + "-" + reg
	url := fmt.Sprintf(
		"https://www.tiktok.com/api-live/user/room?aid=1988&app_name=tiktok_web"+
			"&device_platform=web_pc&app_language=%s&browser_language=%s&region=%s"+
			"&user_is_login=false&sourceType=54&staleTime=0&uniqueId=%s",
		lang, browserLang, reg, username)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("check online: build request: %w", err)
	}
	req.Header.Set("User-Agent", roomStatusUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("check online: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		return nil, &TikTokBlockedError{StatusCode: resp.StatusCode, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("check online: read body: %w", err)
	}

	var result struct {
		StatusCode int64 `json:"statusCode"`
		Data       struct {
			User struct {
				RoomID       string `json:"roomId"`
				Status       int    `json:"status"`
				UniqueID     string `json:"uniqueId"`
				Nickname     string `json:"nickname"`
				AvatarThumb  string `json:"avatarThumb"`
				AvatarMedium string `json:"avatarMedium"`
				AvatarLarger string `json:"avatarLarger"`
			} `json:"user"`
			LiveRoom struct {
				Status int `json:"status"`
			} `json:"liveRoom"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &TikTokBlockedError{StatusCode: resp.StatusCode}
	}

	if result.StatusCode == 19881007 {
		return nil, &UserNotFoundError{Username: username}
	}
	if result.StatusCode != 0 {
		return nil, &TikTokAPIError{Code: result.StatusCode}
	}

	roomID := strings.TrimSpace(result.Data.User.RoomID)
	if roomID == "0" {
		roomID = ""
	}
	avatarURL := strings.TrimSpace(result.Data.User.AvatarMedium)
	if avatarURL == "" {
		avatarURL = strings.TrimSpace(result.Data.User.AvatarLarger)
	}
	if avatarURL == "" {
		avatarURL = strings.TrimSpace(result.Data.User.AvatarThumb)
	}
	return &RoomIDResult{
		RoomID: roomID, Online: result.Data.LiveRoom.Status == 2 || result.Data.User.Status == 2,
		UniqueID: result.Data.User.UniqueID, Nickname: result.Data.User.Nickname, AvatarURL: avatarURL,
	}, nil
}

func cachedRoomClient(timeout time.Duration, proxy string) (*http.Client, error) {
	key := strings.TrimSpace(proxy) + "|" + timeout.String()
	if cached, ok := roomClientCache.Load(key); ok {
		return cached.(*http.Client), nil
	}
	transport, err := buildTransport(proxy)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: timeout, Transport: transport}
	actual, _ := roomClientCache.LoadOrStore(key, client)
	if actual != nil {
		return actual.(*http.Client), nil
	}
	return client, nil
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if retryAt, err := http.ParseTime(value); err == nil {
		if delay := time.Until(retryAt); delay > 0 {
			return delay
		}
	}
	return 0
}

// CheckOnline resolves a TikTok username and requires the resolved room to be
// currently LIVE. Use ResolveRoomID when offline room metadata is acceptable.
func CheckOnline(username string, timeout time.Duration, language string, region string, proxy string) (*RoomIDResult, error) {
	result, err := ResolveRoomID(username, timeout, language, region, proxy)
	if err != nil {
		return nil, err
	}
	if result.RoomID == "" || !result.Online {
		return nil, &HostNotOnlineError{Username: username}
	}
	return result, nil
}

// FetchRoomInfo fetches optional room metadata. Cookies needed for 18+ rooms.
// Pass empty language/region to auto-detect from system locale.
// Pass empty proxy to fall back to HTTP_PROXY/HTTPS_PROXY env vars.
func FetchRoomInfo(roomID string, timeout time.Duration, cookies string, language string, region string, proxy string) (*RoomInfo, error) {
	transport, err := buildTransport(proxy)
	if err != nil {
		return nil, fmt.Errorf("room info: %w", err)
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	tz := strings.ReplaceAll(SystemTimezone(), "/", "%2F")
	lang, reg := resolveLocale(language, region)
	browserLang := lang + "-" + reg
	url := fmt.Sprintf(
		"https://webcast.tiktok.com/webcast/room/info/?aid=1988&app_name=tiktok_web"+
			"&device_platform=web_pc&app_language=%s&browser_language=%s"+
			"&browser_name=Mozilla&browser_online=true&browser_platform=Linux+x86_64"+
			"&cookie_enabled=true&screen_height=1080&screen_width=1920"+
			"&tz_name=%s&webcast_language=%s&room_id=%s",
		lang, browserLang, tz, lang, roomID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("room info: build request: %w", err)
	}
	req.Header.Set("User-Agent", RandomUA())
	req.Header.Set("Referer", "https://www.tiktok.com/")
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("room info: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("room info: read body: %w", err)
	}

	var raw struct {
		StatusCode int64 `json:"status_code"`
		Data       struct {
			Title       string `json:"title"`
			LikeCount   int64  `json:"like_count"`
			ShareCount  int64  `json:"share_count"`
			FollowCount int64  `json:"follow_count"`
			UserCount   int64  `json:"user_count"`
			Stats       struct {
				LikeCount   int64 `json:"like_count"`
				ShareCount  int64 `json:"share_count"`
				FollowCount int64 `json:"follow_count"`
				TotalUser   int64 `json:"total_user"`
			} `json:"stats"`
			StreamURL json.RawMessage `json:"stream_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("room info: parse JSON: %w", err)
	}

	if raw.StatusCode == 4003110 {
		return nil, &AgeRestrictedError{}
	}
	if raw.StatusCode != 0 {
		return nil, fmt.Errorf("room info: status_code=%d", raw.StatusCode)
	}

	info := &RoomInfo{
		Title:     raw.Data.Title,
		Likes:     roomStatCount(raw.Data.LikeCount, raw.Data.Stats.LikeCount),
		Shares:    roomStatCount(raw.Data.ShareCount, raw.Data.Stats.ShareCount),
		Follows:   roomStatCount(raw.Data.FollowCount, raw.Data.Stats.FollowCount),
		Viewers:   raw.Data.UserCount,
		TotalUser: raw.Data.Stats.TotalUser,
	}

	if len(raw.Data.StreamURL) > 0 {
		info.StreamURL = parseStreamURLs(raw.Data.StreamURL)
	}
	return info, nil
}

func roomStatCount(direct, stats int64) int64 {
	if direct > stats {
		return direct
	}
	return stats
}

// FetchGiftCatalog retrieves the gifts currently available for a TikTok LIVE room.
// The result is intentionally not cached or persisted by the connector.
func FetchGiftCatalog(roomID string, timeout time.Duration, cookies string, language string, region string, proxy string) ([]GiftCatalogItem, error) {
	transport, err := buildTransport(proxy)
	if err != nil {
		return nil, fmt.Errorf("gift catalog: %w", err)
	}
	client := &http.Client{Timeout: timeout, Transport: transport}
	lang, reg := resolveLocale(language, region)
	browserLang := lang + "-" + reg
	query := url.Values{
		"aid": {"1988"}, "app_name": {"tiktok_web"}, "device_platform": {"web_pc"},
		"app_language": {lang}, "browser_language": {browserLang}, "browser_name": {"Mozilla"},
		"browser_online": {"true"}, "browser_platform": {"Win32"}, "cookie_enabled": {"true"},
		"screen_height": {"1080"}, "screen_width": {"1920"}, "tz_name": {SystemTimezone()},
		"webcast_language": {lang},
	}
	if roomID = strings.TrimSpace(roomID); roomID != "" {
		query.Set("room_id", roomID)
	}
	req, err := http.NewRequest("GET", "https://webcast.tiktok.com/webcast/gift/list/?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("gift catalog: build request: %w", err)
	}
	req.Header.Set("User-Agent", RandomUA())
	req.Header.Set("Referer", "https://www.tiktok.com/")
	req.Header.Set("Origin", "https://www.tiktok.com")
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gift catalog: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, &TikTokBlockedError{StatusCode: resp.StatusCode}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("gift catalog: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gift catalog: read body: %w", err)
	}
	var raw struct {
		StatusCode int64 `json:"status_code"`
		Data       struct {
			Gifts []struct {
				ID           int64  `json:"id"`
				Name         string `json:"name"`
				DiamondCount int    `json:"diamond_count"`
				Image        struct {
					URLList []string `json:"url_list"`
				} `json:"image"`
				Icon struct {
					URLList []string `json:"url_list"`
				} `json:"icon"`
			} `json:"gifts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("gift catalog: parse JSON: %w", err)
	}
	if raw.StatusCode != 0 {
		return nil, fmt.Errorf("gift catalog: status_code=%d", raw.StatusCode)
	}
	items := make([]GiftCatalogItem, 0, len(raw.Data.Gifts))
	for _, gift := range raw.Data.Gifts {
		imageURL := firstString(gift.Image.URLList)
		if imageURL == "" {
			imageURL = firstString(gift.Icon.URLList)
		}
		items = append(items, GiftCatalogItem{ID: gift.ID, Name: gift.Name, DiamondCount: gift.DiamondCount, ImageURL: imageURL})
	}
	return items, nil
}

func firstString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func parseStreamURLs(data json.RawMessage) *StreamURLs {
	var raw struct {
		FlvPullURL map[string]string `json:"flv_pull_url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	if len(raw.FlvPullURL) == 0 {
		return nil
	}

	return &StreamURLs{
		FlvOrigin: raw.FlvPullURL["FULL_HD1"],
		FlvHD:     raw.FlvPullURL["HD1"],
		FlvSD:     raw.FlvPullURL["SD1"],
		FlvLD:     raw.FlvPullURL["SD2"],
		FlvAudio:  raw.FlvPullURL["AUDIO"],
	}
}

func resolveLocale(language string, region string) (string, string) {
	lang := language
	reg := region
	if lang == "" || reg == "" {
		sysLang, sysReg := SystemLocale()
		if lang == "" {
			lang = sysLang
		}
		if reg == "" {
			reg = sysReg
		}
	}
	return lang, reg
}
