package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"

	"github.com/redis/go-redis/v9"
	"gorm.io/datatypes"
)

func schemaMetaCountries(uiSchema map[string]interface{}) (effectiveOrigin, effectiveDispatch string) {
	meta, ok := uiSchema["_meta"].(map[string]interface{})
	if !ok {
		return "", ""
	}
	if o, ok := meta["effective_origin"].(string); ok {
		effectiveOrigin = strings.ToUpper(strings.TrimSpace(o))
	}
	if d, ok := meta["effective_dispatch"].(string); ok {
		effectiveDispatch = strings.ToUpper(strings.TrimSpace(d))
	}
	return effectiveOrigin, effectiveDispatch
}

func resolveFieldOwnership(key string, defMap map[string]interface{}, effectiveOrigin, effectiveDispatch string) (storageKey, fieldCountry string) {
	storageKey = key
	fieldCountry = effectiveOrigin
	if src, ok := defMap["source_license_key"].(string); ok && strings.TrimSpace(src) != "" {
		storageKey = strings.TrimSpace(src)
		fieldCountry = effectiveDispatch
	}
	return storageKey, fieldCountry
}

func normalizeFirmISO(firm *models.FirmProfile) string {
	if firm == nil {
		return ""
	}
	return compliance.SharedSchemaBuilder().NormalizeCountry(firm.FirmCountry)
}

// ResolveSchemaFirmDefaults extracts matching company-level sector licenses from FirmProfile
// in O(K) time strictly for fields marked firm_default_eligible belonging to FirmProfile's country.
func ResolveSchemaFirmDefaults(firm *models.FirmProfile, uiSchema map[string]interface{}) map[string]string {
	defaults := make(map[string]string)
	if firm == nil || len(firm.SectorLicenses) == 0 || uiSchema == nil {
		return defaults
	}
	props, ok := uiSchema["properties"].(map[string]interface{})
	if !ok || len(props) == 0 {
		return defaults
	}

	var stored map[string]string
	if err := json.Unmarshal(firm.SectorLicenses, &stored); err != nil || len(stored) == 0 {
		return defaults
	}

	firmCountry := normalizeFirmISO(firm)
	effectiveOrigin, effectiveDispatch := schemaMetaCountries(uiSchema)

	for key, rawDef := range props {
		defMap, ok := rawDef.(map[string]interface{})
		if !ok {
			continue
		}
		eligible, _ := defMap["firm_default_eligible"].(bool)
		if !eligible {
			continue
		}
		storageKey, fieldCountry := resolveFieldOwnership(key, defMap, effectiveOrigin, effectiveDispatch)
		if firmCountry != "" && fieldCountry != "" && firmCountry != fieldCountry {
			continue // Never leak domestic firm defaults onto foreign supplier/third-country fields
		}
		if val := strings.TrimSpace(stored[storageKey]); val != "" {
			defaults[key] = val
		}
	}
	return defaults
}

// CanMutateFirmSectorDefaults enforces RBAC so junior operators only apply per-deal overrides
// while firm owners / admins can auto-learn or update firm-wide default licenses.
func CanMutateFirmSectorDefaults(userRole string) bool {
	r := strings.ToLower(strings.TrimSpace(userRole))
	return r == "" || r == "firm_owner" || r == "individual" || r == "admin" || r == "super_admin"
}

// EvictFirmProfileCache removes any cached GET /api/firm/profile entry after license mutation.
func EvictFirmProfileCache(redisClient *redis.Client, firmID uint) {
	if redisClient == nil || firmID == 0 {
		return
	}
	cacheKey := fmt.Sprintf("api_cache:firm_%d:/api/firm/profile", firmID)
	_ = redisClient.Del(context.Background(), cacheKey).Err()
}

// SyncEligibleLicensesToFirm updates FirmProfile.SectorLicenses without an explicit dispatch country.
func SyncEligibleLicensesToFirm(
	firmRepo *repository.FirmRepository,
	redisClient *redis.Client,
	schemaBuilder *compliance.SchemaBuilder,
	firmID uint,
	userRole string,
	hsCode string,
	origin string,
	dest string,
	categoryData datatypes.JSON,
	explicitSyncKeys []string,
) error {
	return SyncEligibleLicensesWithDispatch(firmRepo, redisClient, schemaBuilder, firmID, userRole, hsCode, origin, "", dest, categoryData, explicitSyncKeys)
}

