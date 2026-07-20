package engine

import (
	"context"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/google/uuid"
)

type Repository interface {
	ActionsEnabled(context.Context) (bool, error)
	ListActions(context.Context) ([]domain.Action, error)
	ListEventRules(context.Context) ([]domain.EventRule, error)
	SetupSettings(context.Context) (domain.SetupSettings, error)
	AdjustPoints(context.Context, string, int64, int64, bool) (int64, error)
	PointBalance(context.Context, string) (int64, error)
	PointLevel(context.Context, string) (int, error)
}

type Overlay interface {
	Enqueue(domain.ExecutionJob) error
}
type Monitor interface {
	Add(kind, title, detail, status string)
}

type EffectExecutor func(context.Context, domain.ExecutionJob) error

type Engine struct {
	repo             Repository
	overlay          Overlay
	monitor          Monitor
	capabilities     domain.CapabilitySet
	mu               sync.RWMutex
	enabled          bool
	actions          map[string]domain.Action
	rules            []domain.EventRule
	dedupe           map[string]struct{}
	dedupeOrder      []string
	firstActivity    map[string]struct{}
	roles            map[string]domain.UserContext
	gifts            map[string]int64
	globalCooldown   map[string]time.Time
	userCooldown     map[string]time.Time
	activeGiftCombos map[string]struct{}
	setup            domain.SetupSettings
	pointFractions   map[string]float64
	chatPointAt      map[string]time.Time
	effectExecutor   EffectExecutor
	pointsAwarded    func(context.Context, int64)
}

func New(repo Repository, overlay Overlay, monitor Monitor, capabilities domain.CapabilitySet) *Engine {
	return &Engine{repo: repo, overlay: overlay, monitor: monitor, capabilities: capabilities, actions: map[string]domain.Action{}, dedupe: map[string]struct{}{}, firstActivity: map[string]struct{}{}, roles: map[string]domain.UserContext{}, gifts: map[string]int64{}, globalCooldown: map[string]time.Time{}, userCooldown: map[string]time.Time{}, activeGiftCombos: map[string]struct{}{}, setup: domain.DefaultSetupSettings(), pointFractions: map[string]float64{}, chatPointAt: map[string]time.Time{}}
}

func (e *Engine) Refresh(ctx context.Context) error {
	enabled, err := e.repo.ActionsEnabled(ctx)
	if err != nil {
		return err
	}
	actions, err := e.repo.ListActions(ctx)
	if err != nil {
		return err
	}
	rules, err := e.repo.ListEventRules(ctx)
	if err != nil {
		return err
	}
	setup, err := e.repo.SetupSettings(ctx)
	if err != nil {
		return err
	}
	actionMap := make(map[string]domain.Action, len(actions))
	for _, action := range actions {
		actionMap[action.ID] = action
	}
	e.mu.Lock()
	e.enabled = enabled
	e.actions = actionMap
	e.rules = rules
	e.setup = setup
	e.mu.Unlock()
	return nil
}
func (e *Engine) SetEnabled(enabled bool) { e.mu.Lock(); e.enabled = enabled; e.mu.Unlock() }
func (e *Engine) SetEffectExecutor(executor EffectExecutor) {
	e.mu.Lock()
	e.effectExecutor = executor
	e.mu.Unlock()
}
func (e *Engine) SetPointsAwardedObserver(observer func(context.Context, int64)) {
	e.mu.Lock()
	e.pointsAwarded = observer
	e.mu.Unlock()
}

func (e *Engine) observePointsAwarded(ctx context.Context, value int64) {
	if value <= 0 {
		return
	}
	e.mu.RLock()
	observer := e.pointsAwarded
	e.mu.RUnlock()
	if observer != nil {
		observer(ctx, value)
	}
}

