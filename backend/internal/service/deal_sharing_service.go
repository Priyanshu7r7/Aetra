package service

import (
	"errors"
	"fmt"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"
)

// DealSharingService handles external sharing of deals and data packs.
type DealSharingService struct {
	repo     *repository.LeadRepository
	firmRepo *repository.FirmRepository
}

// NewDealSharingService creates a new DealSharingService.
func NewDealSharingService(repo *repository.LeadRepository, firmRepo *repository.FirmRepository) *DealSharingService {
	return &DealSharingService{
		repo:     repo,
		firmRepo: firmRepo,
	}
}

func (s *DealSharingService) GenerateShareToken(productID uint, firmID uint) (string, error) {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return "", err
	}

	lead, err := s.repo.FindByID(firmID, product.LeadID)
	if err != nil || lead.FirmID != firmID {
		return "", errors.New("unauthorized to share this deal")
	}

	token := utils.GenerateRandomString(32)
	err = s.repo.GetDB().Model(&models.LeadProduct{}).Where("id = ?", productID).Update("share_token", token).Error
	if err != nil {
		return "", err
	}
	return token, nil
}

// SharedDealResponse represents the public, sanitized representation of a deal.
type SharedDealResponse struct {
	ProductName             string     `json:"product_name"`
	OriginCountry           string     `json:"origin_country"`
	DestinationCountry      string     `json:"destination_country"`
	Incoterm                string     `json:"incoterm"`
	PaymentMethod           string     `json:"payment_method"`
	CurrentPhaseNumber      int        `json:"current_phase_number"`
	CurrentPhaseName        string     `json:"current_phase_name"`
	CurrentPhaseDescription string     `json:"current_phase_description"`
	CompletedPhases         []any      `json:"completed_phases"`
	FinalizedDocuments      []any      `json:"finalized_documents"`
	IsClosed                bool       `json:"is_closed"`
	FirmName                string     `json:"firm_name"`
	FirmAddress             string     `json:"firm_address"`
	FirmRegNumber           string     `json:"firm_reg_number"`
	FirmEmail               string     `json:"firm_email"`
	Quantity                string     `json:"quantity"`
	TotalValue              string     `json:"total_value"`
	Category                string     `json:"category"`
	SubCategory             string     `json:"sub_category"`
	HsCode                  string     `json:"hs_code"`
	Specifications          string     `json:"specifications"`
	DestinationPort         string     `json:"destination_port"`
	TransportMode           string     `json:"transport_mode"`
	ContainerType           string     `json:"container_type"`
	BuyerAcknowledgedAt     *time.Time `json:"buyer_acknowledged_at"`
	AcknowledgedByBuyerID   *uint      `json:"acknowledged_by_buyer_id"`
}

