package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"exim-backend/internal/cargo"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/governance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

// DocumentService handles document vault operations and AI verifications.
type DocumentService struct {
	repo          *repository.LeadRepository
	r2Service     *R2Service
	gemini        *GeminiService
	healthService *DealHealthService
}

// NewDocumentService creates a new DocumentService.
func NewDocumentService(repo *repository.LeadRepository, r2Service *R2Service, gemini *GeminiService, healthService *DealHealthService) *DocumentService {
	return &DocumentService{
		repo:          repo,
		r2Service:     r2Service,
		gemini:        gemini,
		healthService: healthService,
	}
}

// ErrSelfVerificationForbidden is returned when an employee tries to manually verify their own upload.
var ErrSelfVerificationForbidden = errors.New("employees cannot verify their own uploaded document")

func (s *DocumentService) UploadAndAddProductDocument(productID uint, stage int, fileName, docSlot, notes string, expiresAt *time.Time, shipmentIDPtr *uint, file io.Reader) (*models.ProductDocument, error) {
	return s.UploadAndAddProductDocumentWithActor(productID, stage, fileName, docSlot, notes, expiresAt, shipmentIDPtr, nil, file)
}

func (s *DocumentService) UploadAndAddProductDocumentWithActor(productID uint, stage int, fileName, docSlot, notes string, expiresAt *time.Time, shipmentIDPtr *uint, uploadedByUserID *uint, file io.Reader) (*models.ProductDocument, error) {
	// 1. Canonicalize slot_key using Single Source of Truth (SSOT) catalog
	docSlot = doccatalog.ResolveCanonicalSlot(docSlot)

	// 2. Enforce Order vs Shipment scope isolation at write boundary
	desc := doccatalog.Resolve(docSlot)
	if desc != nil && desc.Scope == doccatalog.ScopeOrder {
		shipmentIDPtr = nil
	} else {
		var shipmentIDs []uint
		if err := s.repo.GetDB().Model(&models.Shipment{}).Where("product_id = ?", productID).Order("shipment_seq ASC, id ASC").Pluck("id", &shipmentIDs).Error; err == nil {
			if shipmentIDPtr == nil {
				if len(shipmentIDs) == 1 {
					singleID := shipmentIDs[0]
					shipmentIDPtr = &singleID
				} else if len(shipmentIDs) > 1 {
					return nil, fmt.Errorf("shipment_id is required when uploading shipment-scoped document %q on a multi-shipment deal", docSlot)
				}
			}
		}
	}

	// Generate unique R2 key
	ext := strings.ToLower(filepath.Ext(fileName))
	r2Key := fmt.Sprintf("leads/product_%d/stage_%d_%d%s", productID, stage, time.Now().Unix(), ext)

	mimeByExt := map[string]string{
		".pdf":  "application/pdf",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".csv":  "text/csv",
		".tsv":  "text/tab-separated-values",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".xls":  "application/vnd.ms-excel",
	}
	contentType := mimeByExt[ext]
	if contentType == "" {
		contentType = "application/pdf"
	}

	// Stream SHA-256 over the full uploaded byte stream in a single pass.
	hasher := sha256.New()
	teeReader := io.TeeReader(file, hasher)
	uploadReader := teeReader
	var parsedManifest *cargo.TraceabilityMeta
	var extractedJSON datatypes.JSON

	const maxManifestParseBytes = 5 << 20
	isScheduleSlot := docSlot == "id_manifest" || docSlot == "health_cert"
	isSpreadsheetSchedule := ext == ".csv" || ext == ".tsv" || ext == ".xlsx"
	if isScheduleSlot && isSpreadsheetSchedule {
		buf, readErr := io.ReadAll(io.LimitReader(teeReader, maxManifestParseBytes))
		if readErr != nil {
			return nil, fmt.Errorf("failed to read uploaded file: %w", readErr)
		}
		if len(buf) > 0 {
			if len(buf) == maxManifestParseBytes {
				uploadReader = io.MultiReader(bytes.NewReader(buf), teeReader)
			} else {
				uploadReader = bytes.NewReader(buf)
			}
			var expectedQty float64
			if shipmentIDPtr != nil {
				var prod models.LeadProduct
				if err := s.repo.GetDB().Select("hs_code, estimated_qty_unit").Where("id = ?", productID).First(&prod).Error; err == nil {
					if cargo.TraceabilityConfigForHS(prod.HsCode).TrackingTier == cargo.TrackingTierSerial &&
						cargo.IsCountableQuantityUnit(prod.EstimatedQtyUnit) {
						var ship models.Shipment
						if err := s.repo.GetDB().Select("shipment_qty").Where("id = ?", *shipmentIDPtr).First(&ship).Error; err == nil {
							expectedQty = ship.ShipmentQty
						}
					}
				}
			}
			if res, parseErr := cargo.ParseIdentifierManifestStream(bytes.NewReader(buf), fileName, expectedQty); parseErr == nil && res.Meta.Count > 0 {
				parsedManifest = &res.Meta
				payload := map[string]interface{}{
					"traceability_summary": res.Meta,
				}
				if len(res.Rows) > 0 {
					payload["manifest_rows"] = res.Rows
				}
				if b, mErr := json.Marshal(payload); mErr == nil {
					extractedJSON = datatypes.JSON(b)
				}
			}
		} else {
			uploadReader = bytes.NewReader(nil)
		}
	}

	// Upload to R2 (automatically falls back to local disk when r2Service is nil)
	publicURL, err := s.r2Service.UploadFile(r2Key, uploadReader, contentType)
	if err != nil {
		return nil, fmt.Errorf("failed to upload document to R2: %w", err)
	}
	fileSHA256 := hex.EncodeToString(hasher.Sum(nil))

	doc := &models.ProductDocument{
		ProductID:        productID,
		ShipmentID:       shipmentIDPtr,
		Stage:            stage,
		DocSlot:          docSlot,
		FileName:         fileName,
		FilePath:         publicURL,
		Notes:            notes,
		UploadedByUserID: uploadedByUserID,
		FileSHA256:       fileSHA256,
		ExpiresAt:        expiresAt,
		ExtractedData:    extractedJSON,
	}

	if err := s.repo.CreateProductDocument(doc); err != nil {
		return nil, fmt.Errorf("failed to save product document metadata: %w", err)
	}

	if isScheduleSlot && shipmentIDPtr != nil {
		s.syncUploadedManifestToShipment(*shipmentIDPtr, doc, parsedManifest)
	}

	s.healthService.RecalculateHealth(productID)
	return doc, nil
}