func (e *Engine) ResetSession() {
	e.mu.Lock()
	e.dedupe = map[string]struct{}{}
	e.dedupeOrder = nil
	e.firstActivity = map[string]struct{}{}
	e.roles = map[string]domain.UserContext{}
	e.gifts = map[string]int64{}
	e.globalCooldown = map[string]time.Time{}
	e.userCooldown = map[string]time.Time{}
	e.activeGiftCombos = map[string]struct{}{}
	e.pointFractions = map[string]float64{}
	e.chatPointAt = map[string]time.Time{}
	e.mu.Unlock()
}

func (e *Engine) Process(ctx context.Context, event domain.NormalizedEvent) {
	e.mu.Lock()
	if !e.enabled {
		e.mu.Unlock()
		return
	}
	if e.isDuplicateLocked(event) {
		e.mu.Unlock()
		e.monitor.Add("event", "Duplicate ignored", string(event.Trigger), "neutral")
		return
	}
	userKey := event.User.ID
	if userKey == "" {
		userKey = event.User.UniqueID
	}
	isFirst := false
	if userKey != "" {
		_, seen := e.firstActivity[userKey]
		isFirst = !seen
		e.firstActivity[userKey] = struct{}{}
		e.roles[userKey] = mergeUser(e.roles[userKey], event.User)
	}
	if event.GiftCoins > 0 && event.GiftFinal && userKey != "" {
		e.gifts[userKey] += event.GiftCoins
	}
	rules := append([]domain.EventRule(nil), e.rules...)
	e.mu.Unlock()
	e.awardActivityPoints(ctx, event, userKey)
	matchedRules := make([]domain.EventRule, 0)
	for _, rule := range rules {
		if !e.ruleMatchesEvent(ctx, rule, event, isFirst) {
			continue
		}
		matchedRules = append(matchedRules, rule)
	}
	if event.Trigger == domain.TriggerGiftSpecific {
		matchedRules = selectWinningGiftRule(matchedRules)
	}
	executedActions := map[string]struct{}{}
	for _, rule := range matchedRules {
		e.executeRule(ctx, rule, event, executedActions)
	}
	e.monitor.Add("event", "Event processed", fmt.Sprintf("%s · %d rule(s)", event.Trigger, len(matchedRules)), "success")
}

func (e *Engine) ruleMatchesEvent(ctx context.Context, rule domain.EventRule, event domain.NormalizedEvent, isFirst bool) bool {
	if !rule.Active || !e.capabilities.Supports(rule.Trigger) {
		return false
	}
	if !triggerMatches(rule.Trigger, event, isFirst) || !e.audienceMatches(ctx, rule, event.User) {
		return false
	}
	if event.User.TeamLevel < rule.TeamLevel {
		return false
	}
	if rule.PointsLevel > 0 {
		userID := event.User.ID
		if userID == "" {
			userID = event.User.UniqueID
		}
		level, err := e.repo.PointLevel(ctx, userID)
		if err != nil || level < rule.PointsLevel {
			return false
		}
	}
	return conditionMatches(rule, event)
}

func selectWinningGiftRule(rules []domain.EventRule) []domain.EventRule {
	winner := -1
	for index := range rules {
		if rules[index].Trigger != domain.TriggerGiftSpecific {
			continue
		}
		if winner == -1 || eventRuleHasHigherPriority(rules[index], rules[winner]) {
			winner = index
		}
	}
	if winner == -1 {
		for index := range rules {
			if rules[index].Trigger != domain.TriggerGiftMinimum {
				continue
			}
			if winner == -1 || eventRuleHasHigherPriority(rules[index], rules[winner]) {
				winner = index
			}
		}
	}

	selected := make([]domain.EventRule, 0, len(rules))
	for index, rule := range rules {
		if rule.Trigger == domain.TriggerGiftSpecific || rule.Trigger == domain.TriggerGiftMinimum {
			if index == winner {
				selected = append(selected, rule)
			}
			continue
		}
		selected = append(selected, rule)
	}
	return selected
}