// GetDealByShareToken retrieves a deal by token and returns a safe representation.
func (s *DealSharingService) GetDealByShareToken(token string) (*SharedDealResponse, error) {
	var product models.LeadProduct
	err := s.repo.GetDB().Preload("StageHistory").Preload("Documents").Where("share_token = ?", token).First(&product).Error
	if err != nil {
		return nil, err
	}

	var lead models.Lead
	err = s.repo.GetDB().First(&lead, product.LeadID).Error
	if err != nil {
		return nil, err
	}

	firmName := ""
	firmAddress := ""
	firmRegNumber := ""
	firmEmail := ""

	// Try to get firm profile by the firm owner's user ID (lead.FirmID)
	firm, _ := s.firmRepo.FindByUserID(lead.FirmID)
	if firm != nil {
		firmName = firm.CompanyName
		firmAddress = firm.CompanyAddress
		if firm.IECCode != "" {
			firmRegNumber = firm.IECCode
		} else if firm.GSTIN != "" {
			firmRegNumber = firm.GSTIN
		} else if firm.VatNumber != "" {
			firmRegNumber = firm.VatNumber
		}
	}

	// Fetch user (firm owner) to fallback firm details and get firm email
	var user models.User
	if err := s.repo.GetDB().Where("id = ?", lead.FirmID).First(&user).Error; err == nil {
		if firmName == "" {
			if user.CompanyName != "" {
				firmName = user.CompanyName
			} else {
				firmName = user.Name
			}
		}
		firmEmail = user.Email
	}

	qtyStr := product.RfqQuantity
	if qtyStr == "" && product.EstimatedQty > 0 {
		qtyStr = fmt.Sprintf("%.2f %s", product.EstimatedQty, product.EstimatedQtyUnit)
	}

	valStr := ""
	if product.TargetPrice > 0 {
		valStr = fmt.Sprintf("%.2f %s", product.TargetPrice, product.TargetCurrency)
	} else if product.EstimatedUnitCost > 0 && product.EstimatedQty > 0 {
		valStr = fmt.Sprintf("%.2f %s (Est.)", product.EstimatedUnitCost*product.EstimatedQty, product.UnitCostCurrency)
	}

	resp := &SharedDealResponse{
		ProductName:           product.ProductName,
		OriginCountry:         product.OriginCountry,
		DestinationCountry:    product.DestinationCountry,
		Incoterm:              product.Incoterm,
		PaymentMethod:         product.PaymentMethod,
		CurrentPhaseNumber:    product.PipelineStage,
		IsClosed:              product.PipelineStage >= 8,
		FirmName:              firmName,
		FirmAddress:           firmAddress,
		FirmRegNumber:         firmRegNumber,
		FirmEmail:             firmEmail,
		Quantity:              qtyStr,
		TotalValue:            valStr,
		Category:              product.Category,
		SubCategory:           product.SubCategory,
		HsCode:                product.HsCode,
		Specifications:        product.Specifications,
		DestinationPort:       product.DestinationPort,
		TransportMode:         product.TransportMode,
		ContainerType:         product.ContainerType,
		BuyerAcknowledgedAt:   product.BuyerAcknowledgedAt,
		AcknowledgedByBuyerID: product.AcknowledgedByBuyerID,
	}

	// Build completed phases
	completed := []any{}
	for _, h := range product.StageHistory {
		completed = append(completed, map[string]any{
			"stage_id":     h.StageID,
			"completed_at": h.CreatedAt,
		})
	}
	resp.CompletedPhases = completed

	// Build finalized and draft documents
	var finalizedDocs []models.GeneratedDocument
	s.repo.GetDB().Where("product_id = ? AND status IN ?", product.ID, []string{"finalized", "final", "draft"}).Find(&finalizedDocs)
	docs := []any{}
	for _, fd := range finalizedDocs {
		docs = append(docs, map[string]any{
			"id":         fd.ID,
			"doc_type":   fd.DocType,
			"doc_number": fd.DocNumber,
			"file_path":  fd.FilePath,
			"doc_data":   fd.DocData,
			"status":     fd.Status,
		})
	}
	resp.FinalizedDocuments = docs

	return resp, nil
}

// AcknowledgeDeal stamps the deal with the buyer's acknowledgement.
func (s *DealSharingService) AcknowledgeDeal(token string, buyerID uint) error {
	var product models.LeadProduct
	err := s.repo.GetDB().Where("share_token = ?", token).First(&product).Error
	if err != nil {
		return err
	}
	if product.BuyerAcknowledgedAt != nil {
		return errors.New("deal already acknowledged")
	}

	now := time.Now()
	return s.repo.GetDB().Model(&product).Updates(map[string]interface{}{
		"buyer_acknowledged_at":    now,
		"acknowledged_by_buyer_id": buyerID,
	}).Error
}

// GetDealConfirmations returns all manual phase confirmations for a deal.
func (s *DealSharingService) GetDealConfirmations(productID uint) ([]models.DealPhaseConfirmation, error) {
	var confirmations []models.DealPhaseConfirmation
	if err := s.repo.GetDB().Where("product_id = ?", productID).Find(&confirmations).Error; err != nil {
		return nil, err
	}
	return confirmations, nil
}