// syncUploadedManifestToShipment updates the parent shipment's traceability summary when a schedule annex or health cert is uploaded.
func (s *DocumentService) syncUploadedManifestToShipment(shipmentID uint, doc *models.ProductDocument, parsedManifest *cargo.TraceabilityMeta) {
	if doc == nil || s.repo == nil || s.repo.GetDB() == nil {
		return
	}
	var ship models.Shipment
	if err := s.repo.GetDB().Where("id = ?", shipmentID).First(&ship).Error; err != nil {
		return
	}

	var meta cargo.TraceabilityMeta
	if len(ship.TraceabilityMeta) > 0 && string(ship.TraceabilityMeta) != "null" {
		_ = json.Unmarshal(ship.TraceabilityMeta, &meta)
	}
	if parsedManifest != nil && parsedManifest.Count > 0 {
		meta = *parsedManifest
	}
	meta.AnnexAttached = true
	meta.ManifestDocID = doc.ID
	meta.ManifestDocName = doc.FileName
	meta.ManifestSlot = doc.DocSlot

	updates := map[string]interface{}{}
	if metaBytes, err := json.Marshal(meta); err == nil {
		updates["traceability_meta"] = datatypes.JSON(metaBytes)
	}
	curMode := strings.ToUpper(strings.TrimSpace(ship.TraceabilityMode))
	if curMode == "" || curMode == cargo.TraceModeNone || (curMode == cargo.TraceModeManifest && parsedManifest != nil) {
		updates["traceability_mode"] = cargo.TraceModeManifest
	}
	if strings.TrimSpace(ship.TraceabilityRef) == "" && meta.NormalizedRef != "" {
		updates["traceability_ref"] = meta.NormalizedRef
	}
	if len(updates) > 0 {
		_ = s.repo.GetDB().Model(&models.Shipment{}).Where("id = ?", shipmentID).Updates(updates).Error
	}
}

// GetVaultDocuments retrieves all documents for a product and maps them by canonical slot name.
func (s *DocumentService) GetVaultDocuments(productID uint) (map[string]*models.ProductDocument, error) {
	return s.GetVaultDocumentsScoped(productID, nil)
}

// GetVaultDocumentsScoped retrieves documents for a product, optionally scoped to a specific shipment.
func (s *DocumentService) GetVaultDocumentsScoped(productID uint, shipmentIDPtr *uint) (map[string]*models.ProductDocument, error) {
	docs, err := s.repo.FindDocumentsByProductID(productID)
	if err != nil {
		return nil, fmt.Errorf("failed to list product documents: %w", err)
	}

	vault := make(map[string]*models.ProductDocument)
	for i := range docs {
		doc := &docs[i]
		canonical := doccatalog.ResolveCanonicalSlot(doc.DocSlot)
		if canonical == "" {
			continue
		}
		if shipmentIDPtr != nil {
			desc := doccatalog.Resolve(canonical)
			if desc != nil && desc.Scope == doccatalog.ScopeOrder {
				if doc.ShipmentID != nil {
					continue
				}
			} else if doc.ShipmentID == nil || *doc.ShipmentID != *shipmentIDPtr {
				continue
			}
		}
		existing, ok := vault[canonical]
		if !ok || doc.CreatedAt.After(existing.CreatedAt) || (doc.CreatedAt.Equal(existing.CreatedAt) && doc.ID > existing.ID) {
			vault[canonical] = doc
		}
	}
	return vault, nil
}

