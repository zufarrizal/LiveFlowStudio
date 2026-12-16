package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type EffectType string

const (
	EffectAnimation   EffectType = "animation"
	EffectPicture     EffectType = "picture"
	EffectAudio       EffectType = "audio"
	EffectVideo       EffectType = "video"
	EffectYouTube     EffectType = "youtube"
	EffectAlert       EffectType = "alert"
	EffectTTS         EffectType = "tts"
	EffectChatbot     EffectType = "chatbot"
	EffectOBSScene    EffectType = "obs-scene"
	EffectOBSSource   EffectType = "obs-source"
	EffectWebhook     EffectType = "webhook"
	EffectMinecraft   EffectType = "minecraft"
	EffectKeystroke   EffectType = "keystroke"
	EffectThirdParty  EffectType = "third-party"
	EffectGoal        EffectType = "goal"
	EffectVoicemod    EffectType = "voicemod"
	EffectStreamerbot EffectType = "streamerbot"
)

var validEffects = map[EffectType]struct{}{
	EffectAnimation: {}, EffectPicture: {}, EffectAudio: {}, EffectVideo: {}, EffectYouTube: {},
	EffectAlert: {}, EffectTTS: {}, EffectChatbot: {}, EffectOBSScene: {}, EffectOBSSource: {},
	EffectWebhook: {}, EffectMinecraft: {}, EffectKeystroke: {}, EffectThirdParty: {}, EffectGoal: {},
	EffectVoicemod: {}, EffectStreamerbot: {},
}

func IsOverlayEffect(effect EffectType) bool {
	switch effect {
	case EffectAnimation, EffectPicture, EffectVideo, EffectYouTube, EffectAlert:
		return true
	default:
		return false
	}
}

func IsProductionEffect(effect EffectType) bool {
	return IsOverlayEffect(effect) || effect == EffectAudio || effect == EffectWebhook ||
		effect == EffectMinecraft || effect == EffectKeystroke || effect == EffectGoal
}

func OverlayEffects(effects []EffectType) []EffectType {
	result := make([]EffectType, 0, len(effects))
	for _, effect := range effects {
		if IsOverlayEffect(effect) {
			result = append(result, effect)
		}
	}
	return result
}

type Action struct {
	ID                         string                 `json:"id"`
	Name                       string                 `json:"name"`
	Description                string                 `json:"description"`
	Enabled                    bool                   `json:"enabled"`
	Effects                    []EffectType           `json:"effects"`
	DisabledEffects            []EffectType           `json:"disabledEffects,omitempty"`
	Screen                     int                    `json:"screen"`
	Duration                   int                    `json:"duration"`
	Volume                     int                    `json:"volume"`
	GlobalCooldown             int                    `json:"globalCooldown"`
	UserCooldown               int                    `json:"userCooldown"`
	Fade                       bool                   `json:"fade"`
	RepeatGiftCombo            bool                   `json:"repeatGiftCombo"`
	LegacyRepeatGiftComboDelay bool                   `json:"repeatGiftComboDelay,omitempty"` // Import compatibility for formats before v3.
	SkipOnNext                 bool                   `json:"skipOnNext"`
	EffectSettings             map[string]interface{} `json:"effectSettings,omitempty"`
	CreatedAt                  time.Time              `json:"createdAt"`
	UpdatedAt                  time.Time              `json:"updatedAt"`
}

const (
	DefaultRepeatGiftComboDelaySeconds = 0.125
	MaxRepeatGiftComboDelaySeconds     = 60.0
)

func ValidateRepeatGiftComboDelaySeconds(seconds float64) error {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > MaxRepeatGiftComboDelaySeconds {
		return fmt.Errorf("repeat Gift Combo delay must be between 0 and %.0f seconds", MaxRepeatGiftComboDelaySeconds)
	}
	return nil
}

type ActionPreset struct {
	ID                          string    `json:"id"`
	Name                        string    `json:"name"`
	Active                      bool      `json:"active"`
	ActionsEnabled              bool      `json:"actionsEnabled"`
	RepeatGiftComboDelaySeconds float64   `json:"repeatGiftComboDelaySeconds"`
	ActionCount                 int       `json:"actionCount"`
	EventCount                  int       `json:"eventCount"`
	CreatedAt                   time.Time `json:"createdAt"`
	UpdatedAt                   time.Time `json:"updatedAt"`
}

func (a *Action) Validate() error {
	a.Name = strings.TrimSpace(a.Name)
	if a.ID == "" {
		return errors.New("action id is required")
	}
	if len(a.Name) == 0 || len(a.Name) > 100 {
		return errors.New("action name must contain 1-100 characters")
	}
	if len(a.Effects) == 0 {
		return errors.New("at least one effect is required")
	}
	configuredEffects := make(map[EffectType]struct{}, len(a.Effects))
	for _, effect := range a.Effects {
		if _, ok := validEffects[effect]; !ok {
			return fmt.Errorf("unsupported effect %q", effect)
		}
		if _, duplicate := configuredEffects[effect]; duplicate {
			return fmt.Errorf("duplicate effect %q", effect)
		}
		configuredEffects[effect] = struct{}{}
	}
	disabledEffects := make(map[EffectType]struct{}, len(a.DisabledEffects))
	for _, effect := range a.DisabledEffects {
		if _, configured := configuredEffects[effect]; !configured {
			return fmt.Errorf("disabled effect %q is not configured", effect)
		}
		if _, duplicate := disabledEffects[effect]; duplicate {
			return fmt.Errorf("duplicate disabled effect %q", effect)
		}
		disabledEffects[effect] = struct{}{}
	}
	if len(disabledEffects) == len(configuredEffects) {
		return errors.New("at least one configured effect must remain enabled")
	}
	if a.Screen < 1 || a.Screen > 8 {
		return errors.New("overlay screen must be between 1 and 8")
	}
	if a.Duration <= 0 {
		return errors.New("duration must be greater than zero")
	}
	if a.Volume < 0 || a.Volume > 100 {
		return errors.New("volume must be between 0 and 100")
	}
	if a.GlobalCooldown < 0 || a.UserCooldown < 0 {
		return errors.New("cooldown values cannot be negative")
	}
	return nil
}

