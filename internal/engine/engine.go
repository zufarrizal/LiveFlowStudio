package engine

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/apperrors"
	"LiveFlowStudio/internal/domain"
	"github.com/google/uuid"
)

type Repository interface {
	ActionsEnabled(context.Context) (bool, error)
	RepeatGiftComboDelaySeconds(context.Context) (float64, error)
	ListActions(context.Context) ([]domain.Action, error)
	ListEventRules(context.Context) ([]domain.EventRule, error)
}

type Overlay interface {
	Enqueue(domain.ExecutionJob) error
}
type ContextOverlay interface {
	EnqueueContext(context.Context, domain.ExecutionJob) error
}
type Monitor interface {
	Add(kind, title, detail, status string)
}

type EffectExecutor func(context.Context, domain.ExecutionJob) error
type EffectObserver func(domain.ExecutionJob, int, domain.EffectType, domain.ActionExecutionStatus, string)
type JobDispatcher func(context.Context, domain.ExecutionJob) error

const (
	defaultLikeThreshold           = 15
	maxLikeAccumulatorEntries      = 10000
	maxLikeRuleExecutionsPerPacket = 100
)

type likeAccumulatorKey struct {
	sessionID string
	ruleID    string
	viewerID  string
}

type likeAccumulatorState struct {
	remainder int64
	threshold int64
	lastSeen  time.Time
}

type cooldownReservation struct {
	actionID    string
	userKey     string
	globalUntil time.Time
	userUntil   time.Time
}

type Engine struct {
	repo                    Repository
	overlay                 Overlay
	monitor                 Monitor
	capabilities            domain.CapabilitySet
	mu                      sync.RWMutex
	enabled                 bool
	repeatComboDelaySeconds float64
	actions                 map[string]domain.Action
	rules                   []domain.EventRule
	dedupe                  map[string]struct{}
	dedupeOrder             []string
	followedViewers         map[string]struct{}
	firstActivity           map[string]struct{}
	roles                   map[string]domain.UserContext
	gifts                   map[string]int64
	globalCooldown          map[string]time.Time
	userCooldown            map[string]time.Time
	activeGiftCombos        map[string]struct{}
	repeatGiftCombos        map[string]struct{}
	likeAccumulators        map[likeAccumulatorKey]likeAccumulatorState
	cooldownJobs            map[string]cooldownReservation
	effectExecutor          EffectExecutor
	effectObserver          EffectObserver
	jobDispatcher           JobDispatcher
}

func New(repo Repository, overlay Overlay, monitor Monitor, capabilities domain.CapabilitySet) *Engine {
	return &Engine{repo: repo, overlay: overlay, monitor: monitor, capabilities: capabilities, actions: map[string]domain.Action{}, dedupe: map[string]struct{}{}, followedViewers: map[string]struct{}{}, firstActivity: map[string]struct{}{}, roles: map[string]domain.UserContext{}, gifts: map[string]int64{}, globalCooldown: map[string]time.Time{}, userCooldown: map[string]time.Time{}, activeGiftCombos: map[string]struct{}{}, repeatGiftCombos: map[string]struct{}{}, likeAccumulators: map[likeAccumulatorKey]likeAccumulatorState{}, cooldownJobs: map[string]cooldownReservation{}}
}

