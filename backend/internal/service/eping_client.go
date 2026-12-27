package service

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// EPingHSCodeItem represents a structured HS tag returned on a WTO notification.
type EPingHSCodeItem struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// EPingNotificationItem represents a WTO SPS/TBT notification from ePing.
type EPingNotificationItem struct {
	ID                    string            `json:"id"`
	Area                  string            `json:"area"` // "SPS" or "TBT"
	NotificationType      string            `json:"notificationType"`
	DistributionDate      string            `json:"distributionDate"`
	DocumentSymbol        string            `json:"documentSymbol"`
	NotifyingMember       string            `json:"notifyingMember"`
	NotifyingMemberCode   string            `json:"notifyingMemberCode"`
	TitlePlain            string            `json:"titlePlain"`
	Title                 string            `json:"title"`
	DescriptionPlain      string            `json:"descriptionPlain"`
	Description           string            `json:"description"`
	HsCodeText            string            `json:"hsCodeText"`
	HsCodes               []EPingHSCodeItem `json:"hsCodes"`
	ProductsFreeTextPlain string            `json:"productsFreeTextPlain"`
	ProductsFreeText      string            `json:"productsFreeText"`
	LinkToNotification    string            `json:"linkToNotification"`
	Keywords              []struct {
		Name string `json:"name"`
	} `json:"keywords"`
	Objectives []struct {
		Name string `json:"name"`
	} `json:"objectives"`
}

// EPingSearchResult represents the paginated result from ePing's AzureSearch.
type EPingSearchResult struct {
	Items       []EPingNotificationItem `json:"items"`
	TotalCount  int                     `json:"totalCount"`
	CurrentPage int                     `json:"currentPage"`
	PageSize    int                     `json:"pageSize"`
}

// EPingSearchParams holds query criteria for searching WTO notifications.
type EPingSearchParams struct {
	FreeText        string
	ProductFreeText string
	HSCode          string
	Country         string
	Area            string // "SPS" or "TBT"
	PageSize        int
	CurrentPage     int
}

// EPingClient connects to the official WTO ePing platform (authenticated api.wto.org/eping
// when EPING_API_KEY is configured, falling back gracefully to public epingalert.org/api/v1).
type EPingClient struct {
	baseURL     string
	apiBaseURL  string
	apiKey      string
	httpClient  *http.Client
	hsMu        sync.RWMutex
	hsLoadMu    sync.Mutex
	hsCodeToID  map[string]string
	hsFetchedAt time.Time
}