func ActiveActionEffects(action Action) []EffectType {
	if len(action.DisabledEffects) == 0 {
		return append([]EffectType(nil), action.Effects...)
	}
	disabled := make(map[EffectType]struct{}, len(action.DisabledEffects))
	for _, effect := range action.DisabledEffects {
		disabled[effect] = struct{}{}
	}
	result := make([]EffectType, 0, len(action.Effects)-len(disabled))
	for _, effect := range action.Effects {
		if _, excluded := disabled[effect]; !excluded {
			result = append(result, effect)
		}
	}
	return result
}

type AudienceType string

const (
	AudienceEveryone     AudienceType = "everyone"
	AudienceFollower     AudienceType = "follower"
	AudienceSubscriber   AudienceType = "subscriber"
	AudienceModerator    AudienceType = "moderator"
	AudienceTopGifter    AudienceType = "top-gifter"
	AudienceSpecificUser AudienceType = "specific-user"
)

type TriggerType string

const (
	TriggerJoin              TriggerType = "join"
	TriggerFirstActivity     TriggerType = "first-activity"
	TriggerShare             TriggerType = "share"
	TriggerFollow            TriggerType = "follow"
	TriggerSubscribe         TriggerType = "subscribe"
	TriggerLikes             TriggerType = "likes"
	TriggerChat              TriggerType = "chat"
	TriggerCommand           TriggerType = "command"
	TriggerGiftMinimum       TriggerType = "gift-minimum"
	TriggerGiftSpecific      TriggerType = "gift-specific"
	TriggerSubscriberEmote   TriggerType = "subscriber-emote"
	TriggerFanSticker        TriggerType = "fan-sticker"
	TriggerShopPurchase      TriggerType = "shop-purchase"
	TriggerViewerCount       TriggerType = "viewer-count"
	TriggerSaweria           TriggerType = "saweria"
	TriggerSaweriaDonation   TriggerType = "saweria-donation"
	TriggerSaweriaMediaShare TriggerType = "saweria-mediashare"
)

var validAudiences = map[AudienceType]struct{}{AudienceEveryone: {}, AudienceFollower: {}, AudienceSubscriber: {}, AudienceModerator: {}, AudienceTopGifter: {}, AudienceSpecificUser: {}}
var validTriggers = map[TriggerType]struct{}{TriggerJoin: {}, TriggerFirstActivity: {}, TriggerShare: {}, TriggerFollow: {}, TriggerSubscribe: {}, TriggerLikes: {}, TriggerChat: {}, TriggerCommand: {}, TriggerGiftMinimum: {}, TriggerGiftSpecific: {}, TriggerSubscriberEmote: {}, TriggerFanSticker: {}, TriggerShopPurchase: {}, TriggerSaweria: {}, TriggerSaweriaDonation: {}, TriggerSaweriaMediaShare: {}}

type EventRule struct {
	ID              string       `json:"id"`
	Active          bool         `json:"active"`
	Audience        AudienceType `json:"audience"`
	AudienceValue   string       `json:"audienceValue"`
	Trigger         TriggerType  `json:"trigger"`
	Condition       string       `json:"condition"`
	AllActionIDs    []string     `json:"allActionIds"`
	RandomActionIDs []string     `json:"randomActionIds"`
	TeamLevel       int          `json:"teamLevel"`
	Priority        int          `json:"priority"`
	CreatedAt       time.Time    `json:"createdAt"`
	UpdatedAt       time.Time    `json:"updatedAt"`
}