func eventRuleHasHigherPriority(candidate, current domain.EventRule) bool {
	if candidate.Priority != current.Priority {
		return candidate.Priority < current.Priority
	}
	if candidate.CreatedAt.Equal(current.CreatedAt) || candidate.CreatedAt.IsZero() || current.CreatedAt.IsZero() {
		return false
	}
	return candidate.CreatedAt.Before(current.CreatedAt)
}

func (e *Engine) awardActivityPoints(ctx context.Context, event domain.NormalizedEvent, userKey string) {
	if userKey == "" {
		return
	}
	e.mu.Lock()
	settings := e.setup
	user := mergeUser(e.roles[userKey], event.User)
	rate := 0.0
	switch event.Trigger {
	case domain.TriggerGiftSpecific:
		if settings.PointsPerCoinEnabled && event.GiftFinal && event.GiftCoins > 0 {
			rate = float64(event.GiftCoins) * settings.PointsPerCoin
		}
	case domain.TriggerShare:
		if settings.PointsPerShareEnabled {
			rate = settings.PointsPerShare
		}
	case domain.TriggerChat:
		if settings.PointsPerChatMinuteEnabled {
			now := event.ReceivedAt
			if now.IsZero() {
				now = time.Now().UTC()
			}
			if last := e.chatPointAt[userKey]; last.IsZero() || now.Sub(last) >= time.Minute {
				e.chatPointAt[userKey] = now
				rate = settings.PointsPerChatMinute
			}
		}
	}
	if user.Subscriber && settings.SubscriberBonusPercent > 0 {
		rate *= 1 + float64(settings.SubscriberBonusPercent)/100
	}
	if rate <= 0 {
		e.mu.Unlock()
		return
	}
	total := e.pointFractions[userKey] + rate
	whole := int64(total)
	e.pointFractions[userKey] = total - float64(whole)
	e.mu.Unlock()
	if whole <= 0 {
		return
	}
	balance, err := e.repo.AdjustPoints(ctx, userKey, whole, 0, false)
	if err != nil {
		e.monitor.Add("points", "Automatic points failed", err.Error(), "warning")
		return
	}
	e.monitor.Add("points", "Automatic points awarded", fmt.Sprintf("+%d %s · balance %d", whole, settings.CurrencyName, balance), "success")
	e.observePointsAwarded(ctx, whole)
}

func (e *Engine) isDuplicateLocked(event domain.NormalizedEvent) bool {
	key := ""
	if event.ProviderMessageID != 0 {
		key = event.SessionID + ":" + strconv.FormatInt(event.ProviderMessageID, 10)
	} else if event.GiftGroupID != 0 {
		key = fmt.Sprintf("%s:gift:%d:%d:%d", event.SessionID, event.GiftGroupID, event.GiftCount, event.GiftCoins)
	}
	if key == "" {
		return false
	}
	if _, ok := e.dedupe[key]; ok {
		return true
	}
	e.dedupe[key] = struct{}{}
	e.dedupeOrder = append(e.dedupeOrder, key)
	if len(e.dedupeOrder) > 50000 {
		old := e.dedupeOrder[0]
		e.dedupeOrder = e.dedupeOrder[1:]
		delete(e.dedupe, old)
	}
	return false
}

func triggerMatches(trigger domain.TriggerType, event domain.NormalizedEvent, isFirst bool) bool {
	switch trigger {
	case domain.TriggerFirstActivity:
		return isFirst
	case domain.TriggerGiftMinimum, domain.TriggerGiftSpecific:
		return event.Trigger == domain.TriggerGiftSpecific
	case domain.TriggerCommand:
		return event.Trigger == domain.TriggerChat
	default:
		return trigger == event.Trigger
	}
}

