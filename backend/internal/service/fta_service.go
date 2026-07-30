package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type FtaService struct {
	gemini *GeminiService
}

func NewFtaService(gemini *GeminiService) *FtaService {
	return &FtaService{gemini: gemini}
}

type FTAResult struct {
	FTAName          string `json:"fta_name"`
	Certificate      string `json:"certificate"`
	IssuingAuthority string `json:"issuing_authority"`
}

// LookupFTACertificate queries findrulesoforigin.org and uses Gemini to extract the certificate.
func (s *FtaService) LookupFTACertificate(origin, destination, hsCode string) (*FTAResult, error) {
	// 1. Fetch data from ITC Rules of Origin Facilitator
	url := fmt.Sprintf("https://findrulesoforigin.org/home/compare?importer=%s&exporter=%s&product=%s", destination, origin, hsCode)
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch FTA data: %v", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	htmlContent := string(bodyBytes)
	if len(htmlContent) > 20000 {
		htmlContent = htmlContent[:20000] // Truncate to avoid Gemini token limit
	}

	// 2. Use Gemini to extract the exact FTA and Certificate name
	prompt := fmt.Sprintf(`Analyze this HTML snippet from ITC Rules of Origin Facilitator for a trade from %s to %s for HS code %s.
Extract the relevant Free Trade Agreement (FTA) name and the specific Certificate of Origin required to claim preferential duty.
If multiple exist, pick the most prominent one. If none exist, return empty strings.

Return strictly this JSON format, nothing else:
{
  "fta_name": "Name of the Agreement",
  "certificate": "Name of the Certificate (e.g., Form AI, EUR.1)",
  "issuing_authority": "Who issues it (if mentioned)"
}

HTML Snippet:
%s`, origin, destination, hsCode, htmlContent)

	respText, err := s.gemini.GenerateContent(prompt, false)
	if err != nil {
		return nil, err
	}

	// Clean JSON
	respText = strings.TrimSpace(respText)
	respText = strings.TrimPrefix(respText, "```json")
	respText = strings.TrimPrefix(respText, "```")
	respText = strings.TrimSuffix(respText, "```")

	var result FTAResult
	if err := json.Unmarshal([]byte(respText), &result); err != nil {
		return nil, fmt.Errorf("failed to parse FTA JSON: %v", err)
	}

	return &result, nil
}
