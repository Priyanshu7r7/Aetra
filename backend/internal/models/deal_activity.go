package models

import "time"

// DealActivity stores an append-only, actor-attributed, hash-chained entry in a deal's ledger.
// Each entry represents either an immutable system/compliance event or a trade communication record.
type DealActivity struct {
	ID                  uint       `gorm:"primaryKey" json:"id"`
	ProductID           uint       `gorm:"not null;index;uniqueIndex:idx_deal_activities_prod_seq" json:"product_id"`
	SeqNo               int64      `gorm:"not null;default:0;uniqueIndex:idx_deal_activities_prod_seq" json:"seq_no"`
	StageID             uint       `gorm:"not null;default:1" json:"stage_id"`
	EventClass          string     `gorm:"type:varchar(32);not null;default:'TRADE_COMMS'" json:"event_class"`
	Visibility          string     `gorm:"type:varchar(24);not null;default:'TRADE_RECORD'" json:"visibility"`
	Status              string     `gorm:"type:varchar(20);not null;default:'ACTIVE'" json:"status"`
	SourceEngine        string     `gorm:"type:varchar(32);not null;default:'USER_UI'" json:"source_engine"`
	Platform            string     `gorm:"not null;default:'WhatsApp'" json:"platform"`
	ActivityType        string     `gorm:"not null;default:'Interaction'" json:"activity_type"`
	ActorUserID         uint       `gorm:"not null;default:0" json:"actor_user_id"`
	ActorName           string     `gorm:"type:varchar(150);not null;default:''" json:"actor_name"`
	ActorRole           string     `gorm:"type:varchar(64);not null;default:''" json:"actor_role"`
	ClientIP            string     `gorm:"type:varchar(64);not null;default:''" json:"-"`
	Direction           string     `gorm:"type:varchar(16);not null;default:'OUTBOUND'" json:"direction"`
	Outcome             string     `gorm:"type:varchar(32);not null;default:'INFO'" json:"outcome"`
	CounterpartyContact string     `gorm:"type:varchar(150);not null;default:''" json:"counterparty_contact"`
	Summary             string     `gorm:"type:text;not null" json:"summary"`
	Remarks             string     `gorm:"type:text" json:"remarks"`
	BuyerResponse       string     `gorm:"type:text" json:"buyer_response"`
	NextAction          string     `gorm:"type:text" json:"next_action"`
	FollowUpDate        *time.Time `json:"follow_up_date"`
	LinkedEntityType    string     `gorm:"type:varchar(32);not null;default:''" json:"linked_entity_type,omitempty"`
	LinkedEntityID      *uint      `json:"linked_entity_id,omitempty"`
	DiffJSON            string     `gorm:"type:text;not null;default:''" json:"diff_json,omitempty"`
	EvidenceFilePath    string     `gorm:"type:text;not null;default:''" json:"-"`
	EvidenceFileName    string     `gorm:"type:varchar(255);not null;default:''" json:"evidence_file_name,omitempty"`
	EvidenceSHA256      string     `gorm:"type:varchar(64);not null;default:''" json:"evidence_sha256,omitempty"`
	OccurredAt          *time.Time `json:"occurred_at"`
	RecordedAt          time.Time  `gorm:"not null" json:"recorded_at"`
	IsBackdated         bool       `gorm:"not null;default:false" json:"is_backdated"`
	AmendedFromID       *uint      `json:"amended_from_id,omitempty"`
	RetractedAt         *time.Time `json:"retracted_at,omitempty"`
	RetractionReason    string     `gorm:"type:text;not null;default:''" json:"retraction_reason,omitempty"`
	PrevHash            string     `gorm:"type:varchar(64);not null;default:''" json:"prev_hash"`
	EventHash           string     `gorm:"type:varchar(80);not null;default:''" json:"event_hash"`
	CreatedAt           time.Time  `json:"created_at"`
}
