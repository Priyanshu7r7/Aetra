package compliance

import (
	"exim-backend/internal/doccatalog"
	"testing"
)

func TestCatalogAndCompliancePhaseParity(t *testing.T) {
	engine := NewDeterministicEngine()
	scenarios := []EvaluationContext{
		{HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AU", PaymentMethod: "Letter of Credit", Incoterm: "CIF", TransportMode: "Sea"},
		{HsCode: "290511", OriginCountry: "US", DestinationCountry: "DE", PaymentMethod: "TT Advance", DepositPercent: 30, Incoterm: "EXW", TransportMode: "Air", IsHazardous: true},
		{HsCode: "720851", OriginCountry: "CN", DestinationCountry: "AE", PaymentMethod: "DP", Incoterm: "DDP", TransportMode: "Sea"},
		{HsCode: "850760", OriginCountry: "DE", DestinationCountry: "US", PaymentMethod: "DA", Incoterm: "FOB", TransportMode: "Sea", IsHazardous: true},
	}

	for _, sc := range scenarios {
		matrix := engine.Evaluate(&sc)
		for _, req := range matrix.Checklist {
			desc := doccatalog.Resolve(req.SlotKey)
			if desc != nil {
				if req.Phase != desc.Phase {
					t.Errorf("phase mismatch for %s: compliance=%d catalog=%d", req.SlotKey, req.Phase, desc.Phase)
				}
				if desc.SourceType != "" && req.SourceType != desc.SourceType {
					t.Errorf("source_type mismatch for %s: compliance=%s catalog=%s", req.SlotKey, req.SourceType, desc.SourceType)
				}
			}
			if req.Phase < 1 || req.Phase > 7 {
				t.Errorf("out-of-range phase %d for %s", req.Phase, req.SlotKey)
			}
		}
	}
}
