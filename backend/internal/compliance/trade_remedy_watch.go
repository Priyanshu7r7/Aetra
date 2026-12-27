package compliance

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed trade_remedy_watch.json
var tradeRemedyWatchJSON []byte

// TradeRemedyAdvisory is an honest, non-numeric warning banner when an HS code/origin
// frequently faces anti-dumping duties, safeguards, or export tax/quota changes.
// Never invents a duty percentage.
type TradeRemedyAdvisory struct {
	Kind   string `json:"kind"` // "anti_dumping_watch" | "export_restriction_watch" | "official_footnote"
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

type remedyRule struct {
	Origins    []string `json:"origins,omitempty"`
	HSPrefixes []string `json:"hs_prefixes"`
	Label      string   `json:"label"`
	Reason     string   `json:"reason"`
}

type tradeRemedyWatchFile struct {
	AntiDumpingWatch       []remedyRule `json:"anti_dumping_watch"`
	ExportRestrictionWatch []remedyRule `json:"export_restriction_watch"`
}

var (
	remedyOnce sync.Once
	remedyData tradeRemedyWatchFile
)

func initRemedyData() {
	remedyOnce.Do(func() {
		_ = json.Unmarshal(tradeRemedyWatchJSON, &remedyData)
	})
}

func matchesPrefix(hsDigits string, prefixes []string) bool {
	for _, p := range prefixes {
		p = strings.TrimSpace(p)
		if p == "*" {
			return true
		}
		if p != "" && strings.HasPrefix(hsDigits, p) {
			return true
		}
	}
	return false
}

func matchesOrigin(originISO2 string, origins []string) bool {
	if len(origins) == 0 {
		return true
	}
	for _, o := range origins {
		o = strings.ToUpper(strings.TrimSpace(o))
		if o == "*" || o == originISO2 {
			return true
		}
	}
	return false
}

// EvaluateTradeRemedyWatches returns non-numeric advisory warnings for high-risk
// anti-dumping and export-restriction sectors without ever inventing a fake %.
func EvaluateTradeRemedyWatches(originISO2, hsCode string) []TradeRemedyAdvisory {
	initRemedyData()
	hs := CleanHsCode(hsCode)
	if hs == "" {
		return nil
	}
	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	if origin == "UK" {
		origin = "GB"
	}

	var out []TradeRemedyAdvisory
	for _, r := range remedyData.AntiDumpingWatch {
		if matchesPrefix(hs, r.HSPrefixes) {
			out = append(out, TradeRemedyAdvisory{
				Kind:   "anti_dumping_watch",
				Label:  r.Label,
				Reason: r.Reason,
			})
		}
	}
	for _, r := range remedyData.ExportRestrictionWatch {
		if matchesOrigin(origin, r.Origins) && matchesPrefix(hs, r.HSPrefixes) {
			out = append(out, TradeRemedyAdvisory{
				Kind:   "export_restriction_watch",
				Label:  r.Label,
				Reason: r.Reason,
			})
		}
	}
	return out
}