func conditionMatches(rule domain.EventRule, event domain.NormalizedEvent) bool {
	switch rule.Trigger {
	case domain.TriggerLikes:
		required, _ := strconv.Atoi(strings.TrimSpace(rule.Condition))
		if required <= 0 {
			required = 15
		}
		return event.LikeCount >= required
	case domain.TriggerCommand:
		command := strings.TrimSpace(rule.Condition)
		if command == "" {
			command = "!command"
		}
		first := strings.Fields(strings.TrimSpace(event.Comment))
		return len(first) > 0 && strings.EqualFold(first[0], command)
	case domain.TriggerGiftMinimum:
		minimum, _ := strconv.ParseInt(strings.TrimSpace(rule.Condition), 10, 64)
		if minimum <= 0 {
			minimum = 1
		}
		return event.GiftCoins >= minimum
	case domain.TriggerGiftSpecific:
		wanted := strings.TrimSpace(rule.Condition)
		return wanted == "" || strings.EqualFold(wanted, event.GiftName) || wanted == strconv.FormatInt(event.GiftID, 10)
	case domain.TriggerSubscriberEmote, domain.TriggerFanSticker:
		return rule.Condition == "" || strings.EqualFold(rule.Condition, event.EmoteID)
	case domain.TriggerShopPurchase:
		return rule.Condition == "" || strings.Contains(strings.ToLower(event.ProductName), strings.ToLower(rule.Condition))
	default:
		return true
	}
}

func mergeUser(old, current domain.UserContext) domain.UserContext {
	if current.ID == "" {
		current.ID = old.ID
	}
	if current.UniqueID == "" {
		current.UniqueID = old.UniqueID
	}
	if current.Nickname == "" {
		current.Nickname = old.Nickname
	}
	current.Follower = current.Follower || old.Follower
	current.Subscriber = current.Subscriber || old.Subscriber
	current.Moderator = current.Moderator || old.Moderator
	current.Gifter = current.Gifter || old.Gifter
	if current.TeamLevel == 0 {
		current.TeamLevel = old.TeamLevel
	}
	return current
}

func (e *Engine) audienceMatches(ctx context.Context, rule domain.EventRule, user domain.UserContext) bool {
	key := user.ID
	if key == "" {
		key = user.UniqueID
	}
	e.mu.RLock()
	cached := mergeUser(e.roles[key], user)
	topID := ""
	var top int64
	for id, value := range e.gifts {
		if value > top {
			top = value
			topID = id
		}
	}
	e.mu.RUnlock()
	switch rule.Audience {
	case domain.AudienceEveryone:
		return true
	case domain.AudienceFollower:
		return cached.Follower
	case domain.AudienceSubscriber:
		return cached.Subscriber
	case domain.AudienceModerator:
		return cached.Moderator
	case domain.AudienceTopGifter:
		return key != "" && key == topID
	case domain.AudienceSpecificUser:
		return strings.EqualFold(strings.TrimPrefix(rule.AudienceValue, "@"), cached.UniqueID) || rule.AudienceValue == cached.ID
	default:
		_ = ctx
		return false
	}
}

func (e *Engine) executeRule(ctx context.Context, rule domain.EventRule, event domain.NormalizedEvent, executedActions map[string]struct{}) {
	ids := append([]string{}, rule.AllActionIDs...)
	if len(rule.RandomActionIDs) > 0 {
		ids = append(ids, rule.RandomActionIDs[rand.Intn(len(rule.RandomActionIDs))])
	}
	for _, id := range ids {
		if _, ok := executedActions[id]; ok {
			continue
		}
		executedActions[id] = struct{}{}
		if err := e.ExecuteAction(ctx, id, event); err != nil {
			e.monitor.Add("action", "Action rejected", err.Error(), "warning")
		}
	}
}

