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
	endpoint := p.projectURL + "/realtime/v1/api/broadcast/" + url.PathEscape(topic) + "/events/overlay.job"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create cloud overlay request: %w", err)
	}
	request.Header.Set("apikey", p.publishableKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowStudio/1.0")
	response, err := p.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send cloud overlay job: %w", err)
	}
	defer response.Body.Close()
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if readErr != nil {
		return fmt.Errorf("read cloud overlay response: %w", readErr)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("cloud overlay returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}
