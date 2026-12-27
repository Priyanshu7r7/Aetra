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
	"time"
)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/models"
	primaryGeminiModel   = "gemini-3.6-flash"
	fallbackGeminiModel  = "gemini-3.5-flash-lite"
	geminiCooldownTTL    = 30 * time.Second
)

type geminiModelSpec struct {
	name             string
	disableThinking  bool
}

// GeminiService provides round-robin API key rotation, per-(key,model) rate-limit cooldowns,
// and automatic multi-model failover (gemini-3.6-flash -> gemini-3.5-flash-lite).
type GeminiService struct {
	keys          []string
	counter       uint64
	baseURL       string
	httpClient    *http.Client
	mu            sync.Mutex
	cooldownUntil map[string]time.Time
}

func NewGeminiService() *GeminiService {
	raw := os.Getenv("GEMINI_API_KEYS")
	if raw == "" {
		raw = os.Getenv("GEMINI_API_KEY")
	}

	var keys []string
	for _, k := range strings.Split(raw, ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			keys = append(keys, k)
		}
	}

	log.Printf("GeminiService initialized with %d API key(s)", len(keys))
	return &GeminiService{
		keys:          keys,
		baseURL:       defaultGeminiBaseURL,
		httpClient:    &http.Client{Timeout: 20 * time.Second},
		cooldownUntil: make(map[string]time.Time),
	}
}

func NewGeminiServiceWithConfig(keys []string, baseURL string, httpClient *http.Client) *GeminiService {
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &GeminiService{
		keys:          keys,
		baseURL:       strings.TrimRight(baseURL, "/"),
		httpClient:    httpClient,
		cooldownUntil: make(map[string]time.Time),
	}
}

func (s *GeminiService) isOnCooldown(apiKey, model string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cooldownUntil == nil {
		return false
	}
	until, ok := s.cooldownUntil[apiKey+"|"+model]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(s.cooldownUntil, apiKey+"|"+model)
		return false
	}
	return true
}

func (s *GeminiService) markCooldown(apiKey, model string, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cooldownUntil == nil {
		s.cooldownUntil = make(map[string]time.Time)
	}
	s.cooldownUntil[apiKey+"|"+model] = time.Now().Add(d)
}

type geminiRequest struct {
	Contents         []geminiContent        `json:"contents"`
	GenerationConfig geminiGenerationConfig `json:"generationConfig"`
}

type geminiThinkingConfig struct {
	ThinkingBudget int `json:"thinkingBudget"`
}

type geminiGenerationConfig struct {
	Temperature      float64               `json:"temperature"`
	ResponseMimeType string                `json:"responseMimeType,omitempty"`
	ThinkingConfig   *geminiThinkingConfig `json:"thinkingConfig,omitempty"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

func isTransientGeminiErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "429") ||
		strings.Contains(msg, "RESOURCE_EXHAUSTED") ||
		strings.Contains(msg, "503") ||
		strings.Contains(msg, "UNAVAILABLE") ||
		strings.Contains(msg, "timeout")
}

// GenerateContent calls Gemini with per-key cooldown tracking and automatic multi-model fallback.
func (s *GeminiService) GenerateContent(prompt string, useGrounding bool) (string, error) {
	return s.generateWithFallback(prompt, false)
}

// GenerateJSONContent calls Gemini in strict JSON response mode for structured classifiers (e.g. OSINT),
// disabling unnecessary thinking overhead on gemini-3.6-flash and failing over to gemini-3.5-flash-lite.
func (s *GeminiService) GenerateJSONContent(prompt string) (string, error) {
	return s.generateWithFallback(prompt, true)
}

func (s *GeminiService) generateWithFallback(prompt string, jsonMode bool) (string, error) {
	if len(s.keys) == 0 {
		return "", errors.New("no Gemini API keys configured")
	}

	models := []geminiModelSpec{
		{name: primaryGeminiModel, disableThinking: jsonMode},
		{name: fallbackGeminiModel, disableThinking: false},
	}

	startIdx := int(atomic.AddUint64(&s.counter, 1)) % len(s.keys)
	var lastErr error

	// Pass 1: try healthy (non-cooled) key/model pairs across the fallback chain immediately.
	for _, spec := range models {
		for offset := 0; offset < len(s.keys); offset++ {
			key := s.keys[(startIdx+offset)%len(s.keys)]
			if s.isOnCooldown(key, spec.name) {
				continue
			}
			res, err := s.callGeminiModel(key, spec, prompt, jsonMode)
			if err == nil {
				return res, nil
			}
			lastErr = err
			if isTransientGeminiErr(err) {
				log.Printf("Gemini %s busy/rate-limited, cooling key and failing over: %v", spec.name, err)
				s.markCooldown(key, spec.name, geminiCooldownTTL)
				continue
			}
			// On non-transient error for this model (e.g., 400 on a specific model), try next model instead of aborting.
			break
		}
	}

	// Pass 2: if every healthy slot was cooled down, try the fallback model once with a fresh key after brief backoff.
	if lastErr == nil || isTransientGeminiErr(lastErr) {
		for _, spec := range models {
			key := s.keys[startIdx%len(s.keys)]
			res, err := s.callGeminiModel(key, spec, prompt, jsonMode)
			if err == nil {
				return res, nil
			}
			lastErr = err
		}
	}

	if lastErr != nil {
		return "", fmt.Errorf("all %d Gemini API keys exhausted across models: %w", len(s.keys), lastErr)
	}
	return "", fmt.Errorf("all %d Gemini API keys exhausted after retries", len(s.keys))
}

func (s *GeminiService) callGeminiModel(apiKey string, spec geminiModelSpec, prompt string, jsonMode bool) (string, error) {
	base := s.baseURL
	if base == "" {
		base = defaultGeminiBaseURL
	}
	url := fmt.Sprintf("%s/%s:generateContent?key=%s", base, spec.name, apiKey)

	genCfg := geminiGenerationConfig{
		Temperature: 0.0,
	}
	if jsonMode {
		genCfg.ResponseMimeType = "application/json"
	}
	if spec.disableThinking {
		// Verified live: gemini-3.6-flash accepts thinkingBudget:0 (gemini-3.5-flash-lite must omit it).
		genCfg.ThinkingConfig = &geminiThinkingConfig{ThinkingBudget: 0}
	}

	reqBody := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: prompt},
				},
			},
		},
		GenerationConfig: genCfg,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gemini API error (%s status %d): %s", spec.name, resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}

	var result geminiResponse
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return "", err
	}

	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("no content generated by gemini")
	}

	return result.Candidates[0].Content.Parts[0].Text, nil
}

// CleanJSON strips markdown code fences from Gemini output.
func CleanJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	return strings.TrimSpace(raw)
}
