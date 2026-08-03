package shop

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
	"sync"
	"time"
	"unicode/utf8"

	"LiveFlowStudio/internal/domain"
)

const (
	DefaultBaseURL = "https://teleflow.liveflowstudio.workers.dev"
	maxBodySize    = 1 << 20
	maxProducts    = 200
	cacheTTL       = time.Minute
)

var (
	botUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`)
	productSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

type Client struct {
	baseURL *url.URL
	http    *http.Client
	now     func() time.Time

	mu        sync.RWMutex
	cached    domain.ShopCatalog
	cachedAt  time.Time
	hasCached bool
}

func New() *Client {
	client, err := NewClient(DefaultBaseURL, nil)
	if err != nil {
		panic(err)
	}
	return client
}

func NewClient(rawBaseURL string, httpClient *http.Client) (*Client, error) {
	baseURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(rawBaseURL), "/"))
	if err != nil || baseURL.Host == "" || baseURL.User != nil || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, errors.New("shop base URL must be an absolute URL without credentials, query parameters, or a fragment")
	}
	if baseURL.Scheme != "https" && !(baseURL.Scheme == "http" && isLoopbackHost(baseURL.Hostname())) {
		return nil, errors.New("shop base URL must use HTTPS")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	transportClient := *httpClient
	transportClient.CheckRedirect = func(request *http.Request, _ []*http.Request) error {
		if !sameOrigin(baseURL, request.URL) {
			return errors.New("shop catalog redirected to an untrusted origin")
		}
		return nil
	}
	return &Client{baseURL: baseURL, http: &transportClient, now: time.Now}, nil
}

func (c *Client) Catalog(ctx context.Context, force bool) (domain.ShopCatalog, error) {
	if !force {
		c.mu.RLock()
		if c.hasCached && c.now().Sub(c.cachedAt) < cacheTTL {
			catalog := cloneCatalog(c.cached)
			c.mu.RUnlock()
			return catalog, nil
		}
		c.mu.RUnlock()
	}

	catalog, err := c.fetchCatalog(ctx)
	if err != nil {
		c.mu.RLock()
		if c.hasCached {
			cached := cloneCatalog(c.cached)
			c.mu.RUnlock()
			return cached, nil
		}
		c.mu.RUnlock()
		return domain.ShopCatalog{}, err
	}
	c.mu.Lock()
	c.cached = cloneCatalog(catalog)
	c.cachedAt = c.now()
	c.hasCached = true
	c.mu.Unlock()
	return catalog, nil
}

func (c *Client) fetchCatalog(ctx context.Context) (domain.ShopCatalog, error) {
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/api/store/catalog"})
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return domain.ShopCatalog{}, fmt.Errorf("create shop catalog request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowStudio")
	response, err := c.http.Do(request)
	if err != nil {
		return domain.ShopCatalog{}, fmt.Errorf("load Zal Digital catalog: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
		return domain.ShopCatalog{}, fmt.Errorf("Zal Digital catalog is temporarily unavailable (HTTP %d)", response.StatusCode)
	}
	contentType := strings.ToLower(response.Header.Get("Content-Type"))
	if !strings.HasPrefix(contentType, "application/json") {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog returned an unexpected response")
	}

	var payload struct {
		Products      []domain.ShopProduct `json:"products"`
		BotUsername   string               `json:"botUsername"`
		PaymentsReady bool                 `json:"paymentsReady"`
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize+1))
	if err != nil {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog could not be read")
	}
	if len(body) > maxBodySize {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog response is too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog returned invalid JSON")
	}
	if err := ensureSingleJSONValue(decoder); err != nil {
		return domain.ShopCatalog{}, err
	}
	if len(payload.Products) > maxProducts {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog contains too many products")
	}
	payload.BotUsername = strings.TrimSpace(strings.TrimPrefix(payload.BotUsername, "@"))
	if payload.BotUsername != "" && !botUsernamePattern.MatchString(payload.BotUsername) {
		return domain.ShopCatalog{}, errors.New("Zal Digital catalog returned an invalid Telegram bot username")
	}
	seen := make(map[int]struct{}, len(payload.Products))
	for index := range payload.Products {
		product := &payload.Products[index]
		product.Slug = strings.TrimSpace(product.Slug)
		product.Name = strings.TrimSpace(product.Name)
		product.Description = strings.TrimSpace(product.Description)
		product.Badge = strings.TrimSpace(product.Badge)
		if product.ID < 1 || product.Price < 0 || !productSlugPattern.MatchString(product.Slug) || product.Name == "" {
			return domain.ShopCatalog{}, fmt.Errorf("Zal Digital catalog returned invalid product data at item %d", index+1)
		}
		if !utf8.ValidString(product.Name) || !utf8.ValidString(product.Description) || !utf8.ValidString(product.Badge) || len([]rune(product.Name)) > 160 || len([]rune(product.Description)) > 4000 || len([]rune(product.Badge)) > 80 {
			return domain.ShopCatalog{}, fmt.Errorf("Zal Digital catalog returned oversized or invalid text at item %d", index+1)
		}
		if product.DeliveryMode != "manual" && product.DeliveryMode != "automatic" {
			return domain.ShopCatalog{}, fmt.Errorf("Zal Digital catalog returned an unsupported delivery mode at item %d", index+1)
		}
		if _, exists := seen[product.ID]; exists {
			return domain.ShopCatalog{}, errors.New("Zal Digital catalog returned duplicate product IDs")
		}
		seen[product.ID] = struct{}{}
	}
	return domain.ShopCatalog{Products: payload.Products, BotUsername: payload.BotUsername, PaymentsReady: payload.PaymentsReady}, nil
}

func ensureSingleJSONValue(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("Zal Digital catalog returned an invalid response")
	}
	return nil
}

func cloneCatalog(value domain.ShopCatalog) domain.ShopCatalog {
	value.Products = append([]domain.ShopProduct(nil), value.Products...)
	return value
}

func sameOrigin(left, right *url.URL) bool {
	return left.Scheme == right.Scheme && strings.EqualFold(left.Hostname(), right.Hostname()) && left.Port() == right.Port()
}

func isLoopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}
