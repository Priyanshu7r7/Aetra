package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BuildIntelLaneSignature computes the deterministic, canonical route + HS + shipment key
// used identically across unlock checks, billing deduplication, and CAS storage.
func BuildIntelLaneSignature(in ProductIntelligenceInput) string {
	origin := strings.ToUpper(strings.TrimSpace(in.OriginCountry))
	dispatch := strings.ToUpper(strings.TrimSpace(in.DispatchCountry))
	if dispatch == "" {
		dispatch = origin
	}
	dest := strings.ToUpper(strings.TrimSpace(in.DestinationCountry))
	cleanHS := compliance.CleanHsCode(in.HsCode)
	if len(cleanHS) > 6 {
		cleanHS = cleanHS[:6]
	}
	if cleanHS == "" {
		cleanHS = "NO_HS"
	}
	mode := strings.ToLower(strings.TrimSpace(in.TransportMode))
	if mode == "" {
		mode = "sea"
	}
	incoterm := strings.ToUpper(strings.TrimSpace(in.Incoterm))
	if incoterm == "" {
		incoterm = "NA"
	}
	haz := "0"
	if in.IsHazardous {
		haz = "1"
	}
	wood := "u"
	if in.HasWoodPackaging != nil {
		if *in.HasWoodPackaging {
			wood = "1"
		} else {
			wood = "0"
		}
	}
	sample := "0"
	if in.IsSample {
		sample = "1"
	}
	return fmt.Sprintf("v1:%s:%s:%s:%s:%s:%s:h%s:w%s:s%s", origin, dispatch, dest, cleanHS, mode, incoterm, haz, wood, sample)
}

// CanonicalPayloadHash strips per-deal volatile fields before hashing so identical lane reports
// across different deals and firms deduplicate to the exact same SHA-256 content address.
func CanonicalPayloadHash(view *ProductIntelligenceView) (string, []byte, error) {
	if view == nil {
		return "", nil, errors.New("cannot hash nil intelligence view")
	}
	canon := *view
	canon.ProductID = 0
	canon.ProductName = ""
	canon.FromCache = false
	canon.LastUpdated = time.Time{}
	if len(canon.ChecklistSuggestions) > 0 {
		cleanSugg := make([]ProductIntelligenceDocSuggestion, len(canon.ChecklistSuggestions))
		copy(cleanSugg, canon.ChecklistSuggestions)
		for i := range cleanSugg {
			cleanSugg[i].AlreadyAdded = false
		}
		canon.ChecklistSuggestions = cleanSugg
	}
	raw, err := json.Marshal(&canon)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw, nil
}

// StoreIntelBlobOnce inserts an immutable payload blob if its SHA-256 hash is not yet stored.
func StoreIntelBlobOnce(tx *gorm.DB, hash string, raw []byte) error {
	if tx == nil {
		return errors.New("nil transaction")
	}
	blob := models.IntelPayloadBlob{
		PayloadHash: hash,
		PayloadJSON: string(raw),
		ByteSize:    len(raw),
		CreatedAt:   time.Now().UTC(),
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&blob).Error
}

// IntelUnlockMeta holds lightweight unlock status without reading or decompressing JSONB payload blobs.
type IntelUnlockMeta struct {
	ID               uint      `json:"id"`
	LaneSignature    string    `json:"lane_signature"`
	PayloadHash      string    `json:"payload_hash"`
	UnlockedByUserID uint      `json:"unlocked_by_user_id"`
	TokensCharged    int       `json:"tokens_charged"`
	Version          int       `json:"version"`
	UnlockedAt       time.Time `json:"unlocked_at"`
}

// GetIntelUnlockMeta fetches either the exact-lane unlock or the latest unlock pointer for a deal
// without touching intel_payload_blobs (zero TOAST decompression cost).
func GetIntelUnlockMeta(db *gorm.DB, firmID, productID uint, laneSig string) (*IntelUnlockMeta, bool, error) {
	if db == nil || firmID == 0 || productID == 0 {
		return nil, false, nil
	}
	var exact models.DealIntelUnlock
	err := db.Select("id", "lane_signature", "payload_hash", "unlocked_by_user_id", "tokens_charged", "version", "unlocked_at").
		Where("firm_id = ? AND product_id = ? AND lane_signature = ?", firmID, productID, laneSig).
		First(&exact).Error
	if err == nil {
		return &IntelUnlockMeta{
			ID:               exact.ID,
			LaneSignature:    exact.LaneSignature,
			PayloadHash:      exact.PayloadHash,
			UnlockedByUserID: exact.UnlockedByUserID,
			TokensCharged:    exact.TokensCharged,
			Version:          exact.Version,
			UnlockedAt:       exact.UnlockedAt.UTC(),
		}, true, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	var latest models.DealIntelUnlock
	err = db.Select("id", "lane_signature", "payload_hash", "unlocked_by_user_id", "tokens_charged", "version", "unlocked_at").
		Where("firm_id = ? AND product_id = ?", firmID, productID).
		Order("unlocked_at DESC, id DESC").
		First(&latest).Error
	if err == nil {
		return &IntelUnlockMeta{
			ID:               latest.ID,
			LaneSignature:    latest.LaneSignature,
			PayloadHash:      latest.PayloadHash,
			UnlockedByUserID: latest.UnlockedByUserID,
			TokensCharged:    latest.TokensCharged,
			Version:          latest.Version,
			UnlockedAt:       latest.UnlockedAt.UTC(),
		}, false, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	return nil, false, err
}

// ReadIntelViewByHash loads and hydrates a stored CAS snapshot for a specific deal in O(1) by PK.
func ReadIntelViewByHash(db *gorm.DB, hash string, productID uint, productName string, unlockedAt time.Time) (*ProductIntelligenceView, error) {
	if db == nil || strings.TrimSpace(hash) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var blob models.IntelPayloadBlob
	if err := db.Select("payload_hash", "payload_json", "created_at").
		Where("payload_hash = ?", hash).
		First(&blob).Error; err != nil {
		return nil, err
	}
	var view ProductIntelligenceView
	if err := json.Unmarshal([]byte(blob.PayloadJSON), &view); err != nil {
		return nil, fmt.Errorf("corrupt intel snapshot blob %s: %w", hash, err)
	}
	view.ProductID = productID
	view.ProductName = productName
	view.FromCache = true
	if !unlockedAt.IsZero() {
		view.LastUpdated = unlockedAt.UTC()
	}
	return &view, nil
}
