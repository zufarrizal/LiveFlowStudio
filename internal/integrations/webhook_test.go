package integrations

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"LiveFlowStudio/internal/apperrors"
)

func TestValidateWebhookTemplate(t *testing.T) {
	validCases := []struct {
		name   string
		url    string
		method string
		body   string
	}{
		{
			name:   "post json with all event variables",
			url:    "https://example.com/webhooks/{username}?gift={giftname}&count={giftcount}",
			method: "post",
			body: `{
				"username": "{username}",
				"nickname": "{nickname}",
				"comment": "{comment}",
				"donator": "{donator}",
				"amount": "{amount}",
				"currency": "{currency}",
				"message": "{message}",
				"mediatype": "{mediatype}",
				"mediatitle": "{mediatitle}",
				"mediaurl": "{mediaurl}",
				"giftname": "{giftname}",
				"giftcount": {giftcount}
			}`,
		},
		{
			name:   "get request with empty body",
			url:    "http://127.0.0.1:8080/hook?user={username}&msg={comment}",
			method: "GET",
			body:   "",
		},
		{
			name:   "plain text payload",
			url:    "https://example.com/notify",
			method: "PUT",
			body:   "[TikTok] {username} sent {giftname} x{giftcount}",
		},
	}

	for _, test := range validCases {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateWebhookTemplate(test.url, test.method, test.body); err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}

	invalidCases := []struct {
		name   string
		url    string
		method string
		body   string
		want   string
	}{
		{name: "empty url", url: "   ", method: "POST", want: "required"},
		{name: "bad scheme", url: "ftp://example.com/hook", method: "POST", want: "http:// or https://"},
		{name: "host variable", url: "https://{username}.example.com/hook", method: "POST", want: "host cannot contain"},
		{name: "control char", url: "https://example.com/hook\nline2", method: "POST", want: "control characters"},
		{name: "unknown url variable", url: "https://example.com/hook?x={unknown}", method: "POST", want: "{unknown}"},
		{name: "unknown body variable", url: "https://example.com/hook", method: "POST", body: `{"x":"{badvar}"}`, want: "{badvar}"},
		{name: "unsupported method", url: "https://example.com/hook", method: "TRACE", want: "unsupported webhook HTTP method"},
	}

	for _, test := range invalidCases {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateWebhookTemplate(test.url, test.method, test.body)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestRenderWebhookRequestEscapesURLAndJSONBody(t *testing.T) {
	values := map[string]string{
		"username":   "alice_99",
		"nickname":   "Alice \"Wonder\"",
		"comment":    "Line1\nLine2 & more",
		"donator":    "Budi",
		"amount":     "25000",
		"currency":   "IDR",
		"message":    "Semangat!",
		"giftname":   "Rose & Heart",
		"giftcount":  "3",
		"mediatype":  "yt",
		"mediatitle": "Cool Video",
		"mediaurl":   "https://www.youtube.com/watch?v=abc&t=10",
	}

	req, err := RenderWebhookRequest(
		"https://example.com/hooks/{username}?comment={comment}&media={mediaurl}",
		"post",
		`{"nickname":"{nickname}","comment":"{comment}","mediaurl":"{mediaurl}","count":{giftcount}}`,
		values,
	)
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != http.MethodPost {
		t.Fatalf("method = %q, want POST", req.Method)
	}
	if req.ContentType != "application/json" {
		t.Fatalf("contentType = %q, want application/json", req.ContentType)
	}
	if !strings.Contains(req.URL, "comment=Line1%0ALine2+%26+more") {
		t.Fatalf("URL query was not properly escaped: %s", req.URL)
	}
	if !strings.Contains(req.URL, "media=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3Dabc%26t%3D10") {
		t.Fatalf("mediaurl query param was not properly escaped: %s", req.URL)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal([]byte(req.Body), &decoded); err != nil {
		t.Fatalf("rendered JSON body is invalid: %v\nbody=%s", err, req.Body)
	}
	if decoded["nickname"] != values["nickname"] {
		t.Fatalf("nickname = %v, want %q", decoded["nickname"], values["nickname"])
	}
	if decoded["comment"] != values["comment"] {
		t.Fatalf("comment = %v, want %q", decoded["comment"], values["comment"])
	}
	if decoded["mediaurl"] != values["mediaurl"] {
		t.Fatalf("mediaurl = %v, want %q", decoded["mediaurl"], values["mediaurl"])
	}
	if decoded["count"] != float64(3) {
		t.Fatalf("count = %v, want 3", decoded["count"])
	}
}

func TestRenderWebhookRequestOmitsBodyForGet(t *testing.T) {
	req, err := RenderWebhookRequest("https://example.com/hook?user={username}", "GET", `{"user":"{username}"}`, map[string]string{"username": "viewer"})
	if err != nil {
		t.Fatal(err)
	}
	if req.Body != "" || req.ContentType != "" {
		t.Fatalf("GET request unexpectedly included body=%q contentType=%q", req.Body, req.ContentType)
	}
}

func TestExecuteWebhookHandlesSuccessAndFailures(t *testing.T) {
	var receivedMethod, receivedContentType, receivedQuery, receivedBody string
	statusToReturn := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedMethod = request.Method
		receivedContentType = request.Header.Get("Content-Type")
		receivedQuery = request.URL.RawQuery
		raw, _ := io.ReadAll(request.Body)
		receivedBody = string(raw)
		writer.WriteHeader(statusToReturn)
		_, _ = writer.Write([]byte("response-body"))
	}))
	defer server.Close()

	req, err := RenderWebhookRequest(server.URL+"/event?u={username}", "POST", `{"gift":"{giftname}"}`, map[string]string{
		"username": "tester",
		"giftname": "Galaxy",
	})
	if err != nil {
		t.Fatal(err)
	}
	code, err := ExecuteWebhook(context.Background(), req)
	if err != nil {
		t.Fatalf("ExecuteWebhook failed: %v", err)
	}
	if code != http.StatusOK || receivedMethod != http.MethodPost || receivedContentType != "application/json" || receivedQuery != "u=tester" || receivedBody != `{"gift":"Galaxy"}` {
		t.Fatalf("unexpected request: code=%d method=%q ct=%q query=%q body=%q", code, receivedMethod, receivedContentType, receivedQuery, receivedBody)
	}

	statusToReturn = http.StatusBadRequest
	_, err = ExecuteWebhook(context.Background(), req)
	if apperrors.KindOf(err) != apperrors.Permanent {
		t.Fatalf("400 error kind = %v (err=%v), want Permanent", apperrors.KindOf(err), err)
	}

	statusToReturn = http.StatusServiceUnavailable
	_, err = ExecuteWebhook(context.Background(), req)
	if apperrors.KindOf(err) != apperrors.Temporary {
		t.Fatalf("503 error kind = %v (err=%v), want Temporary", apperrors.KindOf(err), err)
	}
}
