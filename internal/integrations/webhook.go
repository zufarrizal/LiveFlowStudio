package integrations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"LiveFlowStudio/internal/apperrors"
)

const webhookRequestTimeout = 10 * time.Second

var webhookTemplateVariable = regexp.MustCompile(`\{([a-zA-Z][a-zA-Z0-9_]*)\}`)

var supportedWebhookVariables = map[string]struct{}{
	"username": {}, "nickname": {}, "comment": {},
	"donator": {}, "amount": {}, "currency": {}, "message": {},
	"giftname": {}, "giftcount": {},
	"mediatype": {}, "mediatitle": {}, "mediaurl": {},
}

var sampleWebhookVariables = map[string]string{
	"username": "viewer_name", "nickname": "Viewer Name", "comment": "Hello stream",
	"donator": "Saweria Supporter", "amount": "10000", "currency": "IDR", "message": "Thank you!",
	"giftname": "Rose", "giftcount": "1",
	"mediatype": "yt", "mediatitle": "Simulated MediaShare", "mediaurl": "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
}

func ValidateWebhookURL(urlTemplate string) error {
	_, err := RenderWebhookURL(urlTemplate, sampleWebhookVariables)
	return err
}

func RenderWebhookURL(urlTemplate string, values map[string]string) (string, error) {
	urlTemplate = strings.TrimSpace(urlTemplate)
	if urlTemplate == "" {
		return "", errors.New("webhook URL is required")
	}
	for _, character := range urlTemplate {
		if unicode.IsControl(character) {
			return "", errors.New("webhook URL cannot contain line breaks or control characters")
		}
	}
	for _, match := range webhookTemplateVariable.FindAllStringSubmatch(urlTemplate, -1) {
		if _, supported := supportedWebhookVariables[match[1]]; !supported {
			return "", fmt.Errorf("webhook URL contains unknown event variable %s", match[0])
		}
	}

	schemeEnd := strings.Index(urlTemplate, "://")
	if schemeEnd <= 0 {
		return "", errors.New("webhook URL must start with http:// or https://")
	}
	scheme := strings.ToLower(urlTemplate[:schemeEnd])
	if scheme != "http" && scheme != "https" {
		return "", errors.New("webhook URL must start with http:// or https://")
	}
	rest := urlTemplate[schemeEnd+3:]
	authorityEnd := strings.IndexAny(rest, "/?#")
	authority := rest
	if authorityEnd >= 0 {
		authority = rest[:authorityEnd]
	}
	if strings.TrimSpace(authority) == "" {
		return "", errors.New("webhook URL host is required")
	}
	if webhookTemplateVariable.MatchString(authority) {
		return "", errors.New("webhook URL host cannot contain event variables")
	}

	pathAndMore := ""
	if authorityEnd >= 0 {
		pathAndMore = rest[authorityEnd:]
	}
	fragment := ""
	if hashIndex := strings.IndexByte(pathAndMore, '#'); hashIndex >= 0 {
		fragment = pathAndMore[hashIndex:]
		pathAndMore = pathAndMore[:hashIndex]
	}
	query := ""
	if queryIndex := strings.IndexByte(pathAndMore, '?'); queryIndex >= 0 {
		query = pathAndMore[queryIndex:]
		pathAndMore = pathAndMore[:queryIndex]
	}

	renderedPath := replaceWebhookURLVariables(pathAndMore, values, url.PathEscape)
	renderedQuery := replaceWebhookURLVariables(query, values, url.QueryEscape)
	renderedFragment := replaceWebhookURLVariables(fragment, values, url.QueryEscape)
	rendered := scheme + "://" + authority + renderedPath + renderedQuery + renderedFragment

	parsed, err := url.Parse(rendered)
	if err != nil {
		return "", fmt.Errorf("invalid webhook URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("webhook URL must start with http:// or https://")
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return "", errors.New("webhook URL host is required")
	}
	return parsed.String(), nil
}

func replaceWebhookURLVariables(template string, values map[string]string, escape func(string) string) string {
	return webhookTemplateVariable.ReplaceAllStringFunc(template, func(token string) string {
		key := token[1 : len(token)-1]
		return escape(values[key])
	})
}

func ExecuteWebhook(ctx context.Context, renderedURL string) (int, error) {
	parsed, err := url.Parse(strings.TrimSpace(renderedURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Hostname()) == "" {
		return 0, apperrors.Wrap(apperrors.Configuration, "Webhook URL", errors.New("webhook URL must be a valid http:// or https:// address"))
	}

	requestCtx, cancel := context.WithTimeout(ctx, webhookRequestTimeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(requestCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return 0, apperrors.Wrap(apperrors.Configuration, "build webhook request", err)
	}
	httpReq.Header.Set("User-Agent", "LiveFlowStudio/1.0")

	client := &http.Client{Timeout: webhookRequestTimeout}
	response, err := client.Do(httpReq)
	if err != nil {
		return 0, fmt.Errorf("webhook request: %w", err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response.StatusCode, nil
	}
	snippet := strings.TrimSpace(string(body))
	statusErr := fmt.Errorf("webhook returned HTTP %d", response.StatusCode)
	if snippet != "" {
		statusErr = fmt.Errorf("webhook returned HTTP %d: %s", response.StatusCode, snippet)
	}
	if response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		return response.StatusCode, apperrors.Wrap(apperrors.Temporary, "Webhook request", statusErr)
	}
	return response.StatusCode, apperrors.Wrap(apperrors.Permanent, "Webhook request", statusErr)
}