// AssignDocumentShipment binds an unassigned legacy ProductDocument to a specific shipment.
func (s *DocumentService) AssignDocumentShipment(productID, docID, shipmentID uint) (*models.ProductDocument, error) {
	doc, err := s.repo.FindDocumentByID(docID)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}
	if doc.ProductID != productID {
		return nil, fmt.Errorf("document does not belong to deal %d", productID)
	}
	var ship models.Shipment
	if err := s.repo.GetDB().Where("id = ? AND product_id = ?", shipmentID, productID).First(&ship).Error; err != nil {
		return nil, fmt.Errorf("target shipment not found for deal: %w", err)
	}
	doc.DocSlot = doccatalog.ResolveCanonicalSlot(doc.DocSlot)
	doc.ShipmentID = &shipmentID
	if err := s.repo.UpdateProductDocument(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// VerifyProductDocument marks a document as verified (Manual).
func (s *DocumentService) VerifyProductDocument(docID uint) (*models.ProductDocument, error) {
	return s.VerifyProductDocumentByActor(docID, 0, "")
}

// VerifyProductDocumentByActor marks a document verified, records verified_by_user_id,
// and blocks employees from manually verifying documents they personally uploaded.
func (s *DocumentService) VerifyProductDocumentByActor(docID, actorID uint, actorRole string) (*models.ProductDocument, error) {
	doc, err := s.repo.FindDocumentByID(docID)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}

	if strings.ToLower(strings.TrimSpace(actorRole)) == "employee" &&
		doc.UploadedByUserID != nil && *doc.UploadedByUserID == actorID && actorID != 0 {
		return nil, ErrSelfVerificationForbidden
	}

	doc.IsVerified = true
	now := time.Now()
	doc.VerifiedAt = &now
	if actorID != 0 {
		uid := actorID
		doc.VerifiedByUserID = &uid
	}

	if err := s.repo.UpdateProductDocument(doc); err != nil {
		return nil, fmt.Errorf("failed to verify document: %w", err)
	}
	s.healthService.RecalculateHealth(doc.ProductID)
	return doc, nil
}

// AIVerifyProductDocument uses Gemini to read and verify the uploaded document.
func (s *DocumentService) AIVerifyProductDocument(docID uint) (*models.ProductDocument, error) {
	return s.AIVerifyProductDocumentByActor(docID, 0, "")
}

