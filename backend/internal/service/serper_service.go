package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// SerperService provides round-robin API key rotation for Serper.dev calls.
type SerperService struct {
	keys    []string
	counter uint64
	mu      sync.Mutex
}

func NewSerperService() *SerperService {
	raw := os.Getenv("SERPER_API_KEYS")
	if raw == "" {
		raw = os.Getenv("SERPER_API_KEY")
	}

	var keys []string
	for _, k := range strings.Split(raw, ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			keys = append(keys, k)
		}
	}

	log.Printf("SerperService initialized with %d API key(s)", len(keys))
	return &SerperService{keys: keys}
}

func (s *SerperService) nextKey() (string, error) {
	if len(s.keys) == 0 {
		return "", errors.New("no Serper API keys configured")
	}
	idx := atomic.AddUint64(&s.counter, 1)
	return s.keys[idx%uint64(len(s.keys))], nil
}

type serperRequest struct {
	Q string `json:"q"`
}

type SerperOrganicResult struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}

type serperResponse struct {
	Organic []SerperOrganicResult `json:"organic"`
}

// Search queries Google via Serper.dev, automatically rotating keys.
func (s *SerperService) Search(query string, maxResults int) ([]SerperOrganicResult, error) {
	apiKey, err := s.nextKey()
	if err != nil {
		return nil, err
	}

	reqBody := serperRequest{Q: query}
	jsonData, _ := json.Marshal(reqBody)

	req, err := http.NewRequest("POST", "https://google.serper.dev/search", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-KEY", apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("serper API error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var searchResults serperResponse
	if err := json.Unmarshal(bodyBytes, &searchResults); err != nil {
		return nil, fmt.Errorf("serper unmarshal error: %v", err)
	}

	if len(searchResults.Organic) > maxResults {
		searchResults.Organic = searchResults.Organic[:maxResults]
	}

	return searchResults.Organic, nil
}