type EventListBoxSettings struct {
	PresetID       string    `json:"presetId"`
	HiddenEventIDs []string  `json:"hiddenEventIds"`
	ItemsPerRow    int       `json:"itemsPerRow"`
	DarkBackground bool      `json:"darkBackground"`
	HideBoxes      bool      `json:"hideBoxes"`
	HideText       bool      `json:"hideText"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func DefaultEventListBoxSettings() EventListBoxSettings {
	return EventListBoxSettings{HiddenEventIDs: []string{}, ItemsPerRow: 5}
}

func (s *EventListBoxSettings) Validate() error {
	if s.ItemsPerRow < 4 || s.ItemsPerRow > 8 {
		return errors.New("Event List Box items per row must be between 4 and 8")
	}
	return nil
}

func (r *EventRule) Validate(capabilities CapabilitySet) error {
	if r.ID == "" {
		return errors.New("event rule id is required")
	}
	if _, ok := validAudiences[r.Audience]; !ok {
		return fmt.Errorf("unsupported audience %q", r.Audience)
	}
	if _, ok := validTriggers[r.Trigger]; !ok {
		return fmt.Errorf("unsupported trigger %q", r.Trigger)
	}
	if r.Audience == AudienceSpecificUser && strings.TrimSpace(r.AudienceValue) == "" {
		return errors.New("specific user is required")
	}
	if r.TeamLevel < 0 {
		return errors.New("level constraints cannot be negative")
	}
	condition := strings.TrimSpace(r.Condition)
	switch r.Trigger {
	case TriggerLikes:
		if condition != "" {
			value, err := strconv.Atoi(condition)
			if err != nil || value <= 0 {
				return errors.New("Likes threshold must be a positive whole number")
			}
		}
	case TriggerGiftMinimum:
		if condition != "" {
			value, err := strconv.ParseInt(condition, 10, 64)
			if err != nil || value <= 0 {
				return errors.New("minimum coin value must be a positive whole number")
			}
		}
	case TriggerSaweria, TriggerSaweriaDonation, TriggerSaweriaMediaShare:
		if err := validateSaweriaCondition(r.Trigger, condition); err != nil {
			return err
		}
	}
	if r.Active && !capabilities.Supports(r.Trigger) {
		return fmt.Errorf("trigger %q is not supported by the connector", r.Trigger)
	}
	return nil
}

type SaweriaRuleCondition struct {
	Alert      bool
	MediaShare bool
	Amount     string
}

// ParseSaweriaRuleCondition keeps legacy single-source rules compatible while
// allowing a new rule to listen to Alert, MediaShare, or both.
func ParseSaweriaRuleCondition(trigger TriggerType, condition string) SaweriaRuleCondition {
	condition = strings.TrimSpace(condition)
	switch trigger {
	case TriggerSaweriaDonation:
		return SaweriaRuleCondition{Alert: true, Amount: condition}
	case TriggerSaweriaMediaShare:
		return SaweriaRuleCondition{MediaShare: true, Amount: condition}
	}
	sources, amount, found := strings.Cut(condition, "|")
	if !found {
		return SaweriaRuleCondition{Alert: true, MediaShare: true, Amount: condition}
	}
	parsed := SaweriaRuleCondition{Amount: strings.TrimSpace(amount)}
	for _, source := range strings.Split(strings.ToLower(sources), "+") {
		switch strings.TrimSpace(source) {
		case "alert":
			parsed.Alert = true
		case "mediashare":
			parsed.MediaShare = true
		}
	}
	return parsed
}

func validateSaweriaCondition(trigger TriggerType, condition string) error {
	parsed := ParseSaweriaRuleCondition(trigger, condition)
	if trigger == TriggerSaweria {
		sources, _, found := strings.Cut(strings.TrimSpace(condition), "|")
		if found {
			for _, source := range strings.Split(strings.ToLower(sources), "+") {
				if source = strings.TrimSpace(source); source != "alert" && source != "mediashare" {
					return errors.New("Saweria source must be Alert, MediaShare, or both")
				}
			}
		}
		if !parsed.Alert && !parsed.MediaShare {
			return errors.New("select Saweria Alert, MediaShare, or both")
		}
	}
	condition = parsed.Amount
	if condition == "" || strings.EqualFold(condition, "any") {
		return nil
	}
	parts := strings.Split(condition, ":")
	if len(parts) < 2 || (parts[0] != "minimum" && parts[0] != "exact" && parts[0] != "range") {
		return errors.New("Saweria amount condition must be any, minimum, exact, or range")
	}
	minimum, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || minimum < 0 {
		return errors.New("Saweria amount must be a non-negative whole number")
	}
	if parts[0] == "range" {
		if len(parts) != 3 {
			return errors.New("Saweria amount range requires minimum and maximum values")
		}
		maximum, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || maximum < minimum {
			return errors.New("Saweria maximum amount must be greater than or equal to the minimum")
		}
	} else if len(parts) != 2 {
		return errors.New("invalid Saweria amount condition")
	}
	return nil
}

type OverlayScreen struct {
	ID         int    `json:"id"`
	QueueLimit int    `json:"queueLimit"`
	Status     string `json:"status"`
	QueueDepth int    `json:"queueDepth"`
	URL        string `json:"url"`
}

type GoalMetric string

const (
	GoalLikes       GoalMetric = "likes"
	GoalShares      GoalMetric = "shares"
	GoalFollows     GoalMetric = "follows"
	GoalViewers     GoalMetric = "viewers"
	GoalCoins       GoalMetric = "coins"
	GoalSubscribers GoalMetric = "subscribers"
	GoalCustom1     GoalMetric = "custom1"
	GoalCustom2     GoalMetric = "custom2"
	GoalCustom3     GoalMetric = "custom3"
)

var validGoalMetrics = map[GoalMetric]struct{}{
	GoalLikes: {}, GoalShares: {}, GoalFollows: {}, GoalViewers: {}, GoalCoins: {},
	GoalSubscribers: {}, GoalCustom1: {}, GoalCustom2: {}, GoalCustom3: {},
}

func (metric GoalMetric) IsCustom() bool {
	return metric == GoalCustom1 || metric == GoalCustom2 || metric == GoalCustom3
}

type GoalCompletion string

const (
	GoalKeep     GoalCompletion = "keep"
	GoalIncrease GoalCompletion = "increase"
	GoalDouble   GoalCompletion = "double"
	GoalHide     GoalCompletion = "hide"
)

type GoalAppearance struct {
	Font            string `json:"font"`
	FontSize        int    `json:"fontSize"`
	LineSpacing     int    `json:"lineSpacing"`
	LetterSpacing   int    `json:"letterSpacing"`
	Variation       string `json:"variation"`
	BackgroundColor string `json:"backgroundColor"`
	FontColor       string `json:"fontColor"`
	PercentageColor string `json:"percentageColor"`
	ProgressColor   string `json:"progressColor"`
	RemainingColor  string `json:"remainingColor"`
	ShowTitle       bool   `json:"showTitle"`
	Parallelogram   bool   `json:"parallelogram"`
}

type GoalOverlay struct {
	PresetID      string         `json:"presetId"`
	Metric        GoalMetric     `json:"metric"`
	Label         string         `json:"label"`
	Unit          string         `json:"unit"`
	Title         string         `json:"title"`
	Current       int64          `json:"current"`
	Target        int64          `json:"target"`
	InitialTarget int64          `json:"initialTarget"`
	Active        bool           `json:"active"`
	WhenReached   GoalCompletion `json:"whenReached"`
	IncreaseBy    int64          `json:"increaseBy"`
	ActionID      string         `json:"actionId"`
	Style         int            `json:"style"`
	Appearance    GoalAppearance `json:"appearance"`
	Hidden        bool           `json:"hidden"`
	URL           string         `json:"url"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

func DefaultGoalAppearance() GoalAppearance {
	return GoalAppearance{
		Font: "Exo 2", FontSize: 50, LineSpacing: 80, LetterSpacing: 50, Variation: "default",
		BackgroundColor: "rgba(23, 139, 189, 0.6)", FontColor: "#d6eaff", PercentageColor: "#d6eaff",
		ProgressColor: "#941e41", RemainingColor: "#5ab1d6", ShowTitle: true, Parallelogram: true,
	}
}

func DefaultGoalOverlays() []GoalOverlay {
	appearance := DefaultGoalAppearance()
	goals := []GoalOverlay{
		{Metric: GoalLikes, Label: "Likes", Unit: "Likes", Title: "Like Goal", Target: 50000, WhenReached: GoalKeep, IncreaseBy: 50000, Style: 1, Appearance: appearance},
		{Metric: GoalShares, Label: "Shares", Unit: "Shares", Title: "Share Goal", Target: 50, WhenReached: GoalKeep, IncreaseBy: 50, Style: 1, Appearance: appearance},
		{Metric: GoalFollows, Label: "Follows", Unit: "Follows", Title: "New Followers", Target: 100, WhenReached: GoalKeep, IncreaseBy: 100, Style: 1, Appearance: appearance},
		{Metric: GoalViewers, Label: "Viewer Count", Unit: "Viewers", Title: "Viewer Goal", Target: 100, WhenReached: GoalKeep, IncreaseBy: 100, Style: 1, Appearance: appearance},
		{Metric: GoalCoins, Label: "Coins Earned", Unit: "Coins", Title: "Earned Coins", Target: 500, WhenReached: GoalKeep, IncreaseBy: 500, Style: 1, Appearance: appearance},
		{Metric: GoalSubscribers, Label: "New Subscribers", Unit: "Subscribers", Title: "Sub Goal", Target: 10, WhenReached: GoalKeep, IncreaseBy: 10, Style: 1, Appearance: appearance},
		{Metric: GoalCustom1, Label: "Custom Goal 1", Unit: "", Title: "Your Title", Target: 50, WhenReached: GoalKeep, IncreaseBy: 50, Style: 1, Appearance: appearance},
		{Metric: GoalCustom2, Label: "Custom Goal 2", Unit: "", Title: "Your Title", Target: 50, WhenReached: GoalKeep, IncreaseBy: 50, Style: 1, Appearance: appearance},
		{Metric: GoalCustom3, Label: "Custom Goal 3", Unit: "", Title: "Your Title", Target: 50, WhenReached: GoalKeep, IncreaseBy: 50, Style: 1, Appearance: appearance},
	}
	for index := range goals {
		goals[index].InitialTarget = goals[index].Target
		goals[index].Active = true
	}
	return goals
}

func (goal *GoalOverlay) Validate() error {
	if _, ok := validGoalMetrics[goal.Metric]; !ok {
		return fmt.Errorf("unsupported goal metric %q", goal.Metric)
	}
	goal.Title = strings.TrimSpace(goal.Title)
	goal.ActionID = strings.TrimSpace(goal.ActionID)
	if goal.InitialTarget <= 0 {
		goal.InitialTarget = goal.Target
	}
	if goal.Title == "" || len(goal.Title) > 100 {
		return errors.New("goal title must contain 1-100 characters")
	}
	if goal.Current < 0 || goal.Target <= 0 || goal.InitialTarget <= 0 || goal.IncreaseBy < 0 {
		return errors.New("goal values must be non-negative and target must be greater than zero")
	}
	if goal.WhenReached != GoalKeep && goal.WhenReached != GoalIncrease && goal.WhenReached != GoalDouble && goal.WhenReached != GoalHide {
		return fmt.Errorf("unsupported goal completion behavior %q", goal.WhenReached)
	}
	if goal.Style < 1 || goal.Style > 7 {
		return errors.New("goal style must be between 1 and 7")
	}
	goal.Appearance.Font = strings.TrimSpace(goal.Appearance.Font)
	if goal.Appearance.Font == "" || len(goal.Appearance.Font) > 80 {
		return errors.New("goal font is required")
	}
	if goal.Appearance.FontSize < 10 || goal.Appearance.FontSize > 160 || goal.Appearance.LineSpacing < 0 || goal.Appearance.LineSpacing > 200 || goal.Appearance.LetterSpacing < 0 || goal.Appearance.LetterSpacing > 200 {
		return errors.New("goal typography settings are outside the supported range")
	}
	return nil
}

type GoalSettings struct {
	PresetID             string `json:"presetId"`
	ResetCustomOnConnect bool   `json:"resetCustomOnConnect"`
	PollMode             bool   `json:"pollMode"`
}

type GoalPresetSnapshot struct {
	PresetID string        `json:"presetId"`
	Goals    []GoalOverlay `json:"goals"`
	Settings GoalSettings  `json:"settings"`
	Actions  []Action      `json:"actions"`
}

type OverlayWidgetKind string

const (
	WidgetGiftFeed  OverlayWidgetKind = "gift-feed"
	WidgetChat      OverlayWidgetKind = "chat"
	WidgetTopGifter OverlayWidgetKind = "top-gifter"
	WidgetTopLiker  OverlayWidgetKind = "top-liker"
)

var validOverlayWidgetKinds = map[OverlayWidgetKind]struct{}{
	WidgetGiftFeed: {}, WidgetChat: {}, WidgetTopGifter: {}, WidgetTopLiker: {},
}

type OverlayWidgetSettings struct {
	Kind            OverlayWidgetKind `json:"kind"`
	Active          bool              `json:"active"`
	TextColor       string            `json:"textColor"`
	BackgroundColor string            `json:"backgroundColor"`
	AccentColor     string            `json:"accentColor"`
	MaxItems        int               `json:"maxItems"`
	URL             string            `json:"url"`
	UpdatedAt       time.Time         `json:"updatedAt"`
}

type OverlayWidgetEntry struct {
	ID           string    `json:"id"`
	UserID       string    `json:"userId,omitempty"`
	Username     string    `json:"username"`
	Nickname     string    `json:"nickname"`
	AvatarURL    string    `json:"avatarUrl"`
	Text         string    `json:"text"`
	GiftName     string    `json:"giftName"`
	GiftCount    int       `json:"giftCount"`
	GiftCoins    int64     `json:"giftCoins"`
	GiftImageURL string    `json:"giftImageUrl"`
	Value        int64     `json:"value"`
	ReceivedAt   time.Time `json:"receivedAt"`
}

type OverlayWidgetState struct {
	Kind    OverlayWidgetKind    `json:"kind"`
	Active  bool                 `json:"active"`
	Entries []OverlayWidgetEntry `json:"entries"`
}

func DefaultOverlayWidgetSettings() []OverlayWidgetSettings {
	result := make([]OverlayWidgetSettings, 0, len(validOverlayWidgetKinds))
	for _, kind := range []OverlayWidgetKind{WidgetGiftFeed, WidgetChat, WidgetTopGifter, WidgetTopLiker} {
		result = append(result, OverlayWidgetSettings{Kind: kind, Active: true, TextColor: "#ffffff", BackgroundColor: "rgba(15, 18, 24, 0.82)", AccentColor: "#e33b6b", MaxItems: 8})
	}
	return result
}

func (settings *OverlayWidgetSettings) Validate() error {
	if _, ok := validOverlayWidgetKinds[settings.Kind]; !ok {
		return fmt.Errorf("unsupported overlay widget %q", settings.Kind)
	}
	settings.TextColor = strings.TrimSpace(settings.TextColor)
	settings.BackgroundColor = strings.TrimSpace(settings.BackgroundColor)
	settings.AccentColor = strings.TrimSpace(settings.AccentColor)
	settings.URL = ""
	if settings.MaxItems < 1 || settings.MaxItems > 20 {
		return errors.New("widget maximum items must be between 1 and 20")
	}
	if settings.TextColor == "" || settings.BackgroundColor == "" || settings.AccentColor == "" {
		return errors.New("widget colors are required")
	}
	return nil
}

func DefaultGoalSettings() GoalSettings {
	return GoalSettings{ResetCustomOnConnect: true}
}

type GoalAdjustment struct {
	PresetID  string     `json:"presetId"`
	Metric    GoalMetric `json:"metric"`
	Operation string     `json:"operation"`
	Value     int64      `json:"value"`
}

type UserContext struct {
	ID         string `json:"id"`
	UniqueID   string `json:"uniqueId"`
	Nickname   string `json:"nickname"`
	AvatarURL  string `json:"avatarUrl"`
	Follower   bool   `json:"follower"`
	Subscriber bool   `json:"subscriber"`
	Moderator  bool   `json:"moderator"`
	Gifter     bool   `json:"gifter"`
	TeamLevel  int    `json:"teamLevel"`
}

// NormalizedEvent is transient by design. It must never be passed to a repository.
type NormalizedEvent struct {
	ProviderMessageID int64               `json:"providerMessageId"`
	ProviderEventID   string              `json:"providerEventId"`
	SessionID         string              `json:"sessionId"`
	ReceivedAt        time.Time           `json:"receivedAt"`
	Trigger           TriggerType         `json:"trigger"`
	User              UserContext         `json:"user"`
	Comment           string              `json:"comment"`
	LikeCount         int                 `json:"likeCount"`
	LikeTotal         int64               `json:"likeTotal"`
	ShareTotal        int64               `json:"shareTotal"`
	FollowTotal       int64               `json:"followTotal"`
	ViewerCount       int                 `json:"viewerCount"`
	GiftID            int64               `json:"giftId"`
	GiftName          string              `json:"giftName"`
	GiftCount         int                 `json:"giftCount"`
	GiftCoins         int64               `json:"giftCoins"`
	GiftGroupID       int64               `json:"giftGroupId"`
	GiftFinal         bool                `json:"giftFinal"`
	GiftImageURL      string              `json:"giftImageUrl"`
	EmoteID           string              `json:"emoteId"`
	EmoteImageURL     string              `json:"emoteImageUrl"`
	ProductName       string              `json:"productName"`
	SaweriaAmount     int64               `json:"saweriaAmount"`
	SaweriaCurrency   string              `json:"saweriaCurrency"`
	MediaType         string              `json:"mediaType"`
	MediaTitle        string              `json:"mediaTitle"`
	MediaURL          string              `json:"mediaUrl"`
	Simulated         bool                `json:"simulated"`
	Historical        bool                `json:"historical"`
	WidgetSnapshot    *OverlayWidgetState `json:"widgetSnapshot,omitempty"`
}

// TikTokCatalogItem is transient metadata discovered or fetched for the active
// LIVE room. Catalog items are never written to SQLite; gift image files may
// be cached on disk and exposed through the local media server.
type TikTokCatalogItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Coins    int    `json:"coins"`
	ImageURL string `json:"imageUrl"`
}