func (e *Engine) ExecuteAction(ctx context.Context, id string, event domain.NormalizedEvent) error {
	e.mu.RLock()
	enabled := e.enabled
	action, ok := e.actions[id]
	e.mu.RUnlock()
	if !enabled {
		return fmt.Errorf("actions are disabled")
	}
	if !ok {
		return fmt.Errorf("action %s not found", id)
	}
	if !action.Enabled {
		return fmt.Errorf("action %s is disabled", action.Name)
	}
	runs := e.actionRunCount(action, event)
	for run := 0; run < runs; run++ {
		if err := e.executeActionOnce(ctx, action, event); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) actionRunCount(action domain.Action, event domain.NormalizedEvent) int {
	if event.Trigger != domain.TriggerGiftSpecific {
		return 1
	}
	if action.RepeatGiftCombo {
		if event.GiftCount <= 0 {
			return 0
		}
		return event.GiftCount
	}

	key := giftComboActionKey(action.ID, event)
	e.mu.Lock()
	defer e.mu.Unlock()
	_, active := e.activeGiftCombos[key]
	if event.GiftFinal {
		if active {
			delete(e.activeGiftCombos, key)
			return 0
		}
		return 1
	}
	if active {
		return 0
	}
	e.activeGiftCombos[key] = struct{}{}
	return 1
}

func giftComboActionKey(actionID string, event domain.NormalizedEvent) string {
	userKey := event.User.ID
	if userKey == "" {
		userKey = event.User.UniqueID
	}
	giftKey := strconv.FormatInt(event.GiftID, 10)
	if event.GiftID == 0 {
		giftKey = strings.ToLower(strings.TrimSpace(event.GiftName))
	}
	return fmt.Sprintf("%s:%s:%d:%s:%s", actionID, event.SessionID, event.GiftGroupID, userKey, giftKey)
}

func (e *Engine) executeActionOnce(ctx context.Context, action domain.Action, event domain.NormalizedEvent) error {
	e.mu.RLock()
	executor := e.effectExecutor
	e.mu.RUnlock()
	now := time.Now()
	userKey := event.User.ID
	if userKey == "" {
		userKey = event.User.UniqueID
	}
	e.mu.Lock()
	if until := e.globalCooldown[action.ID]; until.After(now) {
		e.mu.Unlock()
		return fmt.Errorf("%s is on global cooldown", action.Name)
	}
	userCooldownKey := action.ID + ":" + userKey
	if userKey != "" {
		if until := e.userCooldown[userCooldownKey]; until.After(now) {
			e.mu.Unlock()
			return fmt.Errorf("%s is on user cooldown", action.Name)
		}
	}
	if action.GlobalCooldown > 0 {
		e.globalCooldown[action.ID] = now.Add(time.Duration(action.GlobalCooldown) * time.Second)
	}
	if userKey != "" && action.UserCooldown > 0 {
		e.userCooldown[userCooldownKey] = now.Add(time.Duration(action.UserCooldown) * time.Second)
	}
	e.mu.Unlock()
	if (action.PointsAdd > 0 || action.PointsRemove > 0) && userKey != "" {
		if _, err := e.repo.AdjustPoints(ctx, userKey, action.PointsAdd, action.PointsRemove, false); err != nil {
			return fmt.Errorf("points: %w", err)
		}
		e.observePointsAwarded(ctx, action.PointsAdd)
	}
	job := domain.ExecutionJob{ID: uuid.NewString(), ActionID: action.ID, Name: action.Name, Screen: action.Screen, Duration: action.Duration, Volume: action.Volume, Effects: append([]domain.EffectType(nil), action.Effects...), Settings: cloneSettings(action.EffectSettings), Context: eventContext(event), CreatedAt: now.UTC()}
	overlayEffects := domain.OverlayEffects(action.Effects)
	if len(overlayEffects) > 0 {
		overlayJob := job
		overlayJob.Effects = overlayEffects
		if err := e.overlay.Enqueue(overlayJob); err != nil {
			return fmt.Errorf("overlay: %w", err)
		}
	}
	if executor != nil {
		if err := executor(ctx, job); err != nil {
			return err
		}
	}
	e.monitor.Add("action", "Action executed", action.Name, "success")
	return nil
}

func cloneSettings(source map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
func eventContext(event domain.NormalizedEvent) map[string]string {
	return map[string]string{"username": event.User.UniqueID, "nickname": event.User.Nickname, "comment": event.Comment, "giftname": event.GiftName, "giftcount": strconv.Itoa(event.GiftCount)}
}
