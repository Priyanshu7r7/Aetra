package generators

func GetGenerator(docType string) DocumentGenerator {
	switch docType {
	case "Quotation":
		return &QuotationGenerator{}
	case "ProformaInvoice":
		return &ProformaInvoiceGenerator{}
	case "SPA":
		return &SPAGenerator{}
	case "SalesContract":
		return &SPAGenerator{}
	case "CommercialInvoice":
		return &CommercialInvoiceGenerator{}
	case "PackingList":
		return &CommercialInvoiceGenerator{}
	case "CertificateOfOrigin":
		return &CommercialInvoiceGenerator{}
	case "BillOfExchange":
		return &BillOfExchangeGenerator{}
	case "BankCoverLetter":
		return &BankCoverLetterGenerator{}
	case "ShippingInstructions":
		return &ShippingInstructionsGenerator{}
	case "SLI":
		return &SLIGenerator{}
	case "NonDgDeclaration":
		return &NonDgDeclarationGenerator{}
	case "DangerousGoodsDeclaration":
		return &DangerousGoodsDeclarationGenerator{}
	case "ShippingBillDataSheet", "shipping_bill_data_sheet":
		return &ShippingBillDataSheetGenerator{}
	case "RodtepClaimSheet", "rodtep_claim_sheet":
		return &RodtepClaimSheetGenerator{}
	case "SolasVgmDeclaration", "solas_vgm_declaration", "SolasVGM", "VgmDeclaration":
		return &SolasVgmGenerator{}
	case "BeneficiaryCertificate", "beneficiary_certificate", "BeneficiaryStatement", "beneficiary_statement":
		return &BeneficiaryCertificateGenerator{}
	case "WoodPackagingDeclaration", "wood_packaging_declaration", "ISPM15Declaration", "ispm15_declaration", "PackingDeclaration", "packing_declaration":
		return &WoodPackagingGenerator{}
	case "WeightCertificate", "weight_certificate", "WeightMeasurementCertificate", "weight_measurement_certificate", "WeightList", "weight_list":
		return &WeightCertificateGenerator{}
	case "CertificateOfConformity", "certificate_of_conformity", "CoC", "SDoC", "SupplierDeclarationOfConformity":
		return &CertificateOfConformityGenerator{}
	case "NonAsbestosDeclaration", "non_asbestos_declaration", "AsbestosFreeDeclaration", "asbestos_free_declaration", "nad":
		return &NonAsbestosGenerator{}
	case "LcComplianceReport":
		return &LcComplianceReportGenerator{}
	case "WarehouseRelease", "warehouse_release":
		return &WarehouseReleaseGenerator{}
	case "ShippingAdvice", "shipping_advice", "notice_of_shipment":
		return &ShippingAdviceGenerator{}
	case "RexStatement", "rex_statement":
		return &RexStatementGenerator{}
	default:
		return nil
	}
}
