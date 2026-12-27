package tariff

import (
	"context"
	"testing"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
)

func TestTariffScheduleService_RealDatabaseCalculations(t *testing.T) {
	cfg := config.Load()
	db := database.Connect(cfg)
	svc := NewTariffScheduleService(db)
	ctx := context.Background()

	// 1. Basmati Rice (HSN 1006.30.20): Notified rate = 0.90%, no cap
	// FOB = 10,000 USD, FX = 84.00 => FOB INR = 8,40,000
	// Benefit = 8,40,000 * 0.9% = 7,560.00 INR
	t.Run("Rice_10063020_Percentage_NoCap", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "1006.30.20", 25, "MT", 840000.0, 84.0, "")
		if res.RateValue != 0.90 {
			t.Errorf("Expected rate 0.90%%, got %.2f%%", res.RateValue)
		}
		if res.RateType != "PERCENT" {
			t.Errorf("Expected rate type PERCENT, got %s", res.RateType)
		}
		if res.BenefitLocal != 7560.00 {
			t.Errorf("Expected benefit INR 7560.00, got %.2f", res.BenefitLocal)
		}
		if res.BenefitFC != 90.00 {
			t.Errorf("Expected benefit USD 90.00, got %.2f", res.BenefitFC)
		}
		if res.CapApplied {
			t.Errorf("Expected CapApplied=false, got true")
		}
	})

	// 2. Dhoti Fabric (HSN 52081110): Notified rate = 3.50%, Cap = ₹8.50 / SQM
	// Case A: High FOB where cap limits the claim
	// Qty = 1,000 SQM, FOB INR = 10,00,000
	// Uncapped = 10,00,000 * 3.5% = 35,000 INR
	// Cap Limit = 1,000 * 8.50 = 8,500 INR
	// Expected Benefit = 8,500 INR (Cap Applied)
	t.Run("Cotton_52081110_Cap_Triggered", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "52081110", 1000, "SQM", 1000000.0, 84.0, "")
		if res.RateValue != 3.50 {
			t.Errorf("Expected rate 3.50%%, got %.2f%%", res.RateValue)
		}
		if !res.CapApplied {
			t.Errorf("Expected CapApplied=true, got false")
		}
		if res.BenefitLocal != 8500.00 {
			t.Errorf("Expected capped benefit INR 8500.00, got %.2f", res.BenefitLocal)
		}
	})

	// Case B: Moderate FOB below cap
	// Qty = 1,000 SQM, FOB INR = 1,00,000
	// Uncapped = 1,00,000 * 3.5% = 3,500 INR
	// Cap Limit = 1,000 * 8.50 = 8,500 INR
	// Expected Benefit = 3,500 INR (Uncapped)
	t.Run("Cotton_52081110_Below_Cap", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "52081110", 1000, "SQM", 100000.0, 84.0, "")
		if res.CapApplied {
			t.Errorf("Expected CapApplied=false, got true")
		}
		if res.BenefitLocal != 3500.00 {
			t.Errorf("Expected benefit INR 3500.00, got %.2f", res.BenefitLocal)
		}
	})

	// 3. Coniferous Wood (HSN 44012100): Flat rate = ₹400.00 / MT
	// Qty = 50 MT => Benefit = 50 * 400 = 20,000 INR
	t.Run("Wood_44012100_Fixed_Rate_MT", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "44012100", 50, "MT", 500000.0, 84.0, "")
		if res.RateType != "FIXED_PER_UQC" {
			t.Errorf("Expected rate type FIXED_PER_UQC, got %s", res.RateType)
		}
		if res.RateValue != 400.00 {
			t.Errorf("Expected rate value 400.00, got %.2f", res.RateValue)
		}
		if res.BenefitLocal != 20000.00 {
			t.Errorf("Expected benefit INR 20000.00, got %.2f", res.BenefitLocal)
		}
	})

	// 4. Coniferous Wood with Quantity in KG: 50,000 KGS => Converts to 50 MT => ₹20,000
	t.Run("Wood_44012100_Fixed_Rate_KG_Conversion", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "44012100", 50000, "KGS", 500000.0, 84.0, "")
		if res.BenefitLocal != 20000.00 {
			t.Errorf("Expected benefit INR 20000.00 after conversion, got %.2f", res.BenefitLocal)
		}
	})

	// 5. Pan Masala (HSN 21069020): Explicitly NIL
	t.Run("PanMasala_21069020_NIL", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "21069020", 100, "KGS", 100000.0, 84.0, "")
		if res.RateType != "NIL" {
			t.Errorf("Expected rate type NIL, got %s", res.RateType)
		}
		if res.BenefitLocal != 0.0 {
			t.Errorf("Expected benefit 0.0, got %.2f", res.BenefitLocal)
		}
	})

	// 6. Smartphones (HSN 85171300): Flat rate = ₹24.50 / UNT
	// Qty = 500 UNT => Benefit = 500 * 24.50 = 12,250 INR
	t.Run("Smartphones_85171300_Fixed_UNT", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "85171300", 500, "PCS", 2500000.0, 84.0, "")
		if res.RateType != "FIXED_PER_UQC" {
			t.Errorf("Expected rate type FIXED_PER_UQC, got %s", res.RateType)
		}
		if res.BenefitLocal != 12250.00 {
			t.Errorf("Expected benefit INR 12250.00, got %.2f", res.BenefitLocal)
		}
	})

	// 7. Firm Profile Manual Override (e.g. Advance Authorization license 4.25%)
	t.Run("Firm_Manual_Override", func(t *testing.T) {
		res := svc.CalculateBenefit(ctx, "IN", "RODTEP", "10063020", 25, "MT", 840000.0, 84.0, "4.25%")
		if res.RateType != "OVERRIDE" {
			t.Errorf("Expected rate type OVERRIDE, got %s", res.RateType)
		}
		if res.RateValue != 4.25 {
			t.Errorf("Expected rate value 4.25%%, got %.2f%%", res.RateValue)
		}
		expectedBenefit := (840000.0 * 4.25) / 100.0 // 35,700
		if res.BenefitLocal != expectedBenefit {
			t.Errorf("Expected benefit INR %.2f, got %.2f", expectedBenefit, res.BenefitLocal)
		}
	})
}

