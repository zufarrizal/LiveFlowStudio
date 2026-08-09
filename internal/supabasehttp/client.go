package supabasehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"LiveFlowStudio/internal/redact"
)

type HTTPError struct {
	StatusCode int
	Detail     string
}

// ContactError preserves the underlying transport error for classification
// while preventing net/http from exposing the request URL to the UI.
type ContactError struct {
	ContactName string
	Err         error
}

func (e *ContactError) Error() string {
	contactName := strings.TrimSpace(e.ContactName)
	if contactName == "" {
		contactName = "The requested service"
	}
	return contactName + " is unavailable. Check your internet connection and try again."
}

func (e *ContactError) Unwrap() error { return e.Err }

func (e *HTTPError) Error() string {
	return fmt.Sprintf("Supabase returned HTTP %d: %s", e.StatusCode, redact.Diagnostic(e.Detail))
}

const defaultMaxResponseBytes int64 = 256 << 10

// Options contains the policy that differs between LiveFlow's Supabase
// callers. Authentication and authorization decisions remain with the caller.
type Options struct {
	APIKey           string
	BearerToken      string
	UserAgent        string
	ContactName      string
	MaxResponseBytes int64
	WrapReadError    bool
	ErrorFields      []string
	ExtraHeaders     map[string]string
}

// DoJSON performs the shared JSON request/response lifecycle used by the
// desktop auth, access-control, and Admin clients.
func DoJSON(ctx context.Context, client *http.Client, method, endpoint string, payload, output interface{}, options Options) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	request.Header.Set("apikey", options.APIKey)
	request.Header.Set("Accept", "application/json")
	if options.UserAgent != "" {
		request.Header.Set("User-Agent", options.UserAgent)
	}
	if options.BearerToken != "" {
		request.Header.Set("Authorization", "Bearer "+options.BearerToken)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range options.ExtraHeaders {
		request.Header.Set(key, value)
	}

	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		contactName := strings.TrimSpace(options.ContactName)
		if contactName == "" {
			contactName = "Supabase"
		}
		return &ContactError{ContactName: contactName, Err: err}
	}
	defer response.Body.Close()

	maxResponseBytes := options.MaxResponseBytes
	if maxResponseBytes <= 0 {
		maxResponseBytes = defaultMaxResponseBytes
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		if options.WrapReadError {
			return fmt.Errorf("read Supabase response: %w", err)
		}
		return err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &HTTPError{StatusCode: response.StatusCode, Detail: redact.Diagnostic(errorDetail(responseBody, options.ErrorFields))}
	}
	if output != nil && len(bytes.TrimSpace(responseBody)) > 0 {
		if err := json.Unmarshal(responseBody, output); err != nil {
			return fmt.Errorf("decode Supabase response: %w", err)
		}
	}
	return nil
}

func errorDetail(responseBody []byte, fields []string) string {
	raw := strings.TrimSpace(string(responseBody))
	if fields == nil {
		return raw
	}
	var problem map[string]interface{}
	if json.Unmarshal(responseBody, &problem) == nil {
		for _, field := range fields {
			if value, ok := problem[field].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	if raw != "" {
		return raw
	}
	return "unknown error"
}
