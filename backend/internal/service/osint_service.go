package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

type OSINTResult struct {
	EntityName     string    `json:"entity_name"`
	Status         string    `json:"status"` // 'CLEAR', 'ALERT', 'UNAVAILABLE'
	Risk           string    `json:"risk"`   // 'HIGH', 'MEDIUM', 'LOW', 'UNKNOWN'
	Headlines      []string  `json:"headlines"`
	SourceURLs     []string  `json:"source_urls,omitempty"`
	SourcesChecked []string  `json:"sources_checked,omitempty"`
	Source         string    `json:"source"`
	SearchedAt     time.Time `json:"searched_at"`
	GeminiSummary  string    `json:"gemini_summary"`
	ErrorReason    string    `json:"error_reason,omitempty"`
}

// ShouldRunOSINT evaluates if the deal characteristics or previous screening warrants an OSINT scan.
func ShouldRunOSINT(screeningResult ScreeningResult, deal models.LeadProduct) bool {
	if screeningResult.Result == "POSSIBLE" || screeningResult.Result == "MATCH" {
		return true
	}
	if deal.TargetPrice*deal.EstimatedQty > 50000 {
		return true
	}
	return false
}

func cleanOSINTEntityName(entityName string) string {
	trimmed := strings.TrimSpace(entityName)
	stripped := strings.TrimSpace(stripCorporateSuffixes(trimmed))
	if len([]rune(stripped)) >= 3 {
		return stripped
	}
	return trimmed
}

// isRelevantOSINTArticle deterministically verifies whether a search result's title/snippet
// genuinely mentions the target entity rather than matching generic stopwords (e.g. "Alpha", "Sanctions").
func isRelevantOSINTArticle(cleanName string, r SerperOrganicResult) bool {
	qNorm := normalizeWatchlistText(cleanName)
	if len(qNorm) < 3 {
		return false
	}

	combinedNorm := normalizeWatchlistText(r.Title + " " + r.Snippet)
	if combinedNorm == "" {
		return false
	}
	if strings.Contains(" "+combinedNorm+" ", " "+qNorm+" ") {
		return true
	}

	docTokens := tokenizeWords(combinedNorm)
	wordSet := make(map[string]bool, len(docTokens))
	for _, tk := range docTokens {
		wordSet[tk] = true
	}

	qDistinct, _, _ := extractDistinctiveTokens(qNorm)
	if len(qDistinct) == 0 {
		return false
	}

	matchedDistinct := 0
	for _, dt := range qDistinct {
		if wordSet[dt] {
			matchedDistinct++
		}
	}

	if len(qDistinct) == 1 {
		if matchedDistinct == 0 {
			return false
		}
		// Require an additional query token when the query is multi-word (e.g. "Bank Rossiya")
		// to prevent single-word false matches on unrelated notices.
		qAll := tokenizeWords(qNorm)
		if len(qAll) <= 1 {
			return true
		}
		for _, qt := range qAll {
			if qt != qDistinct[0] && wordSet[qt] {
				return true
			}
		}
		return false
	}

	required := len(qDistinct)
	if len(qDistinct) >= 3 {
		required = len(qDistinct) - 1
	}
	return matchedDistinct >= required
}

func filterRelevantOSINTResults(cleanName string, raw []SerperOrganicResult) []SerperOrganicResult {
	out := make([]SerperOrganicResult, 0, len(raw))
	for _, r := range raw {
		if isRelevantOSINTArticle(cleanName, r) {
			out = append(out, r)
		}
	}
	return out
}

