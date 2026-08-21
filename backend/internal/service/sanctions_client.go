package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type OSMatchQuery struct {
	Schema     string            `json:"schema"`
	Properties OSMatchQueryProps `json:"properties"`
}

type OSOwnershipLink struct {
	Schema     string `json:"schema"`
	Properties struct {
		Owner      []string `json:"owner"`
		Asset      []string `json:"asset"`
		Percentage []string `json:"percentage"`
	} `json:"properties"`
}

type OSEntityResponse struct {
	ID         string `json:"id"`
	Schema     string `json:"schema"`
	Properties struct {
		Name      []string          `json:"name"`
		Topics    []string          `json:"topics"`
		Ownership []OSOwnershipLink `json:"ownership"`
		Datasets  []string          `json:"datasets,omitempty"`
	} `json:"properties"`
}

type OSMatchQueryProps struct {
	Name         []string `json:"name"`
	Country      []string `json:"country,omitempty"`
	Jurisdiction []string `json:"jurisdiction,omitempty"`
	BirthDate    []string `json:"birthDate,omitempty"`
	Nationality  []string `json:"nationality,omitempty"`
	ImoNumber    []string `json:"imoNumber,omitempty"`
}

type OSMatchRequest struct {
	Queries map[string]OSMatchQuery `json:"queries"`
}

type OSMatchResult struct {
	ID         string             `json:"id"`
	Caption    string             `json:"caption"`
	Schema     string             `json:"schema"`
	Score      float64            `json:"score"`
	Match      bool               `json:"match"`
	Datasets   []string           `json:"datasets"`
	Properties OSResultProperties `json:"properties"`
}

type OSResultProperties struct {
	Name    []string `json:"name"`
	Alias   []string `json:"alias"`
	Country []string `json:"country"`
	Topics  []string `json:"topics"`
	Program []string `json:"program"`
	Notes   []string `json:"notes"`
}

type OSQueryResponse struct {
	Results []OSMatchResult `json:"results"`
}

type OSMatchResponse struct {
	Responses map[string]OSQueryResponse `json:"responses"`
}

type OpenSanctionsClient struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func NewOpenSanctionsClient() *OpenSanctionsClient {
	baseURL := os.Getenv("OPENSANCTIONS_API_URL")
	if baseURL == "" {
		baseURL = "https://api.opensanctions.org"
	}

	apiKey := os.Getenv("OPENSANCTIONS_API_KEY")

	return &OpenSanctionsClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *OpenSanctionsClient) MatchEntity(name string, schema string, country string) ([]OSMatchResult, error) {
	url := fmt.Sprintf("%s/match/default?algorithm=logic-v2&threshold=0.80", c.BaseURL)

	props := OSMatchQueryProps{
		Name: []string{name},
	}
	if country != "" {
		props.Country = []string{country}
	}

	reqBody := OSMatchRequest{
		Queries: map[string]OSMatchQuery{
			"q1": {
				Schema:     schema,
				Properties: props,
			},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal match request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("ApiKey %s", c.APIKey))
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("opensanctions API returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var matchResp OSMatchResponse
	if err := json.NewDecoder(resp.Body).Decode(&matchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	queryResp, ok := matchResp.Responses["q1"]
	if !ok {
		return []OSMatchResult{}, nil
	}

	return queryResp.Results, nil
}

func (c *OpenSanctionsClient) IsHealthy() bool {
	url := fmt.Sprintf("%s/health", c.BaseURL)

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == 200
}

func (c *OpenSanctionsClient) GetEntity(entityID string) (*OSEntityResponse, error) {
	url := fmt.Sprintf("%s/entities/%s?nested=true", c.BaseURL, entityID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("ApiKey %s", c.APIKey))
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, nil // Entity not found
	}
	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("opensanctions API returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var entity OSEntityResponse
	if err := json.NewDecoder(resp.Body).Decode(&entity); err != nil {
		return nil, fmt.Errorf("failed to decode entity response: %w", err)
	}

	return &entity, nil
}
