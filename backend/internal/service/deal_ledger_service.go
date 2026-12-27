package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const backdateThreshold = 24 * time.Hour

// AppendLedgerEventInput holds parameters for recording an immutable or comms ledger entry.
type AppendLedgerEventInput struct {
	ProductID           uint
	StageID             int
	EventClass          string
	Visibility          string
	Platform            string
	ActivityType        string
	Direction           string
	Outcome             string
	CounterpartyContact string
	Summary             string
	Remarks             string
	BuyerResponse       string
	NextAction          string
	FollowUpDate        *time.Time
	LinkedEntityType    string
	LinkedEntityID      *uint
	DiffJSON            string
	EvidenceFilePath    string
	EvidenceFileName    string
	EvidenceSHA256      string
	OccurredAt          *time.Time
	AmendedFromID       *uint
	Actor               ledger.ActorContext
}

// DealLedgerService manages append-only, hash-chained deal events and O(log N + K) cursor reads.
type DealLedgerService struct {
	db *gorm.DB
}

// NewDealLedgerService constructs a DealLedgerService backed by db.
func NewDealLedgerService(db *gorm.DB) *DealLedgerService {
	return &DealLedgerService{db: db}
}

// AppendEventTx appends an event inside an existing DB transaction with O(log N) tail lookup,
// row locking on lead_products, monotonic seq_no assignment, SHA-256 chaining, and optional commitment creation.
func (s *DealLedgerService) AppendEventTx(tx *gorm.DB, in AppendLedgerEventInput) (*models.DealActivity, error) {
	if strings.TrimSpace(in.Summary) == "" {
		return nil, errors.New("summary is required")
	}

	// Lock parent product row so concurrent appends serialize per deal without cross-deal contention.
	var lockProduct models.LeadProduct
	lockQuery := tx.Model(&models.LeadProduct{})
	if tx.Dialector.Name() == "postgres" {
		lockQuery = lockQuery.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := lockQuery.Select("id", "pipeline_stage").First(&lockProduct, in.ProductID).Error; err != nil {
		return nil, err
	}

	// O(log N) tail lookup via composite index (product_id, seq_no DESC).
	var tail models.DealActivity
	var nextSeq int64 = 1
	prevHash := ledger.GenesisHash
	err := tx.Where("product_id = ?", in.ProductID).Order("seq_no DESC").Limit(1).First(&tail).Error
	if err == nil {
		nextSeq = tail.SeqNo + 1
		if tail.EventHash != "" {
			prevHash = tail.EventHash
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	nowUTC := time.Now().UTC().Truncate(time.Microsecond)
	occurredUTC := nowUTC
	if in.OccurredAt != nil && !in.OccurredAt.IsZero() {
		occurredUTC = in.OccurredAt.UTC().Truncate(time.Microsecond)
	}
	isBackdated := nowUTC.Sub(occurredUTC) > backdateThreshold

	eventClass := in.EventClass
	if eventClass == "" {
		eventClass = models.EventClassTradeComms
	}
	visibility := in.Visibility
	if visibility == "" {
		if models.IsImmutableClass(eventClass) {
			visibility = models.VisibilityComplianceLocked
		} else {
			visibility = models.VisibilityTradeRecord
		}
	}
	stageID := in.StageID
	if stageID <= 0 {
		stageID = lockProduct.PipelineStage
		if stageID <= 0 {
			stageID = 1
		}
	}
	direction := strings.ToUpper(strings.TrimSpace(in.Direction))
	if direction == "" {
		if models.IsImmutableClass(eventClass) {
			direction = "INTERNAL"
		} else {
			direction = "OUTBOUND"
		}
	}
	outcome := strings.ToUpper(strings.TrimSpace(in.Outcome))
	if outcome == "" {
		outcome = "INFO"
	}
	platform := strings.TrimSpace(in.Platform)
	if platform == "" {
		platform = "System Audit"
	}
	activityType := strings.TrimSpace(in.ActivityType)
	if activityType == "" {
		activityType = "Interaction"
	}
	sourceEngine := strings.TrimSpace(in.Actor.SourceEngine)
	if sourceEngine == "" {
		sourceEngine = "USER_UI"
	}

	ev := &models.DealActivity{
		ProductID:           in.ProductID,
		SeqNo:               nextSeq,
		StageID:             uint(stageID),
		EventClass:          eventClass,
		Visibility:          visibility,
		Status:              models.LedgerStatusActive,
		SourceEngine:        sourceEngine,
		Platform:            platform,
		ActivityType:        activityType,
		ActorUserID:         in.Actor.UserID,
		ActorName:           in.Actor.Name,
		ActorRole:           in.Actor.Role,
		ClientIP:            in.Actor.ClientIP,
		Direction:           direction,
		Outcome:             outcome,
		CounterpartyContact: strings.TrimSpace(in.CounterpartyContact),
		Summary:             strings.TrimSpace(in.Summary),
		Remarks:             strings.TrimSpace(in.Remarks),
		BuyerResponse:       strings.TrimSpace(in.BuyerResponse),
		NextAction:          strings.TrimSpace(in.NextAction),
		FollowUpDate:        in.FollowUpDate,
		LinkedEntityType:    in.LinkedEntityType,
		LinkedEntityID:      in.LinkedEntityID,
		DiffJSON:            in.DiffJSON,
		EvidenceFilePath:    in.EvidenceFilePath,
		EvidenceFileName:    in.EvidenceFileName,
		EvidenceSHA256:      in.EvidenceSHA256,
		OccurredAt:          &occurredUTC,
		RecordedAt:          nowUTC,
		IsBackdated:         isBackdated,
		AmendedFromID:       in.AmendedFromID,
		PrevHash:            prevHash,
		CreatedAt:           nowUTC,
	}
	ev.EventHash = ledger.ComputeEventHash(ev)

	if err := tx.Create(ev).Error; err != nil {
		return nil, fmt.Errorf("failed to create ledger entry: %w", err)
	}

	// Persist closed-loop follow-up commitment atomically in the same transaction.
	if ev.NextAction != "" {
		due := nowUTC.AddDate(0, 0, 3)
		if ev.FollowUpDate != nil && !ev.FollowUpDate.IsZero() {
			due = ev.FollowUpDate.UTC()
		}
		firmID := in.Actor.FirmID
		if firmID == 0 {
			var leadFirmID uint
			_ = tx.Table("leads").
				Joins("JOIN lead_products ON lead_products.lead_id = leads.id").
				Where("lead_products.id = ?", in.ProductID).
				Pluck("leads.firm_id", &leadFirmID).Error
			firmID = leadFirmID
		}
		actID := ev.ID
		commitment := &models.DealCommitment{
			ProductID:        in.ProductID,
			FirmID:           firmID,
			ActivityID:       &actID,
			Title:            truncateStr(ev.NextAction, 250),
			DueAt:            due,
			Status:           models.CommitmentOpen,
			AssignedToUserID: in.Actor.UserID,
			AssignedToName:   in.Actor.Name,
			CreatedByUserID:  in.Actor.UserID,
			CreatedByName:    in.Actor.Name,
			Version:          1,
			CreatedAt:        nowUTC,
			UpdatedAt:        nowUTC,
		}
		if err := tx.Create(commitment).Error; err != nil {
			return nil, fmt.Errorf("failed to create follow-up commitment: %w", err)
		}
	}

	return ev, nil
}

// AppendEvent wraps AppendEventTx in a database transaction and updates Deal Health asynchronously/cleanly.
func (s *DealLedgerService) AppendEvent(in AppendLedgerEventInput) (*models.DealActivity, error) {
	var created *models.DealActivity
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = s.AppendEventTx(tx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	RecalculateDealHealthDB(s.db, in.ProductID)
	return created, nil
}

// AppendOwnedComms appends a TRADE_COMMS event after strictly verifying firm ownership and non-buyer role.
func (s *DealLedgerService) AppendOwnedComms(firmID, userID uint, role string, in AppendLedgerEventInput) (*models.DealActivity, error) {
	if _, _, err := ledger.VerifyDealOwnership(s.db, in.ProductID, firmID, role, true); err != nil {
		return nil, err
	}
	in.EventClass = models.EventClassTradeComms
	in.Visibility = models.VisibilityTradeRecord
	return s.AppendEvent(in)
}

// AmendCommsEntry marks an active TRADE_COMMS entry as AMENDED and appends a linked revision
// in the hash chain rather than mutating historical text.
func (s *DealLedgerService) AmendCommsEntry(activityID, firmID uint, role string, updatedSummary, updatedRemarks, buyerResponse string, actor ledger.ActorContext) (*models.DealActivity, error) {
	var original models.DealActivity
	if err := s.db.First(&original, activityID).Error; err != nil {
		return nil, err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, original.ProductID, firmID, role, true); err != nil {
		return nil, err
	}
	if models.IsImmutableClass(original.EventClass) {
		return nil, ledger.ErrImmutableEntry
	}
	if original.Status != models.LedgerStatusActive {
		return nil, ledger.ErrInvalidAmendment
	}

	var amended *models.DealActivity
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.DealActivity{}).
			Where("id = ? AND status = ?", original.ID, models.LedgerStatusActive).
			Update("status", models.LedgerStatusAmended).Error; err != nil {
			return err
		}
		origID := original.ID
		var err error
		amended, err = s.AppendEventTx(tx, AppendLedgerEventInput{
			ProductID:           original.ProductID,
			StageID:             int(original.StageID),
			EventClass:          models.EventClassTradeComms,
			Visibility:          models.VisibilityTradeRecord,
			Platform:            original.Platform,
			ActivityType:        original.ActivityType,
			Direction:           original.Direction,
			Outcome:             original.Outcome,
			CounterpartyContact: original.CounterpartyContact,
			Summary:             updatedSummary,
			Remarks:             updatedRemarks,
			BuyerResponse:       buyerResponse,
			OccurredAt:          original.OccurredAt,
			AmendedFromID:       &origID,
			Actor:               actor,
		})
		return err
	})
	return amended, err
}

// RetractCommsEntry refuses deletion of immutable compliance entries (ErrImmutableEntry) and
// soft-retracts TRADE_COMMS entries by appending a tamper-evident RETRACTION ledger event.
func (s *DealLedgerService) RetractCommsEntry(activityID, firmID uint, role, reason string, actor ledger.ActorContext) (*models.DealActivity, error) {
	var original models.DealActivity
	if err := s.db.First(&original, activityID).Error; err != nil {
		return nil, err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, original.ProductID, firmID, role, true); err != nil {
		return nil, err
	}
	if models.IsImmutableClass(original.EventClass) {
		return nil, ledger.ErrImmutableEntry
	}
	if original.Status == models.LedgerStatusRetracted {
		return nil, ledger.ErrInvalidAmendment
	}

	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "Retracted by authorized team member"
	}

	var retractionEvent *models.DealActivity
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC().Truncate(time.Microsecond)
		if err := tx.Model(&models.DealActivity{}).
			Where("id = ?", original.ID).
			Updates(map[string]interface{}{
				"status":            models.LedgerStatusRetracted,
				"retracted_at":      now,
				"retraction_reason": cleanReason,
			}).Error; err != nil {
			return err
		}

		origID := original.ID
		var err error
		retractionEvent, err = s.AppendEventTx(tx, AppendLedgerEventInput{
			ProductID:     original.ProductID,
			StageID:       int(original.StageID),
			EventClass:    models.EventClassRetraction,
			Visibility:    models.VisibilityComplianceLocked,
			Platform:      "System Audit",
			ActivityType:  "Retraction",
			Direction:     "INTERNAL",
			Outcome:       "INFO",
			Summary:       fmt.Sprintf("%s retracted comms entry #%d (%s)", actor.Name, original.SeqNo, cleanReason),
			Remarks:       cleanReason,
			AmendedFromID: &origID,
			Actor:         actor,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	RecalculateDealHealthDB(s.db, original.ProductID)
	return retractionEvent, nil
}

// VerifyDealChain loads a deal's events in ascending seq_no order and runs O(N) chain verification.
func (s *DealLedgerService) VerifyDealChain(productID, firmID uint, role string) (*models.LedgerChainReport, error) {
	if _, _, err := ledger.VerifyDealOwnership(s.db, productID, firmID, role, role == "buyer"); err != nil {
		return nil, err
	}
	var events []models.DealActivity
	if err := s.db.Where("product_id = ?", productID).Order("seq_no ASC").Find(&events).Error; err != nil {
		return nil, err
	}
	rep := ledger.VerifyChain(events)
	return &rep, nil
}

// ListLedgerCursor returns an O(log N + K) keyset-paginated slice of ledger events plus chain status,
// open commitments, and team notes (redacting internal notes if role == "buyer").
func (s *DealLedgerService) ListLedgerCursor(productID, firmID uint, role string, cursorSeq int64, limit int) (*models.LedgerCursorPage, error) {
	isBuyer := role == "buyer"
	if _, _, err := ledger.VerifyDealOwnership(s.db, productID, firmID, role, false); err != nil {
		return nil, err
	}

	if limit <= 0 || limit > 100 {
		limit = 30
	}

	query := s.db.Where("product_id = ?", productID)
	if isBuyer {
		query = query.Where("visibility = ?", models.VisibilityTradeRecord)
	}
	if cursorSeq > 0 {
		query = query.Where("seq_no < ?", cursorSeq)
	}

	var rows []models.DealActivity
	if err := query.Order("seq_no DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	var nextCursor int64
	if len(rows) > 0 {
		nextCursor = rows[len(rows)-1].SeqNo
	}

	var allForChain []models.DealActivity
	_ = s.db.Where("product_id = ?", productID).Order("seq_no ASC").Find(&allForChain).Error
	chainReport := ledger.VerifyChain(allForChain)

	page := &models.LedgerCursorPage{
		Events:      rows,
		NextCursor:  nextCursor,
		HasMore:     hasMore,
		ChainStatus: chainReport,
	}

	if !isBuyer {
		_ = s.db.Where("product_id = ?", productID).
			Order("CASE WHEN status = 'OPEN' THEN 0 ELSE 1 END ASC, due_at ASC").
			Find(&page.Commitments).Error
		_ = s.db.Where("product_id = ?", productID).
			Order("is_pinned DESC, created_at DESC").
			Find(&page.Notes).Error
	}

	return page, nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