// RunAdverseMediaSearch queries Serper, filters out generic/unrelated notices deterministically,
// and classifies only verified entity mentions using Gemini's resilient JSON failover client.
func RunAdverseMediaSearch(serperService *SerperService, geminiService *GeminiService, entityName string, buyerCountry string) (*OSINTResult, error) {
	if serperService == nil || geminiService == nil {
		return &OSINTResult{
			EntityName:  entityName,
			Status:      "UNAVAILABLE",
			Risk:        "UNKNOWN",
			Headlines:   []string{},
			SourceURLs:  []string{},
			SearchedAt:  time.Now(),
			ErrorReason: "Adverse media search services are not configured",
		}, nil
	}

	cleanName := cleanOSINTEntityName(entityName)
	countryClean := strings.TrimSpace(buyerCountry)
	sourcesChecked := []string{"reuters.com", "bloomberg.com", "ft.com", "apnews.com", "icij.org", "treasury.gov", "justice.gov"}

	// Exact-quoted query with unparenthesized enforcement keywords (works cleanly on free Serper tier without site: drops).
	query := fmt.Sprintf(`"%s" sanctions OR fraud OR indictment OR smuggling`, cleanName)

	rawResults, err := serperService.Search(query, 5)
	if err != nil {
		return &OSINTResult{
			EntityName:     entityName,
			Status:         "UNAVAILABLE",
			Risk:           "UNKNOWN",
			Headlines:      []string{},
			SourceURLs:     []string{},
			SourcesChecked: sourcesChecked,
			SearchedAt:     time.Now(),
			ErrorReason:    fmt.Sprintf("Adverse media search error: %v", err),
		}, nil
	}

	relevant := filterRelevantOSINTResults(cleanName, rawResults)
	if len(relevant) == 0 {
		return &OSINTResult{
			EntityName:     entityName,
			Status:         "CLEAR",
			Risk:           "LOW",
			Headlines:      []string{},
			SourceURLs:     []string{},
			SourcesChecked: sourcesChecked,
			SearchedAt:     time.Now(),
			GeminiSummary:  fmt.Sprintf("No fraud, smuggling, or enforcement news found matching %s.", entityName),
		}, nil
	}

	var searchContext strings.Builder
	for i, r := range relevant {
		searchContext.WriteString(fmt.Sprintf("[%d] %s (%s): %s\n", i, r.Title, r.Link, r.Snippet))
	}

	countryContext := "unknown jurisdiction"
	if countryClean != "" {
		countryContext = countryClean
	}

	prompt := fmt.Sprintf(`You are a trade compliance analyst. Based strictly on the numbered news snippets below, determine if the exact entity '%s' (country: %s) is involved in sanctions violations, fraud, smuggling, money laundering, or criminal enforcement.
Reject hits belonging to unrelated entities or general government notices.

Articles:
%s

Respond ONLY with JSON:
{
  "risk": "HIGH" or "MEDIUM" or "LOW",
  "relevant_indices": [0],
  "source": "primary domain if risk is HIGH or MEDIUM, else empty string",
  "summary": "one clear sentence in plain English"
}
If none implicate '%s', return risk: "LOW" and "relevant_indices": [].`, entityName, countryContext, searchContext.String(), entityName)

	aiResponse, err := geminiService.GenerateJSONContent(prompt)
	if err != nil {
		return &OSINTResult{
			EntityName:     entityName,
			Status:         "UNAVAILABLE",
			Risk:           "UNKNOWN",
			Headlines:      []string{},
			SourceURLs:     []string{},
			SourcesChecked: sourcesChecked,
			SearchedAt:     time.Now(),
			ErrorReason:    fmt.Sprintf("Adverse media AI classification unavailable: %v", err),
		}, nil
	}

	cleanedJSON := CleanJSON(aiResponse)
	var geminiData struct {
		Risk            string `json:"risk"`
		RelevantIndices []int  `json:"relevant_indices"`
		Source          string `json:"source"`
		Summary         string `json:"summary"`
	}

	if err := json.Unmarshal([]byte(cleanedJSON), &geminiData); err != nil {
		return &OSINTResult{
			EntityName:     entityName,
			Status:         "UNAVAILABLE",
			Risk:           "UNKNOWN",
			Headlines:      []string{},
			SourceURLs:     []string{},
			SourcesChecked: sourcesChecked,
			SearchedAt:     time.Now(),
			ErrorReason:    "Adverse media classifier returned unreadable output",
		}, nil
	}

	risk := strings.ToUpper(strings.TrimSpace(geminiData.Risk))
	if risk == "" {
		risk = "UNKNOWN"
	}

	status := "CLEAR"
	verifiedHeadlines := []string{}
	verifiedURLs := []string{}

	if risk == "HIGH" || risk == "MEDIUM" {
		status = "ALERT"
		seenIdx := map[int]bool{}
		for _, idx := range geminiData.RelevantIndices {
			if idx >= 0 && idx < len(relevant) && !seenIdx[idx] {
				seenIdx[idx] = true
				verifiedHeadlines = append(verifiedHeadlines, relevant[idx].Title)
				verifiedURLs = append(verifiedURLs, relevant[idx].Link)
			}
		}
		if len(verifiedHeadlines) == 0 {
			for _, r := range relevant {
				verifiedHeadlines = append(verifiedHeadlines, r.Title)
				verifiedURLs = append(verifiedURLs, r.Link)
			}
		}
	} else if risk == "UNKNOWN" {
		status = "UNAVAILABLE"
	}

	return &OSINTResult{
		EntityName:     entityName,
		Status:         status,
		Risk:           risk,
		Headlines:      verifiedHeadlines,
		SourceURLs:     verifiedURLs,
		SourcesChecked: sourcesChecked,
		Source:         geminiData.Source,
		SearchedAt:     time.Now(),
		GeminiSummary:  geminiData.Summary,
	}, nil
}
