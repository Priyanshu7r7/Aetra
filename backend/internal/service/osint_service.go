package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

type OSINTResult struct {
	EntityName    string    `json:"entity_name"`
	Risk          string    `json:"risk"`      // 'HIGH', 'MEDIUM', 'LOW', 'UNKNOWN'
	Headlines     []string  `json:"headlines"` // Relevant headlines found
	Source        string    `json:"source"`    // Which trusted domain had the article
	SearchedAt    time.Time `json:"searched_at"`
	GeminiSummary string    `json:"gemini_summary"`
}

// ShouldRunOSINT evaluates if the deal characteristics or previous screening warrants an OSINT scan.
func ShouldRunOSINT(screeningResult ScreeningResult, deal models.LeadProduct) bool {
	// Condition A: Previous screening yielded POSSIBLE
	if screeningResult.Result == "POSSIBLE" {
		return true
	}

	// Condition B: High-value transaction (>50000 in any currency — rough threshold)
	if deal.TargetPrice*deal.EstimatedQty > 50000 {
		return true
	}

	return false
}

// RunAdverseMediaSearch queries Serper and evaluates headlines using Gemini.
func RunAdverseMediaSearch(serperService *SerperService, geminiService *GeminiService, entityName string, buyerCountry string) (*OSINTResult, error) {
	// Step 1: Build the Serper search query string
	baseQuery := fmt.Sprintf(`"%s" AND (fraud OR smuggling OR arrested OR raided OR sanctioned OR interpol OR blacklisted OR money laundering OR criminal)`, entityName)

	var domainModifiers string
	buyerCountry = strings.ToUpper(strings.TrimSpace(buyerCountry))
	if buyerCountry == "IN" {
		domainModifiers = "site:enforcementdirectorate.gov.in OR site:dgft.gov.in OR site:reuters.com OR site:bloomberg.com"
	} else if buyerCountry == "AE" || buyerCountry == "OM" || buyerCountry == "SA" || buyerCountry == "QA" || buyerCountry == "KW" || buyerCountry == "BH" {
		domainModifiers = "site:aljazeera.com OR site:reuters.com OR site:bloomberg.com"
	} else {
		domainModifiers = "site:reuters.com OR site:bloomberg.com OR site:ft.com OR site:apnews.com"
	}

	fullQuery := fmt.Sprintf("%s (%s)", baseQuery, domainModifiers)

	// Step 2 & 3: Call SerperService
	results, err := serperService.Search(fullQuery, 5)
	if err != nil || len(results) == 0 {
		// Fail open: Do not block the workflow if OSINT fails or yields no results
		return &OSINTResult{EntityName: entityName, Risk: "UNKNOWN", SearchedAt: time.Now()}, nil
	}

	// Step 4: Extract titles and snippets
	var searchContext strings.Builder
	var headlines []string
	for _, r := range results {
		headlines = append(headlines, r.Title)
		searchContext.WriteString(fmt.Sprintf("%s: %s\n", r.Title, r.Snippet))
	}

	// Step 5: Call GeminiService
	prompt := fmt.Sprintf(`You are a trade compliance analyst. Based on the following news headlines and snippets, determine if the company or person named '%s' is involved in any of: sanctions violations, fraud, smuggling, money laundering, arms trafficking, or criminal investigations.

Headlines:
%s

Respond with a JSON object only, no explanation:
{
  "risk": "HIGH" or "MEDIUM" or "LOW",
  "relevant_headline": "the most relevant headline if any",
  "source": "domain of the source",
  "summary": "one sentence explanation in plain English"
}
If there is no relevant negative news about this exact entity, return risk: 'LOW'.`, entityName, searchContext.String())

	aiResponse, err := geminiService.GenerateContent(prompt, false)
	if err != nil {
		return &OSINTResult{EntityName: entityName, Risk: "UNKNOWN", SearchedAt: time.Now()}, nil
	}

	// Step 6: Parse Gemini JSON response
	cleanedJSON := CleanJSON(aiResponse)
	
	var geminiData struct {
		Risk             string `json:"risk"`
		RelevantHeadline string `json:"relevant_headline"`
		Source           string `json:"source"`
		Summary          string `json:"summary"`
	}

	if err := json.Unmarshal([]byte(cleanedJSON), &geminiData); err != nil {
		return &OSINTResult{EntityName: entityName, Risk: "UNKNOWN", SearchedAt: time.Now()}, nil
	}

	if geminiData.Risk == "" {
		geminiData.Risk = "UNKNOWN"
	}

	// Step 7: Return populated OSINTResult
	return &OSINTResult{
		EntityName:    entityName,
		Risk:          geminiData.Risk,
		Headlines:     headlines,
		Source:        geminiData.Source,
		SearchedAt:    time.Now(),
		GeminiSummary: geminiData.Summary,
	}, nil
}