// GenerateDataPackToken generates a unique token for the data pack Trojan Horse link.
func (s *DealSharingService) GenerateDataPackToken(firmID uint, productID uint) (string, error) {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return "", err
	}

	lead, err := s.repo.FindByID(firmID, product.LeadID)
	if err != nil || lead.FirmID != firmID {
		return "", errors.New("unauthorized to share this deal data pack")
	}

	token := utils.GenerateRandomString(32)
	err = s.repo.GetDB().Model(&models.LeadProduct{}).Where("id = ?", productID).Update("data_pack_token", token).Error
	if err != nil {
		return "", err
	}
	return token, nil
}

// DataPackResponse represents the full 42-field data matrix for the freight forwarder.
type DataPackResponse struct {
	// Category 1: Shipper (Exporter)
	CompanyName    string `json:"company_name"`
	CompanyAddress string `json:"company_address"`
	IECCode        string `json:"iec_code"`
	GSTIN          string `json:"gstin"`
	ADCode         string `json:"ad_code"`
	BankName       string `json:"bank_name"`
	BankAccountNo  string `json:"bank_account_no"`
	BankSWIFT      string `json:"bank_swift"`

	// Category 2: Buyer (Consignee)
	BuyerName    string `json:"buyer_name"`
	BuyerAddress string `json:"buyer_address"`
	BuyerEmail   string `json:"buyer_email"`
	BuyerPhone   string `json:"buyer_phone"`

	// Category 3: Commercial Terms
	ProductName   string  `json:"product_name"`
	HsCode        string  `json:"hs_code"`
	Quantity      float64 `json:"quantity"`
	QuantityUnit  string  `json:"quantity_unit"`
	UnitPrice     float64 `json:"unit_price"`
	Currency      string  `json:"currency"`
	Incoterm      string  `json:"incoterm"`
	PaymentMethod string  `json:"payment_method"`
	PackagingType string  `json:"packaging_type"`

	// Category 4: Route & Logistics
	OriginCountry      string `json:"origin_country"`
	LoadingPort        string `json:"loading_port"`
	DestinationCountry string `json:"destination_country"`
	DestinationPort    string `json:"destination_port"`

	// Category 5: Shipment Details
	VesselName      string `json:"vessel_name"`
	VoyageNumber    string `json:"voyage_number"`
	ContainerNumber string `json:"container_number"`
	ContainerType   string `json:"container_type"`
	SealNo          string `json:"seal_no"`
	BlAwbNumber     string `json:"bl_awb_number"`

	// Category 6: Cargo Specs
	GrossWeight   float64 `json:"gross_weight"`
	NetWeight     float64 `json:"net_weight"`
	WeightUnit    string  `json:"weight_unit"`
	TotalPackages int     `json:"total_packages"`
	PackageType   string  `json:"package_type"`
	ShippingMarks string  `json:"shipping_marks"`
	Cbm           float64 `json:"cbm"`
	Dimensions    string  `json:"dimensions"`

	// Category 7: Notify Party
	NotifyPartyName    string `json:"notify_party_name"`
	NotifyPartyAddress string `json:"notify_party_address"`
	NotifyPartyBank    string `json:"notify_party_bank"`

	// Finalized Documents
	FinalizedDocuments []any `json:"finalized_documents"`
}