// SyncEligibleLicensesWithDispatch updates FirmProfile.SectorLicenses from a saved deal's CategoryData:
//   - Only fields marked firm_default_eligible in SchemaBuilder are ever considered.
//   - Third-country fields (Origin/Dispatch != FirmCountry) are strictly skipped so foreign supplier permits never overwrite Firm Profile.
//   - Existing saved defaults are NEVER silently overwritten unless the key appears in explicitSyncKeys.
//   - RBAC guard prevents non-authorized roles from modifying firm defaults.
func SyncEligibleLicensesWithDispatch(
	firmRepo *repository.FirmRepository,
	redisClient *redis.Client,
	schemaBuilder *compliance.SchemaBuilder,
	firmID uint,
	userRole string,
	hsCode string,
	origin string,
	dispatch string,
	dest string,
	categoryData datatypes.JSON,
	explicitSyncKeys []string,
) error {
	if firmRepo == nil || schemaBuilder == nil || firmID == 0 || len(categoryData) == 0 {
		return nil
	}
	if !CanMutateFirmSectorDefaults(userRole) {
		return nil
	}

	var dealCat map[string]interface{}
	if err := json.Unmarshal(categoryData, &dealCat); err != nil || len(dealCat) == 0 {
		return nil
	}

	uiSchema := schemaBuilder.BuildSchemaWithDispatch(hsCode, origin, dispatch, dest)
	props, ok := uiSchema["properties"].(map[string]interface{})
	if !ok || len(props) == 0 {
		return nil
	}

	firm, err := firmRepo.FindByUserID(firmID)
	if err != nil || firm == nil {
		return nil // Firm profile not yet initialized; deal data remains safely on LeadProduct
	}

	stored := make(map[string]string)
	if len(firm.SectorLicenses) > 0 {
		_ = json.Unmarshal(firm.SectorLicenses, &stored)
	}

	hasExplicitSelection := explicitSyncKeys != nil
	explicitSet := make(map[string]struct{}, len(explicitSyncKeys))
	for _, k := range explicitSyncKeys {
		if trimmed := strings.TrimSpace(k); trimmed != "" {
			explicitSet[trimmed] = struct{}{}
		}
	}

	firmCountry := normalizeFirmISO(firm)
	effectiveOrigin, effectiveDispatch := schemaMetaCountries(uiSchema)

	changed := false
	for key, rawDef := range props {
		defMap, ok := rawDef.(map[string]interface{})
		if !ok {
			continue
		}
		eligible, _ := defMap["firm_default_eligible"].(bool)
		if !eligible {
			continue
		}
		storageKey, fieldCountry := resolveFieldOwnership(key, defMap, effectiveOrigin, effectiveDispatch)
		if firmCountry != "" && fieldCountry != "" && firmCountry != fieldCountry {
			continue // Guard against saving foreign supplier/re-export origin licenses into domestic FirmProfile
		}

		rawVal, hasVal := dealCat[key]
		if !hasVal || rawVal == nil {
			continue
		}
		strVal := utils.CleanSingleLine(utils.NormalizeCodeUpper(fmt.Sprint(rawVal)))
		if strVal == "" || strVal == "<NIL>" {
			continue
		}

		curDefault := strings.TrimSpace(stored[storageKey])
		_, isExplicit := explicitSet[key]
		if !isExplicit && storageKey != key {
			_, isExplicit = explicitSet[storageKey]
		}

		shouldWrite := false
		if hasExplicitSelection {
			shouldWrite = isExplicit && curDefault != strVal
		} else {
			shouldWrite = curDefault == ""
		}
		if shouldWrite {
			stored[storageKey] = strVal
			changed = true
		}
	}

	if !changed {
		return nil
	}

	payload, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := firmRepo.UpdateSectorLicenses(firmID, datatypes.JSON(payload)); err != nil {
		return err
	}
	EvictFirmProfileCache(redisClient, firmID)
	return nil
}