type TikTokEventCatalog struct {
	Username         string              `json:"username"`
	RoomID           string              `json:"roomId"`
	Online           bool                `json:"online"`
	Gifts            []TikTokCatalogItem `json:"gifts"`
	SubscriberEmotes []TikTokCatalogItem `json:"subscriberEmotes"`
	FanStickers      []TikTokCatalogItem `json:"fanStickers"`
	UpdatedAt        time.Time           `json:"updatedAt"`
}

type SoundLibraryItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PageURL  string `json:"pageUrl"`
	AudioURL string `json:"audioUrl"`
}

type CapabilitySet map[TriggerType]bool

func (c CapabilitySet) Supports(trigger TriggerType) bool { return c[trigger] }

// ExecutionContextPacedSequenceDelaySeconds carries the configured delay for
// jobs that share the repeat sequence lane.
const ExecutionContextPacedSequenceDelaySeconds = "_pacedSequenceDelaySeconds"

// ActionPreviewSessionID identifies jobs started from the manual Test Action
// control rather than from a LIVE or Event Simulator event.
const ActionPreviewSessionID = "action-preview"

const (
	SimulatedMediaShareType  = "yt"
	SimulatedMediaShareTitle = "Simulated MediaShare"
	SimulatedMediaShareURL   = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
)