// AIVerifyProductDocumentByActor verifies a document using AI (or carrier self-attestation slots).
// Zero-AI bypass slots (vessel_certificate, iata_dangerous_goods_dec) enforce the same employee
// self-verification guard and record verified_by_user_id as manual verification.
func (s *DocumentService) AIVerifyProductDocumentByActor(docID, actorID uint, actorRole string) (*models.ProductDocument, error) {
	doc, err := s.repo.FindDocumentByID(docID)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}

	product, err := s.repo.FindProductByID(doc.ProductID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}

	// Actually, repo.FindProductByID gives us the product, which might preload Lead. Let's just fetch Lead properly.
	leadModel := &models.Lead{}
	s.repo.GetDB().First(leadModel, product.LeadID)

	// Fetch FirmProfile for Beneficiary mapping
	firmProfile := &models.FirmProfile{}
	s.repo.GetDB().Where("user_id = ?", leadModel.UserID).First(firmProfile)

	// Extract PDF text using pdftotext
	var docText string
	if doc.FilePath != "" {
		if strings.HasPrefix(doc.FilePath, "http") {
			resp, err := http.Get(doc.FilePath)
			if err == nil && resp.StatusCode == 200 {
				tmpFile, err := os.CreateTemp("", "ocr-*.pdf")
				if err == nil {
					io.Copy(tmpFile, resp.Body)
					tmpFile.Close()

					cmd := exec.Command("pdftotext", "-layout", tmpFile.Name(), "-")
					if out, err := cmd.Output(); err == nil {
						docText = string(out)
					}
					os.Remove(tmpFile.Name())
				}
				resp.Body.Close()
			}
		} else {
			// It's a local relative path
			cleaned := strings.TrimPrefix(doc.FilePath, "/")
			candidates := []string{
				cleaned,
				filepath.Join(".", cleaned),
				filepath.Join("uploads", strings.TrimPrefix(cleaned, "uploads/")),
				filepath.Join("cmd", "server", cleaned),
				filepath.Join("backend", "cmd", "server", cleaned),
				doc.FilePath,
			}
			localPath := cleaned
			for _, c := range candidates {
				if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
					localPath = c
					break
				}
			}
			cmd := exec.Command("pdftotext", "-layout", localPath, "-")
			if out, err := cmd.Output(); err == nil {
				docText = string(out)
			}
		}
	}

	// Bypass AI for Carrier Certificate and Certified IATA Hazmat Declaration (Zero-AI manual uploads)
	if doc.DocSlot == "vessel_certificate" || doc.DocSlot == "iata_dangerous_goods_dec" {
		if strings.ToLower(strings.TrimSpace(actorRole)) == "employee" &&
			doc.UploadedByUserID != nil && *doc.UploadedByUserID == actorID && actorID != 0 {
			return nil, ErrSelfVerificationForbidden
		}
		doc.IsVerified = true
		now := time.Now()
		doc.VerifiedAt = &now
		if actorID != 0 {
			uid := actorID
			doc.VerifiedByUserID = &uid
		}
		if doc.DocSlot == "iata_dangerous_goods_dec" {
			doc.Notes = "Certified IATA Dangerous Goods Declaration attached by exporter"
		} else {
			doc.Notes = "Carrier certificate attached by exporter"
		}
		if err := s.repo.GetDB().Save(doc).Error; err != nil {
			return nil, fmt.Errorf("failed to verify document: %w", err)
		}
		s.healthService.RecalculateHealth(doc.ProductID)
		return doc, nil
	}

	var prompt string

	if doc.DocSlot == "lc" {
		// ── LC-specific prompt: extract fields AND compare vs deal ──
		buyerName := leadModel.OrganizationName
		if buyerName == "" {
			buyerName = leadModel.ContactName
		}

		prompt = fmt.Sprintf(`You are a UCP 600 Trade Finance expert. Analyze this Letter of Credit document.

DEAL DATA (source of truth from our system):
- Beneficiary (Seller): %s
- Applicant (Buyer): %s
- Product: %s
- HS Code: %s
- Loading Port: %s
- Destination Port: %s
- Amount: %s %g
- Incoterm: %s

--- LC DOCUMENT TEXT START ---
%s
--- LC DOCUMENT TEXT END ---

INSTRUCTIONS:
1. First, confirm this document IS a Letter of Credit (MT700 or similar). If NOT, return: {"compliant": false}
2. If it IS an LC, extract the following fields from the document text (use null if not found):
   - "lc_number": the documentary credit number
   - "lc_applicant": the applicant/buyer name
   - "lc_beneficiary": the beneficiary/seller name
   - "lc_amount": the credit amount (number only, no currency symbol)
   - "lc_currency": the currency code (e.g. USD)
   - "lc_expiry_date": expiry date as a string
   - "lc_loading_port": port of loading/departure
   - "lc_discharge_port": port of discharge/destination
   - "lc_incoterm": incoterm mentioned
   - "lc_goods_description": description of goods

3. For each field below, compare the extracted value against the deal data and set "match": true or false.
   Use fuzzy matching (case-insensitive, partial match is OK for names/ports).

You MUST reply with ONLY a valid JSON object. No markdown, no prose. Format:
{
  "compliant": true,
  "lc_number": "...",
  "comparison": [
    {"field": "Applicant (Buyer)", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Beneficiary (Seller)", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Amount", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Currency", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Loading Port", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Discharge Port", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Incoterm", "deal_value": "...", "lc_value": "...", "match": true/false},
    {"field": "Goods Description", "deal_value": "...", "lc_value": "...", "match": true/false}
  ]
}`,
			firmProfile.CompanyName, buyerName, product.ProductName, product.HsCode,
			product.LoadingPort, product.DestinationPort, product.TargetCurrency, product.TargetPrice,
			product.Incoterm, docText)

	} else if doc.DocSlot == "tt_receipt" {
		// ── TT Advance / SWIFT MT103 prompt: verify wire receipt & extract payment fields ──
		buyerName := leadModel.OrganizationName
		if buyerName == "" {
			buyerName = leadModel.ContactName
		}
		expectedAmount := product.TargetPrice * product.EstimatedQty
		if expectedAmount == 0 {
			expectedAmount = product.TargetPrice
		}

		prompt = fmt.Sprintf(`You are an International Trade Banking specialist under ICC rules. Analyze this Wire Transfer Receipt / SWIFT MT103 / Remittance Advice document.

DEAL DATA (source of truth from our system):
- Seller / Beneficiary: %s
- Seller Bank Account: %s (SWIFT: %s)
- Buyer / Applicant: %s
- Expected Currency: %s
- Expected Total Amount: %.2f

--- DOCUMENT TEXT START ---
%s
--- DOCUMENT TEXT END ---

INSTRUCTIONS:
1. First, verify whether this document is a genuine Bank Wire Transfer Receipt, SWIFT MT103, Telegraphic Transfer Advice, or Remittance Proof.
   If NOT, return: {"compliant": false, "reason": "Uploaded document is not a valid bank wire transfer receipt or MT103 message."}

2. If it IS a wire transfer document, extract the following fields (use null if not found):
   - "utr_number": Transaction Reference / UTR Number (SWIFT Field 20)
   - "remitted_amount": Amount remitted as a number without currency symbol (SWIFT Field 32A)
   - "currency": Currency code (e.g. USD, EUR, GBP)
   - "ordering_customer": Sender / Buyer company name or individual (SWIFT Field 50K)
   - "beneficiary_name": Recipient company name (SWIFT Field 59)
   - "beneficiary_account": Recipient account number / IBAN
   - "value_date": Transfer value / execution date (YYYY-MM-DD or string)
   - "payment_narrative": Remittance details / invoice reference (SWIFT Field 70)

3. Comparison and Analysis:
   - Calculate "deposit_percent": round((remitted_amount / %.2f) * 100, 2). If expected amount is 0, default to 100.
   - For each field, compare extracted value against deal data and set "match": true/false (use fuzzy, case-insensitive comparison).
   - An advance deposit (e.g. 20%% to 100%%) is COMPLIANT ("compliant": true).

You MUST reply with ONLY a valid JSON object. No markdown, no prose. Format:
{
  "compliant": true,
  "payment_type": "TT_ADVANCE",
  "utr_number": "...",
  "remitted_amount": 0.0,
  "currency": "USD",
  "deposit_percent": 100.0,
  "value_date": "...",
  "comparison": [
    {"field": "UTR / Transaction Reference", "deal_value": "—", "doc_value": "...", "match": true},
    {"field": "Remitted Amount", "deal_value": "%.2f %s", "doc_value": "...", "match": true},
    {"field": "Currency", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Ordering Customer (Buyer)", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Beneficiary (Seller)", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Value Date", "deal_value": "—", "doc_value": "...", "match": true}
  ]
}`,
			firmProfile.CompanyName, firmProfile.BankAccountNo, firmProfile.BankSWIFT,
			buyerName, product.TargetCurrency, expectedAmount, docText,
			expectedAmount, expectedAmount, product.TargetCurrency, product.TargetCurrency,
			buyerName, firmProfile.CompanyName)

	} else if doc.DocSlot == "tt_balance_receipt" {
		// ── TT Balance (Split TT Part 2) prompt: verify balance wire against B/L copy ──
		buyerName := leadModel.OrganizationName
		if buyerName == "" {
			buyerName = leadModel.ContactName
		}
		totalAmount := product.TargetPrice * product.EstimatedQty
		if totalAmount == 0 {
			totalAmount = product.TargetPrice
		}
		balancePct := 100.0 - product.PaymentDepositPercent
		if balancePct <= 0 {
			balancePct = 70.0
		}
		expectedBalance := totalAmount * (balancePct / 100.0)

		prompt = fmt.Sprintf(`You are an International Trade Banking specialist under ICC rules. Analyze this Wire Transfer Receipt / SWIFT MT103 / Remittance Advice for the PART 2 BALANCE PAYMENT against the Bill of Lading copy.

DEAL DATA (source of truth from our system):
- Seller / Beneficiary: %s
- Seller Bank Account: %s (SWIFT: %s)
- Buyer / Applicant: %s
- Expected Currency: %s
- Total Contract Amount: %.2f
- Deposit Paid: %.2f%%%% (UTR: %s)
- Expected Balance Amount (%.0f%%%%): %.2f

--- DOCUMENT TEXT START ---
%s
--- DOCUMENT TEXT END ---

INSTRUCTIONS:
1. Verify whether this document is a genuine Bank Wire Transfer Receipt, SWIFT MT103, Telegraphic Transfer Advice, or Remittance Proof.
   If NOT, return: {"compliant": false, "reason": "Uploaded document is not a valid bank wire transfer receipt or MT103 message."}

2. Extract:
   - "utr_number": Transaction Reference / UTR Number (SWIFT Field 20)
   - "remitted_amount": Amount remitted as a number without currency symbol (SWIFT Field 32A)
   - "currency": Currency code (e.g. USD, EUR, GBP)
   - "ordering_customer": Sender / Buyer company name or individual (SWIFT Field 50K)
   - "beneficiary_name": Recipient company name (SWIFT Field 59)
   - "beneficiary_account": Recipient account number / IBAN
   - "value_date": Transfer value / execution date (YYYY-MM-DD or string)
   - "payment_narrative": Remittance details / invoice reference (SWIFT Field 70)

3. Compare extracted value against deal data:
   - Calculate "balance_percent": round((remitted_amount / %.2f) * 100, 2).
   - If remitted amount covers at least 90%%%% of expected balance or matches the expected balance, it is COMPLIANT ("compliant": true).

You MUST reply with ONLY a valid JSON object. No markdown, no prose. Format:
{
  "compliant": true,
  "payment_type": "TT_BALANCE",
  "utr_number": "...",
  "remitted_amount": 0.0,
  "currency": "USD",
  "balance_percent": %.0f,
  "value_date": "...",
  "comparison": [
    {"field": "UTR / Transaction Reference", "deal_value": "—", "doc_value": "...", "match": true},
    {"field": "Remitted Balance Amount", "deal_value": "%.2f %s", "doc_value": "...", "match": true},
    {"field": "Currency", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Ordering Customer (Buyer)", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Beneficiary (Seller)", "deal_value": "%s", "doc_value": "...", "match": true},
    {"field": "Value Date", "deal_value": "—", "doc_value": "...", "match": true}
  ]
}`,
			firmProfile.CompanyName, firmProfile.BankAccountNo, firmProfile.BankSWIFT,
			buyerName, product.TargetCurrency, totalAmount,
			product.PaymentDepositPercent, product.PaymentReference,
			balancePct, expectedBalance,
			docText,
			totalAmount,
			balancePct,
			expectedBalance, product.TargetCurrency,
			product.TargetCurrency,
			buyerName, firmProfile.CompanyName)

	} else if doc.DocSlot == "bill_of_lading" || doc.DocSlot == "bl_draft" {
		// ── Bill of Lading prompt: verify + extract shipment fields ──
		prompt = fmt.Sprintf(`Analyze the context of this uploaded trade document in a 2-step UCP 600 strict compliance process:

STEP 1: Document Classification (CRITICAL)
The uploaded document is intended to be a: "%s".
Look at the title, structure, and content of the document. Is this document ACTUALLY a %s? 

STEP 2: Data Matching
If and only if Step 1 passes, verify that the document matches this trade lane:
- Product: %s (HS Code: %s)
- Destination: %s
- Buyer: %s

--- DOCUMENT TEXT START ---
%s
--- DOCUMENT TEXT END ---

INSTRUCTIONS:
You MUST reply with ONLY a JSON object. No markdown, no prose.
If the document fails EITHER step, the JSON must be:
{"compliant": false}

If the document passes BOTH steps, extract the following and include in JSON:
- "container_number" (string)
- "vessel_name" (string)
- "gross_weight" (number or string)
If not found, leave them null.

Example: {"compliant": true, "container_number": "MSKU1234567", "vessel_name": "MSC KALINA", "gross_weight": "12500"}`,
			doc.DocSlot, doc.DocSlot, product.ProductName, product.HsCode, product.DestinationCountry, leadModel.ContactName, docText)

	} else {
		// ── Generic document verification prompt ──
		prompt = fmt.Sprintf(`Analyze the context of this uploaded trade document in a 2-step UCP 600 strict compliance process:

STEP 1: Document Classification (CRITICAL)
The uploaded document is intended to be a: "%s".
Look at the title, structure, and content of the document. Is this document ACTUALLY a %s? 

STEP 2: Data Matching
If and only if Step 1 passes, verify that the document matches this trade lane:
- Product: %s (HS Code: %s)
- Destination: %s
- Buyer: %s

--- DOCUMENT TEXT START ---
%s
--- DOCUMENT TEXT END ---

INSTRUCTIONS:
You MUST reply with ONLY a JSON object. No markdown, no prose.
If the document fails EITHER step: {"compliant": false}
If the document passes BOTH steps: {"compliant": true}`,
			doc.DocSlot, doc.DocSlot, product.ProductName, product.HsCode, product.DestinationCountry, leadModel.ContactName, docText)
	}

	result, err := s.gemini.GenerateContent(prompt, false)

	if err != nil {
		return nil, fmt.Errorf("failed to call AI: %w", err)
	}

	result = CleanJSON(result)
	var aiResp map[string]interface{}
	if err := json.Unmarshal([]byte(result), &aiResp); err != nil {
		// Fallback for non-JSON responses
		if strings.Contains(strings.ToUpper(result), "YES") {
			aiResp = map[string]interface{}{"compliant": true}
		} else {
			aiResp = map[string]interface{}{"compliant": false}
		}
	}

	isCompliant, _ := aiResp["compliant"].(bool)

	if isCompliant {
		doc.IsVerified = true
		now := time.Now()
		doc.VerifiedAt = &now
		doc.Notes = ""

		// Attach extracted data
		extracted := make(map[string]interface{})

		if doc.DocSlot == "bill_of_lading" || doc.DocSlot == "bl_draft" {
			if val, ok := aiResp["container_number"]; ok && val != nil {
				extracted["container_number"] = val
			}
			if val, ok := aiResp["vessel_name"]; ok && val != nil {
				extracted["vessel_name"] = val
			}
			if val, ok := aiResp["gross_weight"]; ok && val != nil {
				extracted["gross_weight"] = val
			}
		}

		if doc.DocSlot == "lc" {
			// For LC, pass the lc_number and the full comparison array back
			if val, ok := aiResp["lc_number"]; ok && val != nil {
				extracted["lc_number"] = val
			}
			if val, ok := aiResp["comparison"]; ok && val != nil {
				extracted["comparison"] = val
			}
		}

		if doc.DocSlot == "tt_receipt" {
			extracted["payment_type"] = "TT_ADVANCE"
			if val, ok := aiResp["utr_number"]; ok && val != nil {
				extracted["utr_number"] = val
				product.PaymentReference = fmt.Sprintf("%v", val)
			}
			if val, ok := aiResp["remitted_amount"]; ok && val != nil {
				extracted["remitted_amount"] = val
			}
			if val, ok := aiResp["currency"]; ok && val != nil {
				extracted["currency"] = val
			}
			if val, ok := aiResp["deposit_percent"]; ok && val != nil {
				extracted["deposit_percent"] = val
				switch v := val.(type) {
				case float64:
					product.PaymentDepositPercent = v
				case int:
					product.PaymentDepositPercent = float64(v)
				}
			}
			if val, ok := aiResp["value_date"]; ok && val != nil {
				extracted["value_date"] = val
			}
			if val, ok := aiResp["comparison"]; ok && val != nil {
				extracted["comparison"] = val
			}

			// Update product payment verification tracking
			product.PaymentVerifiedAt = &now
			product.PaymentReceivedAt = &now
			_ = s.repo.GetDB().Model(product).Updates(map[string]interface{}{
				"payment_reference":       product.PaymentReference,
				"payment_deposit_percent": product.PaymentDepositPercent,
				"payment_verified_at":     product.PaymentVerifiedAt,
				"payment_received_at":     product.PaymentReceivedAt,
			}).Error
		}

		if doc.DocSlot == "tt_balance_receipt" {
			extracted["payment_type"] = "TT_BALANCE"
			if val, ok := aiResp["utr_number"]; ok && val != nil {
				extracted["utr_number"] = val
				product.BalancePaymentReference = fmt.Sprintf("%v", val)
			}
			if val, ok := aiResp["remitted_amount"]; ok && val != nil {
				extracted["remitted_amount"] = val
			}
			if val, ok := aiResp["currency"]; ok && val != nil {
				extracted["currency"] = val
			}
			if val, ok := aiResp["balance_percent"]; ok && val != nil {
				extracted["balance_percent"] = val
			}
			if val, ok := aiResp["value_date"]; ok && val != nil {
				extracted["value_date"] = val
			}
			if val, ok := aiResp["comparison"]; ok && val != nil {
				extracted["comparison"] = val
			}

			// Update product balance payment verification tracking
			product.BalancePaymentVerifiedAt = &now
			product.BalancePaymentConfirmed = true
			product.PaymentReceivedAt = &now
			_ = s.repo.GetDB().Model(product).Updates(map[string]interface{}{
				"balance_payment_reference":   product.BalancePaymentReference,
				"balance_payment_verified_at": product.BalancePaymentVerifiedAt,
				"balance_payment_confirmed":   true,
				"payment_received_at":         product.PaymentReceivedAt,
			}).Error
		}

		if len(extracted) > 0 {
			jsonBytes, err := json.Marshal(extracted)
			if err == nil {
				doc.ExtractedData = datatypes.JSON(jsonBytes)
			}
		}

		if err := s.repo.UpdateProductDocument(doc); err != nil {
			return nil, fmt.Errorf("failed to verify document: %w", err)
		}
		s.healthService.RecalculateHealth(doc.ProductID)

	} else {
		doc.IsVerified = false
		reason := "Document rejected by AI. The uploaded file does not match the required trade parameters or is the wrong document type."
		if r, ok := aiResp["reason"].(string); ok && r != "" {
			reason = r
		}
		doc.Notes = "REJECTED: " + reason

		// Even when non-compliant, preserve comparison data if AI extracted any
		extracted := make(map[string]interface{})
		if val, ok := aiResp["comparison"]; ok && val != nil {
			extracted["comparison"] = val
		}
		if val, ok := aiResp["lc_number"]; ok && val != nil {
			extracted["lc_number"] = val
		}
		if val, ok := aiResp["utr_number"]; ok && val != nil {
			extracted["utr_number"] = val
		}
		if len(extracted) > 0 {
			if jsonBytes, err := json.Marshal(extracted); err == nil {
				doc.ExtractedData = datatypes.JSON(jsonBytes)
			}
		}

		s.repo.UpdateProductDocument(doc)
		s.healthService.RecalculateHealth(doc.ProductID)
	}

	return doc, nil
}

