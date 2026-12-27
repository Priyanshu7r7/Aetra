package compliance

import (
	"fmt"

	"exim-backend/internal/doccatalog"
)

// PaymentResolver implements VectorResolver for Vector 3 (Payment Methods & Banking Rules).
type PaymentResolver struct{}

func NewPaymentResolver() *PaymentResolver {
	return &PaymentResolver{}
}

func (r *PaymentResolver) Resolve(ctx *EvaluationContext) []DocumentRequirement {
	var docs []DocumentRequirement
	ch := doccatalog.ClassifyPaymentMethod(ctx.PaymentMethod)

	switch {
	case ch.IsLC:
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "lc",
				Name:          "Letter of Credit (SWIFT MT700)",
				Phase:         2,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "ICC UCP 600",
				Description:   "Irrevocable undertaking issued by buyer's bank guaranteeing payment upon compliant presentation",
				RiskIfOmitted: "Shipping without operative LC exposes exporter to total default risk",
			},
			DocumentRequirement{
				SlotKey:       "bank_cover_letter",
				Name:          "Bank Cover Letter (UCP 600 Presentation Schedule)",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BankCoverLetter",
				IsMandatory:   true,
				Statute:       "ICC UCP 600 Article 14",
				Description:   "Document presentation transmittal letter to negotiating bank",
				RiskIfOmitted: "Negotiating bank refuses presentation; missed 21-day LC deadline",
			},
			DocumentRequirement{
				SlotKey:       "beneficiary_certificate",
				Name:          "Beneficiary Certificate",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BeneficiaryCertificate",
				IsMandatory:   false,
				Statute:       "ICC UCP 600 Art. 14 / ISBP 745",
				Description:   "Beneficiary statement certifying compliance with specific LC Field 46A/47A clauses",
				RiskIfOmitted: "LC bank discrepancy fee ($100+) or dishonour if required by credit terms",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_exchange",
				Name:          "Financial Draft / Bill of Exchange",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BillOfExchange",
				IsMandatory:   true,
				Statute:       "Bills of Exchange Act 1882 / UCP 600",
				Description:   "Unconditional draft drawn on issuing bank demanding sight or usance payment",
				RiskIfOmitted: "Payment cannot be legally drawn under Letter of Credit",
			},
			DocumentRequirement{
				SlotKey:       "lc_compliance_report",
				Name:          "LC Compliance Audit Report",
				Phase:         2,
				SourceType:    "generated",
				DocType:       "LcComplianceReport",
				IsMandatory:   false,
				Statute:       "UCP 600 Strict Compliance Check",
				Description:   "Internal cross-document harmony check against SWIFT MT700 fields",
				RiskIfOmitted: "Higher risk of bank discrepancy deductions upon presentation",
			},
		)

	case ch.IsTT:
		depPct := ctx.DepositPercent
		if depPct <= 0 {
			depPct = 100.0
		}

		if depPct < 100.0 {
			balPct := 100.0 - depPct
			docs = append(docs,
				DocumentRequirement{
					SlotKey:       "tt_receipt",
					Name:          fmt.Sprintf("Advance Production Wire Receipt (%.0f%% MT103)", depPct),
					Phase:         2,
					SourceType:    "upload",
					IsMandatory:   true,
					Statute:       "SWIFT MT103 Credit Transfer",
					Description:   "Confirmed wire slip proving initial production deposit was credited",
					RiskIfOmitted: "Procurement without deposit exposes seller to buyer cancellation",
				},
				DocumentRequirement{
					SlotKey:       "tt_balance_receipt",
					Name:          fmt.Sprintf("Balance Wire Transfer Receipt (%.0f%% MT103)", balPct),
					Phase:         7,
					SourceType:    "upload",
					IsMandatory:   true,
					Statute:       "SWIFT MT103 Balance Settlement",
					Description:   "Remaining balance wire receipt received against non-negotiable B/L copy",
					RiskIfOmitted: "Surrendering title documents before balance credit causes unpaid cargo loss",
				},
			)
		} else {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "tt_receipt",
				Name:          "100% Advance Wire Transfer Receipt (MT103)",
				Phase:         2,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "SWIFT MT103 Credit Transfer",
				Description:   "Full 100% upfront wire confirmation verified before dispatch",
				RiskIfOmitted: "Shipping without full advance wire carries credit default risk",
			})
		}

	case ch.IsDP:
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "bank_cover_letter",
				Name:          "Bank Collection Order (URC 522 Sight Schedule)",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BankCoverLetter",
				IsMandatory:   true,
				Statute:       "ICC URC 522",
				Description:   "Instruction strictly mandating buyer's bank release title docs ONLY against 100% sight payment",
				RiskIfOmitted: "Collecting bank could release cargo title without collecting funds",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_exchange",
				Name:          "Sight Bill of Exchange (CAD)",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BillOfExchange",
				IsMandatory:   true,
				Statute:       "ICC URC 522 Article 4",
				Description:   "Demand draft payable at sight by buyer through collecting bank",
				RiskIfOmitted: "Collecting bank lacks negotiable payment instrument",
			},
		)

	case ch.IsDA:
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "bank_cover_letter",
				Name:          "Bank Collection Order (URC 522 Acceptance Schedule)",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BankCoverLetter",
				IsMandatory:   true,
				Statute:       "ICC URC 522",
				Description:   "Instruction mandating collecting bank release docs against signed usance draft acceptance",
				RiskIfOmitted: "Title released without binding legal maturity obligation",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_exchange",
				Name:          "Usance Bill of Exchange (Time Draft)",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "BillOfExchange",
				IsMandatory:   true,
				Statute:       "ICC URC 522 Article 5",
				Description:   "Time draft maturing at agreed credit tenor days after shipment",
				RiskIfOmitted: "Unenforceable payment maturity date",
			},
		)

	case ch.IsOA:
		// Open Account: no bank intermediary or advance wire receipt in Phase 2/7.
		// Settlement remittance receipt tracked optionally in Phase 7 alongside bank credit confirmation.
		docs = append(docs, DocumentRequirement{
			SlotKey:       "tt_balance_receipt",
			Name:          "Open Account Settlement Remittance Proof (MT103)",
			Phase:         7,
			SourceType:    "upload",
			IsMandatory:   false,
			Statute:       "Open Account Net Terms Settlement",
			Description:   "Wire remittance confirmation received on agreed credit maturity date (e.g. Net 30/60)",
			RiskIfOmitted: "Unreconciled receivables ledger on open credit export",
		})
	}

	return docs
}
