package service

import (
	"errors"
	"fmt"
	"strings"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"

	"gorm.io/gorm"
)

// LeadService contains business logic for lead operations.
type LeadService struct {
	repo         *repository.LeadRepository
	firmRepo     *repository.FirmRepository
	gemini       *GeminiService
	scraper      *ScraperService
	osClient     *OpenSanctionsClient
	serper       *SerperService
	shipmentRepo repository.ShipmentRepository
	aisStream    *AISStreamService
	r2Service    *R2Service

	*DealHealthService
	*DocumentService
	*DealSharingService
	*ProductService
}

// NewLeadService creates a new LeadService.
func NewLeadService(repo *repository.LeadRepository, firmRepo *repository.FirmRepository, gemini *GeminiService, scraper *ScraperService, osClient *OpenSanctionsClient, serper *SerperService, shipmentRepo repository.ShipmentRepository, aisStream *AISStreamService, r2Service *R2Service) *LeadService {
	healthService := NewDealHealthService(repo)
	return &LeadService{
		repo:               repo,
		firmRepo:           firmRepo,
		gemini:             gemini,
		scraper:            scraper,
		osClient:           osClient,
		serper:             serper,
		shipmentRepo:       shipmentRepo,
		aisStream:          aisStream,
		r2Service:          r2Service,
		DealHealthService:  healthService,
		DocumentService:    NewDocumentService(repo, r2Service, gemini, healthService),
		DealSharingService: NewDealSharingService(repo, firmRepo),
		ProductService:     NewProductService(repo, firmRepo, scraper, osClient, shipmentRepo, aisStream, healthService),
	}
}

// DB exposes the underlying gorm.DB.
func (s *LeadService) DB() *gorm.DB {
	return s.repo.GetDB()
}

// GetAllLeads returns all leads.
func (s *LeadService) GetAllLeads(firmID uint) ([]models.Lead, error) {
	return s.repo.FindAll(firmID)
}

// GetAllLeadsForContacts returns leads with active products only for fast Trade Contacts rendering.
func (s *LeadService) GetAllLeadsForContacts(firmID uint) ([]models.Lead, error) {
	return s.repo.FindAllForContacts(firmID)
}

// GetAllLeadsMinimal returns lightweight lead records without heavy deal preloads.
func (s *LeadService) GetAllLeadsMinimal(firmID uint) ([]models.LeadMinimalItem, error) {
	return s.repo.FindAllMinimal(firmID)
}

// GetLeadByID returns a single lead or an error if not found.
func (s *LeadService) GetLeadByID(firmID uint, id uint) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}
	return lead, nil
}

// GetLeadSummaryByID returns lead metadata without preloading all deals and child tables.
func (s *LeadService) GetLeadSummaryByID(firmID uint, id uint) (*models.Lead, error) {
	lead, err := s.repo.FindByIDSummary(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}
	return lead, nil
}

// ResolveLeadID maps either numeric ID or opaque public_id to the numeric lead PK.
func (s *LeadService) ResolveLeadID(firmID uint, ref string) (uint, error) {
	return s.repo.ResolveLeadID(firmID, ref)
}

// ResolveDealRef resolves either an opaque deal public_id or numeric ID into full canonical refs.
func (s *LeadService) ResolveDealRef(firmID uint, dealRef string) (*models.ResolvedDealRef, error) {
	return s.repo.ResolveDealRef(firmID, dealRef)
}

// ListLeadDealsPage returns SQL-filtered and paginated deal rows plus aggregate counts for a buyer.
func (s *LeadService) ListLeadDealsPage(firmID uint, leadID uint, statusFilter, search string, page, limit int) (*models.LeadDealsPageResult, error) {
	res, err := s.repo.ListLeadDealsPage(firmID, leadID, statusFilter, search, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list deals for lead %d: %w", leadID, err)
	}
	return res, nil
}

type DuplicateLeadError struct {
	ExistingLeadID uint
}

func (e *DuplicateLeadError) Error() string {
	return "a lead with this email or phone number already exists in your firm"
}