// NewEPingClient initializes an ePing API client with production safety defaults.
func NewEPingClient() *EPingClient {
	return &EPingClient{
		baseURL:    "https://epingalert.org/api/v1",
		apiBaseURL: "https://api.wto.org/eping",
		apiKey:     strings.TrimSpace(os.Getenv("EPING_API_KEY")),
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

type hsTreeNode struct {
	ID       int          `json:"id"`
	Code     string       `json:"code"`
	Children []hsTreeNode `json:"children"`
}

var nonDigitEPingRegex = regexp.MustCompile(`[^0-9]`)

// ResolveWTOHSIDs translates a raw HS tariff code (e.g. "100630" or "1006") into WTO ePing's
// internal numeric hsProducts tree IDs. Passing raw tariff strings directly to azureSearch/getAll
// is broken upstream because WTO interprets hsCodes=<int> as an internal DB primary key
// (for example, ID 1006 maps to HS 24 Tobacco instead of HS 1006 Rice).
func (c *EPingClient) ResolveWTOHSIDs(rawHS string) ([]string, bool) {
	clean := nonDigitEPingRegex.ReplaceAllString(rawHS, "")
	if len(clean) < 2 {
		return nil, false
	}

	table := c.getOrLoadHSTable()
	if len(table) == 0 {
		return nil, false
	}

	seen := make(map[string]bool)
	var ids []string
	addIfPresent := func(prefix string) {
		if id, ok := table[prefix]; ok && id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	// Prefer deepest specificity only (6-digit -> 4-digit -> 2-digit fallback).
	// Passing parent 4-digit ID alongside 6-digit causes WTO to return sibling 6-digit subheadings
	// (e.g. 843131 escalators when querying 843149 excavator parts), whereas querying the 6-digit ID
	// naturally inherits ancestor 4-digit and 2-digit notices in WTO AzureSearch.
	if len(clean) >= 6 {
		addIfPresent(clean[:6])
	}
	if len(ids) == 0 && len(clean) >= 4 {
		addIfPresent(clean[:4])
	}
	if len(ids) == 0 {
		addIfPresent(clean[:2])
	}
	return ids, len(ids) > 0
}

func (c *EPingClient) getOrLoadHSTable() map[string]string {
	c.hsMu.RLock()
	if len(c.hsCodeToID) > 0 && time.Since(c.hsFetchedAt) < 7*24*time.Hour {
		t := c.hsCodeToID
		c.hsMu.RUnlock()
		return t
	}
	c.hsMu.RUnlock()

	c.hsLoadMu.Lock()
	defer c.hsLoadMu.Unlock()

	c.hsMu.RLock()
	if len(c.hsCodeToID) > 0 && time.Since(c.hsFetchedAt) < 7*24*time.Hour {
		t := c.hsCodeToID
		c.hsMu.RUnlock()
		return t
	}
	c.hsMu.RUnlock()

	version := "HS7"
	verReq, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/hsVersions/getLatestHSVersion", c.baseURL), nil)
	if err == nil {
		verReq.Header.Set("Accept", "application/json")
		verReq.Header.Set("User-Agent", "Revoxim-Compliance-Engine/1.0")
		if verResp, err := c.httpClient.Do(verReq); err == nil {
			if verResp.StatusCode == http.StatusOK {
				var v string
				if json.NewDecoder(verResp.Body).Decode(&v) == nil && strings.TrimSpace(v) != "" {
					version = strings.TrimSpace(v)
				}
			}
			verResp.Body.Close()
		}
	}

	treeURL := fmt.Sprintf("%s/hsProducts/getForTreeSelect?language=1&hsVersionCode=%s", c.baseURL, url.QueryEscape(version))
	req, err := http.NewRequest(http.MethodGet, treeURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Revoxim-Compliance-Engine/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var payload struct {
		Items []hsTreeNode `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || len(payload.Items) == 0 {
		return nil
	}

	table := make(map[string]string, 8192)
	var walk func(nodes []hsTreeNode)
	walk = func(nodes []hsTreeNode) {
		for _, n := range nodes {
			code := nonDigitEPingRegex.ReplaceAllString(n.Code, "")
			if code != "" && n.ID > 0 {
				if _, exists := table[code]; !exists {
					table[code] = strconv.Itoa(n.ID)
				}
			}
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(payload.Items)

	c.hsMu.Lock()
	c.hsCodeToID = table
	c.hsFetchedAt = time.Now()
	c.hsMu.Unlock()
	return table
}

var tagRegex = regexp.MustCompile(`<[^>]*>`)

// CleanText removes HTML tags and decodes entities from WTO text fields.
func CleanText(raw string) string {
	if raw == "" {
		return ""
	}
	stripped := tagRegex.ReplaceAllString(raw, " ")
	decoded := html.UnescapeString(stripped)
	return strings.Join(strings.Fields(decoded), " ")
}

// FetchLatestNotifications returns the most recent global WTO notifications.
func (c *EPingClient) FetchLatestNotifications(limit int) ([]EPingNotificationItem, error) {
	if limit <= 0 {
		limit = 20
	}

	endpoint := fmt.Sprintf("%s/azureSearch/getAll?language=1&pageSize=%d", c.baseURL, limit)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("eping new request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Revoxim-Compliance-Engine/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("eping request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("eping unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var searchResult EPingSearchResult
	if err := json.NewDecoder(resp.Body).Decode(&searchResult); err != nil {
		return nil, fmt.Errorf("eping json decode: %w", err)
	}

	// Clean fields for consumption
	for i := range searchResult.Items {
		item := &searchResult.Items[i]
		if item.TitlePlain == "" && item.Title != "" {
			item.TitlePlain = CleanText(item.Title)
		}
		if item.DescriptionPlain == "" && item.Description != "" {
			item.DescriptionPlain = CleanText(item.Description)
		}
		if item.ProductsFreeTextPlain == "" && item.ProductsFreeText != "" {
			item.ProductsFreeTextPlain = CleanText(item.ProductsFreeText)
		}
		item.DocumentSymbol = strings.TrimSpace(item.DocumentSymbol)
	}

	return searchResult.Items, nil
}

func resolveEPingCountryID(country string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(country))
	if trimmed == "" {
		return ""
	}
	if trimmed == "EU" || trimmed == "EUROPEAN UNION" || trimmed == "U918" {
		return "U918"
	}
	if len(trimmed) == 4 && (trimmed[0] == 'C' || trimmed[0] == 'U') &&
		trimmed[1] >= '0' && trimmed[1] <= '9' &&
		trimmed[2] >= '0' && trimmed[2] <= '9' &&
		trimmed[3] >= '0' && trimmed[3] <= '9' {
		return trimmed
	}
	return resolveWTOMemberCode(trimmed)
}

// SearchNotifications queries WTO notifications matching specified criteria.
func (c *EPingClient) SearchNotifications(params EPingSearchParams) (*EPingSearchResult, error) {
	pageSize := params.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	page := params.CurrentPage
	if page <= 0 {
		page = 1
	}

	q := url.Values{}
	q.Set("language", "1") // English
	q.Set("pageSize", fmt.Sprintf("%d", pageSize))
	q.Set("currentPage", fmt.Sprintf("%d", page))

	if params.FreeText != "" {
		q.Set("freeText", params.FreeText)
	}
	if params.ProductFreeText != "" {
		q.Set("productFreeText", params.ProductFreeText)
	}
	if params.HSCode != "" {
		if wtoIDs, ok := c.ResolveWTOHSIDs(params.HSCode); ok {
			for _, id := range wtoIDs {
				q.Add("hsCodes", id)
			}
		} else if strings.Contains(c.baseURL, "epingalert.org") {
			// Signal error so callers do not cache an HS taxonomy outage as "0 notices" for 24h.
			return nil, fmt.Errorf("eping HS taxonomy unavailable for %s", params.HSCode)
		}
	}

	memberID := resolveEPingCountryID(params.Country)
	if params.Country != "" {
		if memberID != "" {
			q.Set("countryIds", memberID)
		} else {
			return nil, fmt.Errorf("eping unsupported country code: %s", params.Country)
		}
	}
	if params.Area != "" {
		q.Set("areas", strings.ToUpper(params.Area))
	}

	// Prefer the authenticated official WTO ePing gateway when EPING_API_KEY is configured
	// and we have a mapped ISO-3166 numeric member code (e.g. IN=C356, US=C840, AE=C784).
	if c.apiKey != "" && c.apiBaseURL != "" {
		authQ := url.Values{}
		authQ.Set("language", "1")
		authQ.Set("pageSize", fmt.Sprintf("%d", pageSize))
		authQ.Set("currentPage", fmt.Sprintf("%d", page))
		if params.FreeText != "" {
			authQ.Set("freeText", params.FreeText)
		}
		if params.ProductFreeText != "" {
			authQ.Set("productFreeText", params.ProductFreeText)
		}
		for _, id := range q["hsCodes"] {
			authQ.Add("hsCodes", id)
		}
		if params.Area != "" {
			authQ.Set("areas", strings.ToUpper(params.Area))
		}
		countryOK := params.Country == ""
		if memberID != "" {
			authQ.Set("countryIds", memberID)
			countryOK = true
		}
		if countryOK {
			authEndpoint := fmt.Sprintf("%s/notifications/search?%s", strings.TrimRight(c.apiBaseURL, "/"), authQ.Encode())
			if res, err := c.doEPingSearchRequest(authEndpoint, c.apiKey); err == nil {
				return res, nil
			}
		}
	}

	endpoint := fmt.Sprintf("%s/azureSearch/getAll?%s", c.baseURL, q.Encode())
	return c.doEPingSearchRequest(endpoint, "")
}

func (c *EPingClient) doEPingSearchRequest(endpoint, subscriptionKey string) (*EPingSearchResult, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("eping search new request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Revoxim-Compliance-Engine/1.0")
	if subscriptionKey != "" {
		req.Header.Set("Ocp-Apim-Subscription-Key", subscriptionKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("eping search request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("eping search status %d: %s", resp.StatusCode, string(body))
	}

	var result EPingSearchResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("eping search decode: %w", err)
	}

	for i := range result.Items {
		item := &result.Items[i]
		if item.TitlePlain == "" && item.Title != "" {
			item.TitlePlain = CleanText(item.Title)
		}
		if item.DescriptionPlain == "" && item.Description != "" {
			item.DescriptionPlain = CleanText(item.Description)
		}
		if item.ProductsFreeTextPlain == "" && item.ProductsFreeText != "" {
			item.ProductsFreeTextPlain = CleanText(item.ProductsFreeText)
		}
		item.DocumentSymbol = strings.TrimSpace(item.DocumentSymbol)
	}

	return &result, nil
}