// OverrideProductDocument allows a human to override the AI rejection.
func (s *DocumentService) OverrideProductDocument(docID uint, justification string) (*models.ProductDocument, error) {
	return s.OverrideProductDocumentByActor(docID, 0, justification)
}

// OverrideProductDocumentByActor overrides a document rejection and records actor attribution.
func (s *DocumentService) OverrideProductDocumentByActor(docID, actorID uint, justification string) (*models.ProductDocument, error) {
	doc, err := s.repo.FindDocumentByID(docID)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}

	doc.IsVerified = true
	doc.Notes = "OVERRIDDEN: " + strings.TrimSpace(justification)
	now := time.Now()
	doc.VerifiedAt = &now
	if actorID != 0 {
		uid := actorID
		doc.VerifiedByUserID = &uid
	}
	if err := s.repo.UpdateProductDocument(doc); err != nil {
		return nil, fmt.Errorf("failed to override document: %w", err)
	}
	s.healthService.RecalculateHealth(doc.ProductID)
	return doc, nil
}

// GetProductDocuments returns all documents for a specific product.
func (s *DocumentService) GetProductDocuments(productID uint) ([]models.ProductDocument, error) {
	return s.repo.FindDocumentsByProductID(productID)
}

// ErrVerifiedDocumentDeleteForbidden prevents employees from deleting already-verified documents.
var ErrVerifiedDocumentDeleteForbidden = errors.New("only managers or firm owners can delete a verified document")

