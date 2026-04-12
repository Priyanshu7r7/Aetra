package service

import (
	"encoding/json"
	"fmt"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

type GeneratedDocService struct {
	docRepo  *repository.GeneratedDocRepository
	leadRepo *repository.LeadRepository
	firmRepo *repository.FirmRepository
}

func NewGeneratedDocService(docRepo *repository.GeneratedDocRepository, leadRepo *repository.LeadRepository, firmRepo *repository.FirmRepository) *GeneratedDocService {
	return &GeneratedDocService{docRepo: docRepo, leadRepo: leadRepo, firmRepo: firmRepo}
}

// GenerateDocument creates a new document for a deal by assembling data from the lead, product, and firm profile.
func (s *GeneratedDocService) GenerateDocument(userID uint, productID uint, docType string, extraData map[string]string) (*models.GeneratedDocument, error) {
	// Fetch the product + lead data
	product, err := s.leadRepo.FindProductByID(productID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}

	lead, err := s.leadRepo.FindLeadByProductID(productID)
	if err != nil {
		return nil, fmt.Errorf("lead not found: %w", err)
	}

	// Fetch the firm profile
	firmProfile, _ := s.firmRepo.FindByUserID(userID) // May be nil if not configured

	// Build the document data payload
	docData := map[string]interface{}{
		"doc_type":    docType,
		"generated":   time.Now().Format("January 02, 2006"),
		"buyer_name":  lead.ContactName,
		"buyer_email": lead.Email,
		"buyer_phone": lead.MobileNo,
		"product":     product.ProductName,
		"category":    product.Category,
		"sub_category": product.SubCategory,
		"quantity":    product.EstimatedQty,
		"qty_unit":    product.EstimatedQtyUnit,
		"price":       product.TargetPrice,
		"currency":    product.TargetCurrency,
		"incoterm":    product.Incoterm,
		"origin":      product.OriginCountry,
		"destination_country": product.DestinationCountry,
		"destination_port":    product.DestinationPort,
		"loading_port":        product.LoadingPort,
		"packaging":   product.PackagingType,
		"specs":       product.Specifications,
		"validity":    product.ValidityPeriod,
		"rfq_quantity": product.RfqQuantity,
		"rfq_quality":  product.RfqQuality,
		"rfq_duration": product.RfqDuration,
	}

	// Add firm profile data if available
	if firmProfile != nil {
		docData["seller_name"] = firmProfile.CompanyName
		docData["seller_address"] = firmProfile.CompanyAddress
		docData["seller_iec"] = firmProfile.IECCode
		docData["seller_gstin"] = firmProfile.GSTIN
		docData["seller_bank"] = firmProfile.BankName
		docData["seller_branch"] = firmProfile.BankBranch
		docData["seller_account"] = firmProfile.BankAccountNo
		docData["seller_swift"] = firmProfile.BankSWIFT
		docData["seller_iban"] = firmProfile.BankIBAN
		docData["default_loading_port"] = firmProfile.DefaultLoadingPort
		docData["default_payment_term"] = firmProfile.DefaultPaymentTerm
		docData["default_incoterm"] = firmProfile.DefaultIncoterm
	}

	// Merge extraData from the request (e.g., shipment date, penalty clause, etc.)
	for k, v := range extraData {
		docData[k] = v
	}

	// Serialize to JSON
	jsonBytes, err := json.Marshal(docData)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize doc data: %w", err)
	}

	// Determine version
	version := s.docRepo.GetNextVersion(productID, docType)

	doc := &models.GeneratedDocument{
		ProductID:   productID,
		DocType:     docType,
		DocVersion:  version,
		Status:      "draft",
		DocData:     string(jsonBytes),
		GeneratedAt: time.Now(),
	}

	if err := s.docRepo.Create(doc); err != nil {
		return nil, fmt.Errorf("failed to save generated document: %w", err)
	}

	return doc, nil
}

// GetDocuments returns all generated documents for a product/deal.
func (s *GeneratedDocService) GetDocuments(productID uint) ([]models.GeneratedDocument, error) {
	return s.docRepo.FindByProductID(productID)
}

// GetDocument returns a single generated document by ID.
func (s *GeneratedDocService) GetDocument(id uint) (*models.GeneratedDocument, error) {
	return s.docRepo.FindByID(id)
}

// DeleteDocument removes a generated document.
func (s *GeneratedDocService) DeleteDocument(id uint) error {
	return s.docRepo.Delete(id)
}

// FinalizeDocument marks a document as final.
func (s *GeneratedDocService) FinalizeDocument(id uint) error {
	return s.docRepo.UpdateStatus(id, "final")
}
