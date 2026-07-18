package cloudoverlay

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"LiveFlowStudio/internal/domain"
)

const DefaultBaseURL = "https://liveflow-overlay.liveflowstudio.workers.dev"

func validateHTTPSOrLocal(value, label string) error {
	parsed, err := url.Parse(value)
	isLocalHTTP := parsed != nil && parsed.Scheme == "http" && (parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost")
	if err != nil || parsed == nil || parsed.Host == "" || (parsed.Scheme != "https" && !isLocalHTTP) {
		return fmt.Errorf("%s must be a valid HTTPS URL", label)
	}
	return nil
}

func NormalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(username), "@")))
}

func validateScreenTarget(username string, screen int) error {
	username = NormalizeUsername(username)
	if username == "" {
		return errors.New("TikTok username is required for cloud overlay")
	}
	if screen < 1 || screen > 8 {
		return errors.New("cloud overlay screen must be between 1 and 8")
	}
	return nil
}

func validGoalMetric(metric domain.GoalMetric) bool {
	switch metric {
	case domain.GoalLikes, domain.GoalShares, domain.GoalFollows, domain.GoalViewers, domain.GoalCoins,
		domain.GoalPoints, domain.GoalSubscribers, domain.GoalCustom1, domain.GoalCustom2, domain.GoalCustom3:
		return true
	default:
		return false
	}
}