// DeleteProductDocument removes a document from the database and the file system.
func (s *DocumentService) DeleteProductDocument(productID uint, stage int) error {
	return s.DeleteProductDocumentByActor(productID, stage, "")
}

// DeleteProductDocumentByActor removes documents in (productID, stage) transactionally while
// preventing employees from wiping ANY verified document in that stage (even when an unverified
// decoy document shares the same stage).
func (s *DocumentService) DeleteProductDocumentByActor(productID uint, stage int, actorRole string) error {
	isEmployee := strings.ToLower(strings.TrimSpace(actorRole)) == "employee"
	var deletedDocs []models.ProductDocument
	err := s.repo.GetDB().Transaction(func(tx *gorm.DB) error {
		var docs []models.ProductDocument
		if err := tx.Where("product_id = ? AND stage = ?", productID, stage).Find(&docs).Error; err != nil {
			return err
		}
		if len(docs) == 0 {
			return fmt.Errorf("document not found")
		}
		if isEmployee {
			for _, d := range docs {
				if d.IsVerified {
					return ErrVerifiedDocumentDeleteForbidden
				}
			}
		}
		delQ := tx.Where("product_id = ? AND stage = ?", productID, stage)
		if isEmployee {
			delQ = delQ.Where("is_verified = ?", false)
		}
		res := delQ.Delete(&models.ProductDocument{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			if isEmployee {
				return ErrVerifiedDocumentDeleteForbidden
			}
			return fmt.Errorf("document not found")
		}
		for _, d := range docs {
			_, _ = governance.VoidPendingForEntityTx(tx, 0, models.ApprovalEntityProductDoc, d.ID, 0, actorRole, "Document removed from deal stage")
		}
		deletedDocs = docs
		return nil
	})
	if err != nil {
		return err
	}

	manifestDocIDs := make(map[uint]struct{})
	shipIDs := make(map[uint]struct{})
	for _, doc := range deletedDocs {
		if doc.FilePath != "" {
			_ = os.Remove(doc.FilePath)
		}
		if doc.ShipmentID != nil {
			manifestDocIDs[doc.ID] = struct{}{}
			shipIDs[*doc.ShipmentID] = struct{}{}
		}
	}
	if s.repo != nil && s.repo.GetDB() != nil {
		for shipID := range shipIDs {
			var ship models.Shipment
			if findErr := s.repo.GetDB().Where("id = ?", shipID).First(&ship).Error; findErr == nil {
				var meta cargo.TraceabilityMeta
				if len(ship.TraceabilityMeta) > 0 {
					_ = json.Unmarshal(ship.TraceabilityMeta, &meta)
				}
				if _, matched := manifestDocIDs[meta.ManifestDocID]; matched {
					meta.AnnexAttached = false
					meta.ManifestDocID = 0
					meta.ManifestDocName = ""
					meta.ManifestSlot = ""
					if metaBytes, mErr := json.Marshal(meta); mErr == nil {
						updates := map[string]interface{}{"traceability_meta": datatypes.JSON(metaBytes)}
						if strings.EqualFold(ship.TraceabilityMode, cargo.TraceModeManifest) && strings.TrimSpace(ship.TraceabilityRef) == "" {
							updates["traceability_mode"] = cargo.TraceModeNone
						}
						_ = s.repo.GetDB().Model(&models.Shipment{}).Where("id = ?", ship.ID).Updates(updates).Error
					}
				}
			}
		}
	}
	return s.healthService.RecalculateHealth(productID)
}

// BuildProductFilePath is deprecated and no longer used (now streams to R2).
func (s *DocumentService) BuildProductFilePath(leadID, productID uint, stage int, filename string) string {
	return ""
}
