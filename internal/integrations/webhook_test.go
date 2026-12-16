package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"LiveFlowStudio/internal/apperrors"
)

func TestValidateWebhookURL(t *testing.T) {
	validCases := []struct {
		name string
		url  string
	}{
		{
			name: "all event variables in path and query",
			url:  "https://example.com/webhooks/{username}?nickname={nickname}&comment={comment}&donator={donator}&amount={amount}&currency={currency}&message={message}&mediatype={mediatype}&mediatitle={mediatitle}&mediaurl={mediaurl}&giftname={giftname}&giftcount={giftcount}",
		},
		{
			name: "localhost url with query variables",
			url:  "http://127.0.0.1:8080/hook?user={username}&msg={comment}",
		},
	}

	for _, test := range validCases {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateWebhookURL(test.url); err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}

	invalidCases := []struct {
		name string
		url  string
		want string
	}{
		{name: "empty url", url: "   ", want: "required"},
		{name: "bad scheme", url: "ftp://example.com/hook", want: "http:// or https://"},
		{name: "host variable", url: "https://{username}.example.com/hook", want: "host cannot contain"},
		{name: "control char", url: "https://example.com/hook\nline2", want: "control characters"},
		{name: "unknown url variable", url: "https://example.com/hook?x={unknown}", want: "{unknown}"},
	}

	for _, test := range invalidCases {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateWebhookURL(test.url)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestRenderWebhookURLEscapesPathAndQuery(t *testing.T) {
	values := map[string]string{
		"username":   "alice_99",
		"nickname":   "Alice Wonder",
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

	rendered, err := RenderWebhookURL("https://example.com/hooks/{nickname}?comment={comment}&media={mediaurl}", values)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "/hooks/Alice%20Wonder?") {
		t.Fatalf("URL path was not properly escaped: %s", rendered)
	}
	if !strings.Contains(rendered, "comment=Line1%0ALine2+%26+more") {
		t.Fatalf("URL query was not properly escaped: %s", rendered)
	}
	if !strings.Contains(rendered, "media=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3Dabc%26t%3D10") {
		t.Fatalf("mediaurl query param was not properly escaped: %s", rendered)
	}
}

func TestExecuteWebhookHandlesSuccessAndFailures(t *testing.T) {
	var receivedMethod, receivedPath, receivedQuery string
	statusToReturn := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedMethod = request.Method
		receivedPath = request.URL.Path
		receivedQuery = request.URL.RawQuery
		writer.WriteHeader(statusToReturn)
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	rendered, err := RenderWebhookURL(server.URL+"/event/{username}?gift={giftname}", map[string]string{
		"username": "tester",
		"giftname": "Galaxy",
	})
	if err != nil {
		t.Fatal(err)
	}
	code, err := ExecuteWebhook(context.Background(), rendered)
	if err != nil {
		t.Fatalf("ExecuteWebhook failed: %v", err)
	}
	if code != http.StatusOK || receivedMethod != http.MethodGet || receivedPath != "/event/tester" || receivedQuery != "gift=Galaxy" {
		t.Fatalf("unexpected request: code=%d method=%q path=%q query=%q", code, receivedMethod, receivedPath, receivedQuery)
	}

	statusToReturn = http.StatusBadRequest
	_, err = ExecuteWebhook(context.Background(), rendered)
	if apperrors.KindOf(err) != apperrors.Permanent {
		t.Fatalf("400 error kind = %v (err=%v), want Permanent", apperrors.KindOf(err), err)
	}

	statusToReturn = http.StatusServiceUnavailable
	_, err = ExecuteWebhook(context.Background(), rendered)
	if apperrors.KindOf(err) != apperrors.Temporary {
		t.Fatalf("503 error kind = %v (err=%v), want Temporary", apperrors.KindOf(err), err)
	}
}