// CreateLead validates and creates a new lead with its initial products.
func (s *LeadService) CreateLead(lead *models.Lead) error {
	NormalizeLeadForSave(lead)
	// Validation
	if lead.OrganizationName == "" {
		return errors.New("organization name is required")
	}
	if lead.ContactName == "" {
		return errors.New("contact name is required")
	}
	if lead.CurrentPlatform == "" {
		lead.CurrentPlatform = "Direct"
	}

	// Check for duplicate lead within the same firm
	if lead.Email != "" || lead.MobileNo != "" {
		existingLead, err := s.repo.FindByContactInfo(lead.FirmID, lead.Email, lead.MobileNo)
		if err == nil && existingLead != nil {
			return &DuplicateLeadError{ExistingLeadID: existingLead.ID}
		} else if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("failed to check for duplicate lead: %w", err)
		}
	}

	// Create lead (Products will be created automatically if included in the slice)
	if err := s.repo.Create(lead); err != nil {
		return fmt.Errorf("failed to create lead: %w", err)
	}

	// Create initial platform history entry
	history := &models.PlatformHistory{
		LeadID:   lead.ID,
		Platform: lead.CurrentPlatform,
	}
	if err := s.repo.CreatePlatformHistory(history); err != nil {
		return fmt.Errorf("lead created but failed to save initial platform history: %w", err)
	}

	return nil
}

// AddPlatformHistory adds a new platform entry and updates the lead's current platform.
func (s *LeadService) AddPlatformHistory(firmID uint, leadID uint, platform string) (*models.PlatformHistory, error) {
	if platform == "" {
		return nil, errors.New("platform name is required")
	}

	lead, err := s.repo.FindByID(firmID, leadID)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", leadID)
	}

	// Update the lead's current platform
	lead.CurrentPlatform = platform
	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead platform: %w", err)
	}

	// Create history entry
	history := &models.PlatformHistory{
		LeadID:   lead.ID,
		Platform: platform,
	}
	if err := s.repo.CreatePlatformHistory(history); err != nil {
		return nil, fmt.Errorf("failed to add platform history: %w", err)
	}

	return history, nil
}

// UpdateLeadStatus updates the status, scam reason, remarks, and role for a lead.
func (s *LeadService) UpdateLeadStatus(firmID uint, id uint, status string, reason string, remarks string, role string) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}

	lead.Status = status
	lead.ScamReason = reason
	lead.Remarks = remarks
	if role != "" {
		lead.LeadRole = role
	}

	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead details: %w", err)
	}

	if strings.ToLower(strings.TrimSpace(status)) != "scam" {
		_ = SyncLeadAndDealsFromBuyerScreening(s.DB(), lead.ID)
		_ = s.DB().First(lead, lead.ID).Error
	}

	return lead, nil
}

// CreateLeadProduct persists a fully-constructed LeadProduct struct (used by enhanced handler).
// Note: LeadProduct logic moved to ProductService

// GetDeletedLeads returns all soft-deleted leads.
func (s *LeadService) GetDeletedLeads(firmID uint) ([]models.Lead, error) {
	return s.repo.FindAllDeleted(firmID)
}

// BulkDeleteLeads soft-deletes multiple leads.
func (s *LeadService) BulkDeleteLeads(firmID uint, ids []uint) error {
	if len(ids) == 0 {
		return errors.New("no lead IDs provided for deletion")
	}
	return s.repo.DeleteBulk(firmID, ids)
}

// BulkDeleteLeadsWithMeta soft-deletes multiple leads with actor and reason metadata.
func (s *LeadService) BulkDeleteLeadsWithMeta(firmID uint, ids []uint, actorID uint, actorName, reason string) error {
	if len(ids) == 0 {
		return errors.New("no lead IDs provided for deletion")
	}
	return s.repo.DeleteBulkWithMeta(firmID, ids, actorID, actorName, reason)
}

