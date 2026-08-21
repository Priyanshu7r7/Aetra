package service

import (
	"fmt"
)

type MrlAdvisoryService struct {
	gemini *GeminiService
	serper *SerperService
}

func NewMrlAdvisoryService(gemini *GeminiService, serper *SerperService) *MrlAdvisoryService {
	return &MrlAdvisoryService{
		gemini: gemini,
		serper: serper,
	}
}

type MRLAdvisoryResult struct {
	AdvisoryText string   `json:"advisory_text"`
	SourceLinks  []string `json:"source_links"`
	Disclaimer   string   `json:"disclaimer"`
}

// RunMRLDeepDive uses Serper.dev and Gemini to provide a real-time MRL advisory.
func (s *MrlAdvisoryService) RunMRLDeepDive(product, country string) (*MRLAdvisoryResult, error) {
	// 1. Search Serper.dev
	query := fmt.Sprintf("Maximum Residue Limits for %s in %s 2026 official customs document", product, country)
	
	results, err := s.serper.Search(query, 5)
	if err != nil {
		return nil, err
	}

	// Format results for Gemini
	var searchContext string
	var links []string
	for _, res := range results {
		searchContext += fmt.Sprintf("Title: %s\nSnippet: %s\n\n", res.Title, res.Snippet)
		links = append(links, res.Link)
	}

	// 2. Pass to Gemini for summarization
	prompt := fmt.Sprintf(`You are an agricultural trade compliance expert. Summarize the Maximum Residue Limits (MRL) for %s imported into %s based ONLY on the following search results. 
If the exact MRL is not found, state that it requires official verification. Do not hallucinate numbers.

Search Results:
%s`, product, country, searchContext)

	advisoryText, err := s.gemini.GenerateContent(prompt, false)
	if err != nil {
		return nil, err
	}

	return &MRLAdvisoryResult{
		AdvisoryText: advisoryText,
		SourceLinks:  links,
		Disclaimer:   "⚠️ AI Advisory: MRLs change frequently. Verify with a licensed broker using the attached official links. Revoxim accepts no liability.",
	}, nil
}
