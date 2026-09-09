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

func NormalizeOverlayID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) != 8 {
		return ""
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return ""
		}
	}
	return value
}

func validateScreenTarget(overlayID string, screen int) error {
	if NormalizeOverlayID(overlayID) == "" {
		return errors.New("an eight-digit Overlay ID is required for cloud overlay")
	}
	if screen < 1 || screen > 8 {
		return errors.New("cloud overlay screen must be between 1 and 8")
	}
	return nil
}

func validGoalMetric(metric domain.GoalMetric) bool {
	switch metric {
	case domain.GoalLikes, domain.GoalShares, domain.GoalFollows, domain.GoalViewers, domain.GoalCoins,
		domain.GoalSubscribers, domain.GoalCustom1, domain.GoalCustom2, domain.GoalCustom3:
		return true
	default:
		return false
	}
}