// GetArchiveItems returns all soft-deleted leads and deals for a firm.
func (s *LeadService) GetArchiveItems(firmID uint) ([]models.ArchiveItem, error) {
	return s.repo.GetArchiveItems(firmID)
}

// RestoreLead restores a soft-deleted lead.
func (s *LeadService) RestoreLead(firmID uint, id uint) error {
	return s.repo.Restore(firmID, id)
}

// PermanentDeleteLead hard-deletes a lead.
func (s *LeadService) PermanentDeleteLead(firmID uint, id uint) error {
	return s.repo.DeletePermanently(firmID, id)
}

// EmptyRecycleBin removes all soft-deleted leads permanently.
func (s *LeadService) EmptyRecycleBin(firmID uint) error {
	return s.repo.EmptyAllDeleted(firmID)
}

// UpdateLeadDetails modifies basic contact information and role data for a lead.
func (s *LeadService) UpdateLeadDetails(firmID uint, id uint, orgName, name, email, mobileNo, phoneNo, platform, role, buyerAddress, buyerCountry, taxId, regNumber *string) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}

	identityChanged := false
	if orgName != nil {
		normOrg := utils.NormalizeEntityTitle(*orgName)
		if normOrg != strings.TrimSpace(lead.OrganizationName) {
			identityChanged = true
		}
		lead.OrganizationName = normOrg
	}
	if name != nil {
		normName := utils.NormalizeSmartTitle(*name)
		if normName != strings.TrimSpace(lead.ContactName) {
			identityChanged = true
		}
		lead.ContactName = normName
	}
	if email != nil {
		lead.Email = utils.NormalizeEmail(*email)
	}
	if mobileNo != nil {
		lead.MobileNo = utils.CleanSingleLine(*mobileNo)
	}
	if phoneNo != nil {
		lead.PhoneNo = utils.CleanSingleLine(*phoneNo)
	}
	if platform != nil {
		lead.CurrentPlatform = *platform
	}
	if role != nil {
		lead.LeadRole = *role
	}
	if buyerAddress != nil {
		lead.BuyerAddress = utils.NormalizeSentence(*buyerAddress)
	}
	if buyerCountry != nil && strings.TrimSpace(*buyerCountry) != strings.TrimSpace(lead.BuyerCountry) {
		identityChanged = true
		lead.BuyerCountry = *buyerCountry
	} else if buyerCountry != nil {
		lead.BuyerCountry = *buyerCountry
	}
	if taxId != nil {
		trimmedTax := utils.NormalizeCodeUpper(*taxId)
		if trimmedTax != strings.TrimSpace(lead.TaxID) {
			identityChanged = true
		}
		lead.TaxID = trimmedTax
	}
	if regNumber != nil {
		trimmedReg := utils.NormalizeCodeUpper(*regNumber)
		if trimmedReg != strings.TrimSpace(lead.RegistrationNumber) {
			identityChanged = true
		}
		lead.RegistrationNumber = trimmedReg
	}

	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead: %w", err)
	}

	if identityChanged {
		var deals []models.LeadProduct
		s.DB().Where("lead_id = ? AND deleted_at IS NULL", lead.ID).Find(&deals)
		for _, deal := range deals {
			flags := DetectRedFlags(s.DB(), deal, *lead)
			SaveRedFlags(s.DB(), deal.ID, flags)
		}
	}

	return lead, nil
}

// RestoreRecycleBin removes the soft-delete flag from all leads.
func (s *LeadService) RestoreRecycleBin(firmID uint) error {
	return s.repo.RestoreAllDeleted(firmID)
}

// Note: Additional Product activity and Deal Costs methods moved to ProductService

// UpdateLeadNotes updates the internal notes for a lead.
func (s *LeadService) UpdateLeadNotes(firmID uint, leadID uint, notes string) error {
	lead, err := s.repo.FindByID(firmID, leadID)
	if err != nil {
		return err
	}
	lead.LeadNotes = utils.NormalizeSentence(notes)
	return s.repo.Update(lead)
}

// Note: GetDealConfirmations and DataPack logic moved to DealSharingService
