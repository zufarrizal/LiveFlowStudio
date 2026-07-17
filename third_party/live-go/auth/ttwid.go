package auth

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	tthttp "github.com/PirateTok/live-go/http"
)

const (
	ttwidRegisterURL = "https://www.tiktok.com/ttwid/register/"
	tiktokHomeURL    = "https://www.tiktok.com/"
)

// FetchTTWID registers an anonymous TikTok web device and extracts the ttwid
// cookie from the Set-Cookie response header.
// The userAgent parameter overrides the default random UA when non-empty.
// The proxy parameter sets an HTTP/HTTPS proxy when non-empty.
func FetchTTWID(timeout time.Duration, userAgent string, proxy string) (string, error) {
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment}
	if proxy != "" {
		proxyURL, err := url.Parse(proxy)
		if err != nil {
			return "", fmt.Errorf("ttwid: invalid proxy URL: %w", err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return fetchTTWID(client, ttwidRegisterURL, userAgent)
}

func fetchTTWID(client *http.Client, endpoint string, userAgent string) (string, error) {
	registration := `{"aid":1988,"service":"www.tiktok.com","union":false,"unionHost":"","needFid":false,"fid":""}`
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString(registration))
	if err != nil {
		return "", fmt.Errorf("ttwid: build request: %w", err)
	}

	ua := userAgent
	if ua == "" {
		ua = tthttp.RandomUA()
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", tiktokHomeURL[:len(tiktokHomeURL)-1])
	req.Header.Set("Referer", tiktokHomeURL)
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ttwid: register device: %w", err)
	}
	defer resp.Body.Close()

	for _, cookie := range resp.Cookies() {
		if cookie.Name == "ttwid" {
			value := strings.TrimSpace(cookie.Value)
			if value == "" {
				return "", fmt.Errorf("ttwid: empty ttwid cookie value")
			}
			return value, nil
		}
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return "", fmt.Errorf("ttwid: registration returned no cookie (status %d, body %q)", resp.StatusCode, strings.TrimSpace(string(body)))
}