// GetDataPackByToken retrieves the full structured payload for a forwarder.
func (s *DealSharingService) GetDataPackByToken(token string, redactBank bool) (*DataPackResponse, error) {
	var product models.LeadProduct
	err := s.repo.GetDB().Preload("Documents").Where("data_pack_token = ?", token).First(&product).Error
	if err != nil {
		return nil, err
	}

	lead, err := s.repo.FindByID(0, product.LeadID)
	if err != nil {
		return nil, err
	}

	firm, err := s.firmRepo.FindByID(lead.FirmID)
	if err != nil {
		return nil, err
	}

	bankAcc := firm.BankAccountNo
	if redactBank && len(bankAcc) > 4 {
		bankAcc = "XXXX-XXXX-" + bankAcc[len(bankAcc)-4:]
	}

	resp := &DataPackResponse{
		// 1
		CompanyName:    firm.CompanyName,
		CompanyAddress: firm.CompanyAddress,
		IECCode:        firm.IECCode,
		GSTIN:          firm.GSTIN,
		ADCode:         firm.ADCode,
		BankName:       firm.BankName,
		BankAccountNo:  bankAcc,
		BankSWIFT:      firm.BankSWIFT,
		// 2
		BuyerName:    lead.ContactName,
		BuyerAddress: lead.BuyerAddress,
		BuyerEmail:   lead.Email,
		BuyerPhone:   lead.MobileNo,
		// 3
		ProductName:   product.ProductName,
		HsCode:        product.HsCode,
		Quantity:      product.EstimatedQty,
		QuantityUnit:  product.EstimatedQtyUnit,
		UnitPrice:     product.TargetPrice,
		Currency:      product.TargetCurrency,
		Incoterm:      product.Incoterm,
		PaymentMethod: product.PaymentMethod,
		PackagingType: product.PackagingType,
		// 4
		OriginCountry:      product.OriginCountry,
		LoadingPort:        product.LoadingPort,
		DestinationCountry: product.DestinationCountry,
		DestinationPort:    product.DestinationPort,
		// 5
		VesselName:      product.VesselName,
		VoyageNumber:    product.VoyageNumber,
		ContainerNumber: product.ContainerNumber,
		ContainerType:   product.ContainerType,
		SealNo:          product.SealNo,
		BlAwbNumber:     product.BlAwbNumber,
		// 6
		GrossWeight:   product.GrossWeight,
		NetWeight:     product.NetWeight,
		WeightUnit:    product.WeightUnit,
		TotalPackages: product.TotalPackages,
		PackageType:   product.PackageType,
		ShippingMarks: product.ShippingMarks,
		Cbm:           product.Cbm,
		Dimensions:    product.DimensionsCm,
		// 7
		NotifyPartyName:    product.NotifyPartyName,
		NotifyPartyAddress: product.NotifyPartyAddress,
		NotifyPartyBank:    product.BankName,
	}

	// Build finalized documents
	var finalizedDocs []models.GeneratedDocument
	s.repo.GetDB().Where("product_id = ? AND status = ?", product.ID, "final").Find(&finalizedDocs)
	docs := []any{}
	for _, fd := range finalizedDocs {
		docs = append(docs, map[string]any{
			"id":         fd.ID,
			"doc_type":   fd.DocType,
			"doc_number": fd.DocNumber,
			"file_path":  fd.FilePath,
		})
	}
	resp.FinalizedDocuments = docs

	return resp, nil
}

// SaveDealConfirmation saves a manual phase confirmation.
func (s *DealSharingService) SaveDealConfirmation(productID uint, phaseNumber int, key string, userID uint) error {
	confirmation := models.DealPhaseConfirmation{
		ProductID:         productID,
		PhaseNumber:       phaseNumber,
		ConfirmationKey:   key,
		ConfirmedAt:       time.Now(),
		ConfirmedByUserID: userID,
	}
	// Use FirstOrCreate to avoid duplicates
	var existing models.DealPhaseConfirmation
	err := s.repo.GetDB().Where("product_id = ? AND confirmation_key = ?", productID, key).FirstOrCreate(&existing, confirmation).Error
	return err
}

// DeleteDealConfirmation removes a manual phase confirmation.
func (s *DealSharingService) DeleteDealConfirmation(productID uint, key string) error {
	return s.repo.GetDB().Where("product_id = ? AND confirmation_key = ?", productID, key).Delete(&models.DealPhaseConfirmation{}).Error
}
