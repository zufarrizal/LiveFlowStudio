package cloudoverlay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

const DefaultBaseURL = "https://liveflow-overlay.liveflowstudio.workers.dev"

type Publisher struct {
	projectURL     string
	publishableKey string
	baseURL        string
	httpClient     *http.Client
}

type broadcastPayload struct {
	Job        domain.ExecutionJob `json:"job"`
	QueueLimit int                 `json:"queueLimit"`
}

type goalsBroadcastPayload struct {
	Goals []domain.GoalOverlay `json:"goals"`
}

func New(projectURL, publishableKey, baseURL string) (*Publisher, error) {
	projectURL = strings.TrimRight(strings.TrimSpace(projectURL), "/")
	publishableKey = strings.TrimSpace(publishableKey)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if err := validateHTTPSOrLocal(projectURL, "Supabase project URL"); err != nil {
		return nil, err
	}
	if publishableKey == "" {
		return nil, errors.New("Supabase publishable key is required for cloud overlay")
	}
	if err := validateHTTPSOrLocal(baseURL, "cloud overlay URL"); err != nil {
		return nil, err
	}
	return &Publisher{
		projectURL: projectURL, publishableKey: publishableKey, baseURL: baseURL,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}, nil
}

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

func Topic(username string, screen int) (string, error) {
	username = NormalizeUsername(username)
	if username == "" {
		return "", errors.New("TikTok username is required for cloud overlay")
	}
	if screen < 1 || screen > 8 {
		return "", errors.New("cloud overlay screen must be between 1 and 8")
	}
	return "overlay:" + username + ":screen:" + strconv.Itoa(screen), nil
}

func (p *Publisher) ScreenURL(username string, screen int) string {
	username = NormalizeUsername(username)
	if username == "" || screen < 1 || screen > 8 {
		return ""
	}
	return p.baseURL + "/" + url.PathEscape(username) + "/screen/" + strconv.Itoa(screen)
}

func GoalTopic(username string) (string, error) {
	username = NormalizeUsername(username)
	if username == "" {
		return "", errors.New("TikTok username is required for cloud goals")
	}
	return "goals:" + username, nil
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

func (p *Publisher) GoalURL(username string, metric domain.GoalMetric) string {
	username = NormalizeUsername(username)
	if username == "" || !validGoalMetric(metric) {
		return ""
	}
	return p.baseURL + "/" + url.PathEscape(username) + "/goal/" + url.PathEscape(string(metric))
}

func (p *Publisher) PublishGoals(ctx context.Context, username string, goals []domain.GoalOverlay) error {
	topic, err := GoalTopic(username)
	if err != nil {
		return err
	}
	body, err := json.Marshal(goalsBroadcastPayload{Goals: goals})
	if err != nil {
		return fmt.Errorf("encode cloud goals: %w", err)
	}
	return p.publishBroadcast(ctx, topic, "goals.state", body)
}

func (p *Publisher) Publish(ctx context.Context, username string, job domain.ExecutionJob, queueLimit int) error {
	topic, err := Topic(username, job.Screen)
	if err != nil {
		return err
	}
	if queueLimit < 0 {
		queueLimit = 0
	} else if queueLimit > 1000 {
		queueLimit = 1000
	}
	body, err := json.Marshal(broadcastPayload{Job: job, QueueLimit: queueLimit})
	if err != nil {
		return fmt.Errorf("encode cloud overlay job: %w", err)
	}
	return p.publishBroadcast(ctx, topic, "overlay.job", body)
}

func (p *Publisher) publishBroadcast(ctx context.Context, topic, event string, body []byte) error {
	endpoint := p.projectURL + "/realtime/v1/api/broadcast/" + url.PathEscape(topic) + "/events/" + url.PathEscape(event)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create cloud broadcast request: %w", err)
	}
	request.Header.Set("apikey", p.publishableKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowStudio/1.0")
	response, err := p.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send cloud broadcast: %w", err)
	}
	defer response.Body.Close()
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if readErr != nil {
		return fmt.Errorf("read cloud broadcast response: %w", readErr)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("cloud broadcast returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}