func (e *Engine) Refresh(ctx context.Context) error {
	enabled, err := e.repo.ActionsEnabled(ctx)
	if err != nil {
		return err
	}
	repeatComboDelaySeconds, err := e.repo.RepeatGiftComboDelaySeconds(ctx)
	if err != nil {
		return err
	}
	if err := domain.ValidateRepeatGiftComboDelaySeconds(repeatComboDelaySeconds); err != nil {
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
	actionMap := make(map[string]domain.Action, len(actions))
	for _, action := range actions {
		actionMap[action.ID] = action
	}
	e.mu.Lock()
	e.enabled = enabled
	e.repeatComboDelaySeconds = repeatComboDelaySeconds
	e.actions = actionMap
	e.rules = rules
	activeLikeRules := make(map[string]struct{})
	for _, rule := range rules {
		if rule.Active && rule.Trigger == domain.TriggerLikes {
			activeLikeRules[rule.ID] = struct{}{}
		}
	}
	for key := range e.likeAccumulators {
		if _, ok := activeLikeRules[key.ruleID]; !ok {
			delete(e.likeAccumulators, key)
		}
	}
	e.mu.Unlock()
	return nil
}
func (e *Engine) SetEnabled(enabled bool) { e.mu.Lock(); e.enabled = enabled; e.mu.Unlock() }
func (e *Engine) SetEffectExecutor(executor EffectExecutor) {
	e.mu.Lock()
	e.effectExecutor = executor
	e.mu.Unlock()
}
func (e *Engine) SetEffectObserver(observer EffectObserver) {
	e.mu.Lock()
	e.effectObserver = observer
	e.mu.Unlock()
}
func (e *Engine) SetJobDispatcher(dispatcher JobDispatcher) {
	e.mu.Lock()
	e.jobDispatcher = dispatcher
	e.mu.Unlock()
}
func (e *Engine) ResetSession() {
	e.mu.Lock()
	e.dedupe = map[string]struct{}{}
	e.dedupeOrder = nil
	e.followedViewers = map[string]struct{}{}
	e.firstActivity = map[string]struct{}{}
	e.roles = map[string]domain.UserContext{}
	e.gifts = map[string]int64{}
	e.globalCooldown = map[string]time.Time{}
	e.userCooldown = map[string]time.Time{}
	e.activeGiftCombos = map[string]struct{}{}
	e.repeatGiftCombos = map[string]struct{}{}
	e.likeAccumulators = map[likeAccumulatorKey]likeAccumulatorState{}
	e.cooldownJobs = map[string]cooldownReservation{}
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
	if followKey := followViewerKey(event); followKey != "" {
		if _, followed := e.followedViewers[followKey]; followed {
			e.mu.Unlock()
			e.monitor.Add("event", "Repeated follow ignored", event.User.UniqueID, "neutral")
			return
		}
		e.followedViewers[followKey] = struct{}{}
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
	matchedRules := make([]domain.EventRule, 0)
	for _, rule := range rules {
		if !e.ruleMatchesEvent(ctx, rule, event, isFirst) {
			continue
		}
		matchedRules = append(matchedRules, rule)
	}
	if event.Trigger == domain.TriggerGiftSpecific {
		matchedRules = selectWinningGiftRule(matchedRules)
	} else if event.Trigger == domain.TriggerSaweriaDonation || event.Trigger == domain.TriggerSaweriaMediaShare {
		matchedRules = selectWinningSaweriaRule(matchedRules)
	}
	triggeredRules := len(matchedRules)
	if event.Trigger == domain.TriggerLikes {
		triggeredRules = e.executeLikeRules(ctx, matchedRules, event)
	} else {
		for _, rule := range matchedRules {
			e.executeRule(ctx, rule, event, map[string]struct{}{})
		}
	}
	e.monitor.Add("event", "Event processed", fmt.Sprintf("%s · %d rule(s)", event.Trigger, triggeredRules), "success")
}

func followViewerKey(event domain.NormalizedEvent) string {
	if event.Simulated || event.Trigger != domain.TriggerFollow {
		return ""
	}
	sessionID := strings.TrimSpace(event.SessionID)
	if sessionID == "" {
		return ""
	}
	userID := strings.TrimSpace(event.User.ID)
	if userID != "" {
		return sessionID + ":follow:id:" + userID
	}
	username := strings.ToLower(strings.TrimSpace(event.User.UniqueID))
	if username == "" {
		return ""
	}
	return sessionID + ":follow:username:" + username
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
	if rule.Trigger == domain.TriggerLikes {
		return event.LikeCount > 0
	}
	return conditionMatches(rule, event)
}

func (e *Engine) executeLikeRules(ctx context.Context, rules []domain.EventRule, event domain.NormalizedEvent) int {
	if len(rules) == 0 || event.LikeCount <= 0 {
		return 0
	}

	now := time.Now()
	runCounts := make([]int, len(rules))
	maxRuns := 0
	triggeredRules := 0
	burstLimited := false
	for index, rule := range rules {
		runs, limited := e.consumeViewerLikes(rule, event, now)
		runCounts[index] = runs
		burstLimited = burstLimited || limited
		if runs > 0 {
			triggeredRules++
		}
		if runs > maxRuns {
			maxRuns = runs
		}
	}

	executions := 0
	for run := 0; run < maxRuns; run++ {
		for index, rule := range rules {
			if runCounts[index] > run {
				if executions >= maxLikeRuleExecutionsPerPacket {
					burstLimited = true
					break
				}
				e.executeRule(ctx, rule, event, map[string]struct{}{})
				executions++
			}
		}
		if executions >= maxLikeRuleExecutionsPerPacket {
			break
		}
	}
	if burstLimited {
		e.monitor.Add("event", "Likes burst limited", fmt.Sprintf("Maximum %d Event executions were accepted from one Likes packet", maxLikeRuleExecutionsPerPacket), "warning")
	}
	return triggeredRules
}

func (e *Engine) consumeViewerLikes(rule domain.EventRule, event domain.NormalizedEvent, now time.Time) (int, bool) {
	if event.LikeCount <= 0 {
		return 0, false
	}
	viewerID := likeViewerID(event.User)
	if viewerID == "" {
		return 0, false
	}

	threshold := int64(likeThreshold(rule))
	key := likeAccumulatorKey{
		sessionID: strings.TrimSpace(event.SessionID),
		ruleID:    rule.ID,
		viewerID:  viewerID,
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	state, exists := e.likeAccumulators[key]
	if !exists || state.threshold != threshold {
		if !exists && len(e.likeAccumulators) >= maxLikeAccumulatorEntries {
			e.evictOldestLikeAccumulatorLocked()
		}
		state = likeAccumulatorState{threshold: threshold}
	}
	state.remainder += int64(event.LikeCount)
	runs := state.remainder / threshold
	state.remainder %= threshold
	state.lastSeen = now
	e.likeAccumulators[key] = state
	if runs > maxLikeRuleExecutionsPerPacket {
		return maxLikeRuleExecutionsPerPacket, true
	}
	return int(runs), false
}

func (e *Engine) evictOldestLikeAccumulatorLocked() {
	var oldestKey likeAccumulatorKey
	var oldestTime time.Time
	found := false
	for key, state := range e.likeAccumulators {
		if !found || state.lastSeen.Before(oldestTime) {
			oldestKey = key
			oldestTime = state.lastSeen
			found = true
		}
	}
	if found {
		delete(e.likeAccumulators, oldestKey)
	}
}

func likeViewerID(user domain.UserContext) string {
	if id := strings.TrimSpace(user.ID); id != "" {
		return "id:" + id
	}
	if username := strings.TrimSpace(strings.TrimPrefix(user.UniqueID, "@")); username != "" {
		return "username:" + strings.ToLower(username)
	}
	return ""
}

func likeThreshold(rule domain.EventRule) int {
	required, _ := strconv.Atoi(strings.TrimSpace(rule.Condition))
	if required <= 0 {
		return defaultLikeThreshold
	}
	return required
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

func selectWinningSaweriaRule(rules []domain.EventRule) []domain.EventRule {
	winner := -1
	for index := range rules {
		if rules[index].Trigger != domain.TriggerSaweria && rules[index].Trigger != domain.TriggerSaweriaDonation && rules[index].Trigger != domain.TriggerSaweriaMediaShare {
			continue
		}
		if winner == -1 || eventRuleHasHigherPriority(rules[index], rules[winner]) {
			winner = index
		}
	}
	selected := make([]domain.EventRule, 0, len(rules))
	for index, rule := range rules {
		if rule.Trigger == domain.TriggerSaweria || rule.Trigger == domain.TriggerSaweriaDonation || rule.Trigger == domain.TriggerSaweriaMediaShare {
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

func (e *Engine) isDuplicateLocked(event domain.NormalizedEvent) bool {
	key := ""
	if strings.TrimSpace(event.ProviderEventID) != "" {
		key = event.SessionID + ":event:" + strings.TrimSpace(event.ProviderEventID)
	} else if event.ProviderMessageID != 0 {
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
	case domain.TriggerSaweria:
		return event.Trigger == domain.TriggerSaweriaDonation || event.Trigger == domain.TriggerSaweriaMediaShare
	case domain.TriggerSaweriaDonation:
		return event.Trigger == domain.TriggerSaweriaDonation
	case domain.TriggerSaweriaMediaShare:
		return event.Trigger == domain.TriggerSaweriaMediaShare
	case domain.TriggerCommand:
		return event.Trigger == domain.TriggerChat
	default:
		return trigger == event.Trigger
	}
}

func conditionMatches(rule domain.EventRule, event domain.NormalizedEvent) bool {
	switch rule.Trigger {
	case domain.TriggerLikes:
		return event.LikeCount >= likeThreshold(rule)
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
	case domain.TriggerSaweria, domain.TriggerSaweriaDonation, domain.TriggerSaweriaMediaShare:
		condition := domain.ParseSaweriaRuleCondition(rule.Trigger, rule.Condition)
		if event.Trigger == domain.TriggerSaweriaDonation && !condition.Alert {
			return false
		}
		if event.Trigger == domain.TriggerSaweriaMediaShare && !condition.MediaShare {
			return false
		}
		return saweriaAmountMatches(condition.Amount, event.SaweriaAmount)
	default:
		return true
	}
}

func saweriaAmountMatches(condition string, amount int64) bool {
	condition = strings.TrimSpace(strings.ToLower(condition))
	if condition == "" || condition == "any" {
		return true
	}
	parts := strings.Split(condition, ":")
	if len(parts) < 2 {
		return false
	}
	minimum, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return false
	}
	switch parts[0] {
	case "minimum":
		return amount >= minimum
	case "exact":
		return amount == minimum
	case "range":
		if len(parts) != 3 {
			return false
		}
		maximum, err := strconv.ParseInt(parts[2], 10, 64)
		return err == nil && amount >= minimum && amount <= maximum
	default:
		return false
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
	action, err := e.executableAction(id)
	if err != nil {
		return err
	}
	runs := e.actionRunCount(action, event)
	bypassCooldown := false
	repeatComboKey := ""
	if action.RepeatGiftCombo && event.Trigger == domain.TriggerGiftSpecific {
		repeatComboKey = giftComboActionKey(action.ID, event)
		e.mu.Lock()
		_, bypassCooldown = e.repeatGiftCombos[repeatComboKey]
		if event.GiftFinal {
			delete(e.repeatGiftCombos, repeatComboKey)
		}
		e.mu.Unlock()
	}
	e.mu.RLock()
	repeatComboDelaySeconds := e.repeatComboDelaySeconds
	e.mu.RUnlock()
	if repeatComboKey == "" {
		repeatComboDelaySeconds = 0
	}
	return e.executeActionRuns(ctx, action, event, runs, bypassCooldown, repeatComboKey, repeatComboDelaySeconds)
}

// ExecuteActionRepeated queues a bounded manual test batch. The first run
// follows normal cooldown rules; after it is accepted, the rest of that same
// batch bypasses the cooldown it just created and shares the paced lane.
func (e *Engine) ExecuteActionRepeated(ctx context.Context, id string, event domain.NormalizedEvent, runs int) error {
	if runs < 1 {
		return fmt.Errorf("Action test count must be at least 1")
	}
	action, err := e.executableAction(id)
	if err != nil {
		return err
	}
	e.mu.RLock()
	repeatComboDelaySeconds := e.repeatComboDelaySeconds
	e.mu.RUnlock()
	if runs == 1 {
		repeatComboDelaySeconds = 0
	}
	return e.executeActionRuns(ctx, action, event, runs, false, "", repeatComboDelaySeconds)
}

func (e *Engine) executableAction(id string) (domain.Action, error) {
	e.mu.RLock()
	enabled := e.enabled
	action, ok := e.actions[id]
	e.mu.RUnlock()
	if !enabled {
		return domain.Action{}, fmt.Errorf("actions are disabled")
	}
	if !ok {
		return domain.Action{}, fmt.Errorf("action %s not found", id)
	}
	if !action.Enabled {
		return domain.Action{}, fmt.Errorf("action %s is disabled", action.Name)
	}
	return action, nil
}

func (e *Engine) executeActionRuns(ctx context.Context, action domain.Action, event domain.NormalizedEvent, runs int, bypassCooldown bool, repeatComboKey string, delaySeconds float64) error {
	for run := 0; run < runs; run++ {
		if err := e.executeActionOnce(ctx, action, event, bypassCooldown, delaySeconds); err != nil {
			return err
		}
		if !bypassCooldown && (runs > 1 || (repeatComboKey != "" && !event.GiftFinal)) {
			if repeatComboKey != "" && !event.GiftFinal {
				e.mu.Lock()
				e.repeatGiftCombos[repeatComboKey] = struct{}{}
				e.mu.Unlock()
			}
			bypassCooldown = true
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

func (e *Engine) executeActionOnce(ctx context.Context, action domain.Action, event domain.NormalizedEvent, bypassCooldown bool, delaySeconds float64) error {
	e.mu.RLock()
	dispatcher := e.jobDispatcher
	e.mu.RUnlock()
	now := time.Now()
	jobID := uuid.NewString()
	userKey := event.User.ID
	if userKey == "" {
		userKey = event.User.UniqueID
	}
	e.mu.Lock()
	if !bypassCooldown {
		if until := e.globalCooldown[action.ID]; until.After(now) {
			e.mu.Unlock()
			return fmt.Errorf("%s is on global cooldown", action.Name)
		}
	}
	userCooldownKey := action.ID + ":" + userKey
	if !bypassCooldown && userKey != "" {
		if until := e.userCooldown[userCooldownKey]; until.After(now) {
			e.mu.Unlock()
			return fmt.Errorf("%s is on user cooldown", action.Name)
		}
	}
	reservation := cooldownReservation{actionID: action.ID, userKey: userKey}
	if !bypassCooldown && action.GlobalCooldown > 0 {
		reservation.globalUntil = now.Add(time.Duration(action.GlobalCooldown) * time.Second)
		e.globalCooldown[action.ID] = reservation.globalUntil
	}
	if !bypassCooldown && userKey != "" && action.UserCooldown > 0 {
		reservation.userUntil = now.Add(time.Duration(action.UserCooldown) * time.Second)
		e.userCooldown[userCooldownKey] = reservation.userUntil
	}
	if !reservation.globalUntil.IsZero() || !reservation.userUntil.IsZero() {
		e.cooldownJobs[jobID] = reservation
	}
	e.mu.Unlock()
	job := domain.ExecutionJob{ID: jobID, ActionID: action.ID, Name: action.Name, Screen: action.Screen, Duration: action.Duration, Volume: action.Volume, Effects: domain.ActiveActionEffects(action), Settings: cloneSettings(action.EffectSettings), Context: eventContext(event), CreatedAt: now.UTC()}
	if delaySeconds > 0 {
		job.Context[domain.ExecutionContextPacedSequenceDelaySeconds] = strconv.FormatFloat(delaySeconds, 'f', -1, 64)
	}
	if dispatcher != nil {
		if err := dispatcher(ctx, job); err != nil {
			e.CompleteAction(job.ID, err)
			return fmt.Errorf("queue action %s: %w", action.Name, err)
		}
		return nil
	}
	err := e.ExecuteJob(ctx, job)
	e.CompleteAction(job.ID, err)
	return err
}

// CompleteAction finalizes a cooldown reservation. Successful Actions retain
// their cooldown; rejected or failed Actions release only their own reservation.
func (e *Engine) CompleteAction(jobID string, executionErr error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	reservation, exists := e.cooldownJobs[jobID]
	if !exists {
		return
	}
	delete(e.cooldownJobs, jobID)
	if executionErr == nil {
		return
	}
	if !reservation.globalUntil.IsZero() && e.globalCooldown[reservation.actionID].Equal(reservation.globalUntil) {
		delete(e.globalCooldown, reservation.actionID)
	}
	userCooldownKey := reservation.actionID + ":" + reservation.userKey
	if reservation.userKey != "" && !reservation.userUntil.IsZero() && e.userCooldown[userCooldownKey].Equal(reservation.userUntil) {
		delete(e.userCooldown, userCooldownKey)
	}
}

// ExecuteJob performs a previously prepared Action job. Services may use a
// dispatcher to keep slow integrations away from the TikTok ingest path.
func (e *Engine) ExecuteJob(ctx context.Context, job domain.ExecutionJob) error {
	e.mu.RLock()
	executor := e.effectExecutor
	observer := e.effectObserver
	e.mu.RUnlock()
	report := func(index int, effect domain.EffectType, status domain.ActionExecutionStatus, detail string) {
		if observer != nil {
			observer(job, index, effect, status, detail)
		}
	}
	var overlayFailure error
	var localFailure error
	var workers sync.WaitGroup
	overlayEffects := domain.OverlayEffects(job.Effects)
	if len(overlayEffects) > 0 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index, effect := range job.Effects {
				if domain.IsOverlayEffect(effect) {
					report(index, effect, domain.ActionExecutionRunning, "Sending effect to overlay")
				}
			}
			overlayJob := job
			overlayJob.Effects = overlayEffects
			var err error
			if contextual, ok := e.overlay.(ContextOverlay); ok {
				err = contextual.EnqueueContext(ctx, overlayJob)
			} else {
				err = e.overlay.Enqueue(overlayJob)
			}
			if err != nil {
				for index, effect := range job.Effects {
					if domain.IsOverlayEffect(effect) {
						report(index, effect, domain.ActionExecutionFailed, apperrors.Describe(err))
					}
				}
				overlayFailure = fmt.Errorf("overlay: %w", err)
				return
			}
			for index, effect := range job.Effects {
				if domain.IsOverlayEffect(effect) {
					report(index, effect, domain.ActionExecutionSuccess, "Effect accepted by overlay")
				}
			}
		}()
	}
	if executor != nil {
		workers.Add(1)
		go func() {
			defer workers.Done()
			localFailure = executor(ctx, job)
		}()
	}
	workers.Wait()
	if err := errors.Join(overlayFailure, localFailure); err != nil {
		return err
	}
	e.monitor.Add("action", "Action executed", job.Name, "success")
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
	context := map[string]string{
		"username": event.User.UniqueID, "nickname": event.User.Nickname, "comment": event.Comment,
		"donator": "", "amount": "", "currency": "", "message": "",
		"giftname": event.GiftName, "giftcount": strconv.Itoa(event.GiftCount),
		"mediatype": event.MediaType, "mediatitle": event.MediaTitle, "mediaurl": event.MediaURL,
		"_sessionId": event.SessionID,
	}
	switch event.Trigger {
	case domain.TriggerSaweria, domain.TriggerSaweriaDonation, domain.TriggerSaweriaMediaShare:
		context["username"] = ""
		context["nickname"] = ""
		context["comment"] = ""
		context["donator"] = strings.TrimSpace(event.User.Nickname)
		if context["donator"] == "" {
			context["donator"] = strings.TrimSpace(event.User.UniqueID)
		}
		context["amount"] = strconv.FormatInt(event.SaweriaAmount, 10)
		context["currency"] = event.SaweriaCurrency
		context["message"] = event.Comment
	}
	if event.Simulated && event.SessionID == domain.ActionPreviewSessionID {
		context["username"] = "simulated_user"
		context["nickname"] = "Simulated User"
		context["comment"] = "Test comment"
		context["donator"] = "Test Donator"
		context["amount"] = "10000"
		context["currency"] = "IDR"
		context["message"] = "Test donation message"
		context["giftname"] = "Rose"
		context["giftcount"] = "1"
		context["mediatype"] = domain.SimulatedMediaShareType
		context["mediatitle"] = domain.SimulatedMediaShareTitle
		context["mediaurl"] = domain.SimulatedMediaShareURL
	}
	return context
}
