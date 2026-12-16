package integrations

import (
	"bytes"
	"context"
	"encoding/json"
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

type WebhookRequest struct {
	Method      string
	URL         string
	Body        string
	ContentType string
}

func NormalizeWebhookMethod(method string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(method))
	if normalized == "" {
		return http.MethodPost, nil
	}
	switch normalized {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported webhook HTTP method %q", method)
	}
}

func ValidateWebhookTemplate(urlTemplate, method, bodyTemplate string) error {
	_, err := RenderWebhookRequest(urlTemplate, method, bodyTemplate, sampleWebhookVariables)
	return err
}

func RenderWebhookRequest(urlTemplate, method, bodyTemplate string, values map[string]string) (WebhookRequest, error) {
	normalizedMethod, err := NormalizeWebhookMethod(method)
	if err != nil {
		return WebhookRequest{}, err
	}
	renderedURL, err := renderWebhookURL(urlTemplate, values)
	if err != nil {
		return WebhookRequest{}, err
	}
	renderedBody, contentType, err := renderWebhookBody(bodyTemplate, normalizedMethod, values)
	if err != nil {
		return WebhookRequest{}, err
	}
	return WebhookRequest{
		Method:      normalizedMethod,
		URL:         renderedURL,
		Body:        renderedBody,
		ContentType: contentType,
	}, nil
}

func renderWebhookURL(urlTemplate string, values map[string]string) (string, error) {
	urlTemplate = strings.TrimSpace(urlTemplate)
	if urlTemplate == "" {
		return "", errors.New("webhook URL is required")
	}
	for _, character := range urlTemplate {
		if unicode.IsControl(character) {
			return "", errors.New("webhook URL cannot contain line breaks or control characters")
		}
	}
	if err := validateTemplateVariables("webhook URL", urlTemplate); err != nil {
		return "", err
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

	renderedPath := replaceWebhookVariables(pathAndMore, values, url.PathEscape)
	renderedQuery := replaceWebhookVariables(query, values, url.QueryEscape)
	renderedFragment := replaceWebhookVariables(fragment, values, url.QueryEscape)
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

func renderWebhookBody(bodyTemplate, method string, values map[string]string) (string, string, error) {
	if err := validateTemplateVariables("webhook body", bodyTemplate); err != nil {
		return "", "", err
	}
	if method == http.MethodGet || strings.TrimSpace(bodyTemplate) == "" {
		return "", "", nil
	}
	sampleRendered := replaceWebhookVariables(bodyTemplate, sampleWebhookVariables, jsonEscapeString)
	if json.Valid([]byte(sampleRendered)) {
		rendered := replaceWebhookVariables(bodyTemplate, values, jsonEscapeString)
		return rendered, "application/json", nil
	}
	rendered := replaceWebhookVariables(bodyTemplate, values, func(value string) string { return value })
	return rendered, "text/plain; charset=utf-8", nil
}

func validateTemplateVariables(label, template string) error {
	for _, match := range webhookTemplateVariable.FindAllStringSubmatch(template, -1) {
		if _, supported := supportedWebhookVariables[match[1]]; !supported {
			return fmt.Errorf("%s contains unknown event variable %s", label, match[0])
		}
	}
	return nil
}

func replaceWebhookVariables(template string, values map[string]string, transform func(string) string) string {
	return webhookTemplateVariable.ReplaceAllStringFunc(template, func(token string) string {
		key := token[1 : len(token)-1]
		return transform(values[key])
	})
}

func jsonEscapeString(value string) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return ""
	}
	encoded := strings.TrimSuffix(buffer.String(), "\n")
	if len(encoded) >= 2 && encoded[0] == '"' && encoded[len(encoded)-1] == '"' {
		return encoded[1 : len(encoded)-1]
	}
	return encoded
}

func ExecuteWebhook(ctx context.Context, req WebhookRequest) (int, error) {
	normalizedMethod, err := NormalizeWebhookMethod(req.Method)
	if err != nil {
		return 0, apperrors.Wrap(apperrors.Configuration, "Webhook request", err)
	}
	parsed, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Hostname()) == "" {
		return 0, apperrors.Wrap(apperrors.Configuration, "Webhook URL", errors.New("webhook URL must be a valid http:// or https:// address"))
	}

	requestCtx, cancel := context.WithTimeout(ctx, webhookRequestTimeout)
	defer cancel()

	var bodyReader io.Reader
	if normalizedMethod != http.MethodGet && req.Body != "" {
		bodyReader = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(requestCtx, normalizedMethod, parsed.String(), bodyReader)
	if err != nil {
		return 0, apperrors.Wrap(apperrors.Configuration, "build webhook request", err)
	}
	httpReq.Header.Set("User-Agent", "LiveFlowStudio/1.0")
	if bodyReader != nil && strings.TrimSpace(req.ContentType) != "" {
		httpReq.Header.Set("Content-Type", req.ContentType)
	}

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