type ExecutionJob struct {
	ID        string                 `json:"id"`
	ActionID  string                 `json:"actionId"`
	Name      string                 `json:"name"`
	Screen    int                    `json:"screen"`
	Duration  int                    `json:"duration"`
	Volume    int                    `json:"volume"`
	Effects   []EffectType           `json:"effects"`
	Settings  map[string]interface{} `json:"settings,omitempty"`
	Context   map[string]string      `json:"context,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
}

type ActionExecutionStatus string

const (
	ActionExecutionQueued    ActionExecutionStatus = "queued"
	ActionExecutionRunning   ActionExecutionStatus = "running"
	ActionExecutionSuccess   ActionExecutionStatus = "success"
	ActionExecutionFailed    ActionExecutionStatus = "failed"
	ActionExecutionCancelled ActionExecutionStatus = "cancelled"
)

type ActionExecutionItem struct {
	JobID       string                `json:"jobId"`
	ActionID    string                `json:"actionId"`
	ActionName  string                `json:"actionName"`
	Status      ActionExecutionStatus `json:"status"`
	Target      string                `json:"target"`
	Detail      string                `json:"detail"`
	EffectTypes []EffectType          `json:"effectTypes"`
	CreatedAt   time.Time             `json:"createdAt"`
	UpdatedAt   time.Time             `json:"updatedAt"`
}

type ActionEffectExecutionItem struct {
	JobID       string                `json:"jobId"`
	EffectIndex int                   `json:"effectIndex"`
	Effect      EffectType            `json:"effect"`
	Label       string                `json:"label"`
	Status      ActionExecutionStatus `json:"status"`
	Target      string                `json:"target"`
	Detail      string                `json:"detail"`
	UpdatedAt   time.Time             `json:"updatedAt"`
}

// ActionExecutionRecord is the resynchronizable backend view of one Action
// execution and the latest known state of each effect. It intentionally stays
// memory-only and contains the same redacted data emitted to the desktop UI.
type ActionExecutionRecord struct {
	Execution ActionExecutionItem         `json:"execution"`
	Effects   []ActionEffectExecutionItem `json:"effects"`
}

type MonitorItem struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Detail    string    `json:"detail"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type BackendStatus struct {
	Ready           bool                    `json:"ready"`
	DatabasePath    string                  `json:"databasePath"`
	OverlayAddress  string                  `json:"overlayAddress"`
	Live            bool                    `json:"live"`
	LiveUsername    string                  `json:"liveUsername"`
	SessionID       string                  `json:"sessionId"`
	ActionsEnabled  bool                    `json:"actionsEnabled"`
	Capabilities    CapabilitySet           `json:"capabilities"`
	IngestQueueSize int                     `json:"ingestQueueSize"`
	Saweria         SaweriaConnectionStatus `json:"saweria"`
}

type SaweriaConnectionStatus struct {
	Configured bool      `json:"configured"`
	Connected  bool      `json:"connected"`
	State      string    `json:"state"`
	Detail     string    `json:"detail"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type AuthState struct {
	Authenticated  bool       `json:"authenticated"`
	Authorized     bool       `json:"authorized"`
	UserID         string     `json:"userId"`
	Email          string     `json:"email"`
	TikTokUsername string     `json:"tiktokUsername"`
	OverlayID      string     `json:"overlayId"`
	Message        string     `json:"message"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expiresAt"`
}

type SetupSettings struct {
	TikTokUsername                string `json:"tiktokUsername"`
	AutoConnectTikTokLive         bool   `json:"autoConnectTikTokLive"`
	SaweriaStreamKey              string `json:"saweriaStreamKey"`
	SaweriaStreamKeyConfigured    bool   `json:"saweriaStreamKeyConfigured"`
	ClearSaweriaStreamKey         bool   `json:"clearSaweriaStreamKey"`
	OBSAddress                    string `json:"obsAddress"`
	OBSPort                       int    `json:"obsPort"`
	OBSPassword                   string `json:"obsPassword"`
	OBSPasswordConfigured         bool   `json:"obsPasswordConfigured"`
	ClearOBSPassword              bool   `json:"clearObsPassword"`
	StreamerbotAddress            string `json:"streamerbotAddress"`
	StreamerbotPort               int    `json:"streamerbotPort"`
	StreamerbotEndpoint           string `json:"streamerbotEndpoint"`
	StreamerbotPassword           string `json:"streamerbotPassword"`
	StreamerbotPasswordConfigured bool   `json:"streamerbotPasswordConfigured"`
	ClearStreamerbotPassword      bool   `json:"clearStreamerbotPassword"`
	MinecraftPlayer               string `json:"minecraftPlayer"`
	MinecraftAddress              string `json:"minecraftAddress"`
	MinecraftPort                 int    `json:"minecraftPort"`
	MinecraftKey                  string `json:"minecraftKey"`
	MinecraftKeyConfigured        bool   `json:"minecraftKeyConfigured"`
	ClearMinecraftKey             bool   `json:"clearMinecraftKey"`
	PublicOverlayURL              string `json:"publicOverlayURL"`
	UseLocalizedGiftNames         bool   `json:"useLocalizedGiftNames"`
	UseDisplayNames               bool   `json:"useDisplayNames"`
	ProcessFirstEmoteOnly         bool   `json:"processFirstEmoteOnly"`
	QueueKeystrokesByScreen       bool   `json:"queueKeystrokesByScreen"`
	TikTokLanguage                string `json:"tiktokLanguage"`
}

type ConnectionTestResult struct {
	Service   string `json:"service"`
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	LatencyMS int64  `json:"latencyMs"`
}

type KeystrokeSafetyStatus struct {
	Stopped             bool `json:"stopped"`
	Active              int  `json:"active"`
	MaxPressesPerMinute int  `json:"maxPressesPerMinute"`
}

type TikTokUsernameAccessResult struct {
	Username string `json:"username"`
	Allowed  bool   `json:"allowed"`
	Message  string `json:"message"`
}

type TikTokProfile struct {
	Username  string `json:"username"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
}

const (
	LegacyConfigArchiveFormatVersion             = 1
	PresetScopedConfigArchiveFormatVersion       = 2
	RepeatGiftComboConfigArchiveFormatVersion    = 3
	EventListStyleConfigArchiveFormatVersion     = 4
	VariableComboDelayConfigArchiveFormatVersion = 5
	CurrentConfigArchiveFormatVersion            = VariableComboDelayConfigArchiveFormatVersion
)

type ConfigArchive struct {
	FormatVersion               int           `json:"formatVersion"`
	AppVersion                  string        `json:"appVersion,omitempty"`
	ExportedAt                  time.Time     `json:"exportedAt"`
	ActionsEnabled              bool          `json:"actionsEnabled"`
	LegacyRepeatGiftComboDelay  bool          `json:"repeatGiftComboDelay,omitempty"`
	RepeatGiftComboDelaySeconds float64       `json:"repeatGiftComboDelaySeconds"`
	Setup                       SetupSettings `json:"setup"`
	Actions                     []Action      `json:"actions"`
	EventRules                  []EventRule   `json:"eventRules"`
	// RetiredTimers keeps strict decoding compatible with exports created before
	// repeating Timer Rules were removed. It is never exported or applied.
	RetiredTimers  json.RawMessage         `json:"timers,omitempty"`
	Screens        []OverlayScreen         `json:"screens"`
	Goals          []GoalOverlay           `json:"goals,omitempty"`
	GoalSettings   GoalSettings            `json:"goalSettings,omitempty"`
	OverlayWidgets []OverlayWidgetSettings `json:"overlayWidgets,omitempty"`
	EventListBox   EventListBoxSettings    `json:"eventListBox,omitempty"`
}

type ImportResult struct {
	Path                 string `json:"path"`
	FormatVersion        int    `json:"formatVersion"`
	AppVersion           string `json:"appVersion"`
	Actions              int    `json:"actions"`
	EventRules           int    `json:"eventRules"`
	Screens              int    `json:"screens"`
	Goals                int    `json:"goals"`
	OverlayWidgets       int    `json:"overlayWidgets"`
	EventListBox         bool   `json:"eventListBox"`
	AudioDownloaded      int    `json:"audioDownloaded"`
	AudioReused          int    `json:"audioReused"`
	MediaActionsDisabled int    `json:"mediaActionsDisabled"`
	BackupPath           string `json:"backupPath"`
	ConfigurationApplied bool   `json:"configurationApplied"`
	RuntimeReady         bool   `json:"runtimeReady"`
	RuntimeWarning       string `json:"runtimeWarning"`
}

type ImportPreview struct {
	Path                 string   `json:"path"`
	FileName             string   `json:"fileName"`
	FileSHA256           string   `json:"fileSha256"`
	PresetID             string   `json:"presetId"`
	FormatVersion        int      `json:"formatVersion"`
	AppVersion           string   `json:"appVersion"`
	Actions              int      `json:"actions"`
	EventRules           int      `json:"eventRules"`
	AudioToDownload      int      `json:"audioToDownload"`
	AudioReused          int      `json:"audioReused"`
	MediaActionsDisabled int      `json:"mediaActionsDisabled"`
	MissingMedia         []string `json:"missingMedia"`
}

type ImportProgress struct {
	Stage   string `json:"stage"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Detail  string `json:"detail"`
}

const DefaultMinecraftKey = "change_me"

func DefaultSetupSettings() SetupSettings {
	return SetupSettings{
		OBSAddress: "127.0.0.1", OBSPort: 4455, StreamerbotAddress: "127.0.0.1",
		StreamerbotPort: 8080, StreamerbotEndpoint: "/", MinecraftPlayer: "@a",
		MinecraftAddress: "127.0.0.1", MinecraftPort: 4567, MinecraftKey: DefaultMinecraftKey, UseLocalizedGiftNames: true,
		UseDisplayNames: true, ProcessFirstEmoteOnly: true, QueueKeystrokesByScreen: true, AutoConnectTikTokLive: true,
		TikTokLanguage: "en-US",
	}
}

func (s *SetupSettings) Validate() error {
	s.TikTokUsername = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s.TikTokUsername), "@"))
	s.SaweriaStreamKey = strings.TrimSpace(s.SaweriaStreamKey)
	s.OBSAddress = strings.TrimSpace(s.OBSAddress)
	s.OBSPassword = strings.TrimSpace(s.OBSPassword)
	s.StreamerbotAddress = strings.TrimSpace(s.StreamerbotAddress)
	s.StreamerbotEndpoint = strings.TrimSpace(s.StreamerbotEndpoint)
	s.StreamerbotPassword = strings.TrimSpace(s.StreamerbotPassword)
	s.MinecraftAddress = strings.TrimSpace(s.MinecraftAddress)
	s.MinecraftPlayer = strings.TrimSpace(s.MinecraftPlayer)
	s.MinecraftKey = strings.TrimSpace(s.MinecraftKey)
	s.PublicOverlayURL = strings.TrimRight(strings.TrimSpace(s.PublicOverlayURL), "/")
	s.TikTokLanguage = strings.TrimSpace(s.TikTokLanguage)
	if len(s.SaweriaStreamKey) > 4096 {
		return errors.New("Saweria stream key is too long")
	}
	if s.OBSPort < 1 || s.OBSPort > 65535 || s.StreamerbotPort < 1 || s.StreamerbotPort > 65535 || s.MinecraftPort < 1 || s.MinecraftPort > 65535 {
		return errors.New("connection ports must be between 1 and 65535")
	}
	if s.OBSAddress == "" || s.StreamerbotAddress == "" || s.MinecraftAddress == "" {
		return errors.New("connection addresses are required")
	}
	if !strings.HasPrefix(s.StreamerbotEndpoint, "/") {
		return errors.New("streamer.bot endpoint must start with /")
	}
	if s.PublicOverlayURL != "" {
		parsed, err := url.ParseRequestURI(s.PublicOverlayURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return errors.New("public overlay URL must be an absolute http:// or https:// URL")
		}
		if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return errors.New("public overlay URL cannot contain credentials, query parameters, or a fragment")
		}
	}
	if len(s.TikTokLanguage) != 5 || s.TikTokLanguage[2] != '-' {
		return errors.New("TikTok language must use a language-country code such as en-US")
	}
	return nil
}
