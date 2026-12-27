package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Desk preset constants (5 clean SoD-safe functional desks + general default).
const (
	DeskGeneral       = "general"
	DeskSales         = "sales"
	DeskDocsLogistics = "docs_logistics"
	DeskCompliance    = "compliance"
	DeskFinance       = "finance"
	DeskAuditor       = "auditor"
)

// Capability keys evaluated in O(1) via map[string]struct{}.
const (
	CapLeadsWrite            = "leads:write"
	CapDocsDraft             = "docs:draft"
	CapDocsFinalize          = "docs:finalize"
	CapDocsApprove           = "docs:approve"
	CapProductDocVerify      = "product_docs:verify"
	CapSanctionsOverride     = "sanctions:override"
	CapBankEdit              = "bank:edit"
	CapBankApprove           = "bank:approve"
	CapCostsView             = "costs:view"
	CapAuditRead             = "audit:read"
	CapApprovalsRead         = "approvals:read"
	CapApprovalsDecide       = "approvals:decide"
	CapGovernancePolicyWrite = "governance:policy"
)

var (
	ErrInvalidDesk = errors.New("invalid desk preset")
	ErrSoDConflict = errors.New("segregation of duties violation")
)

var validDesks = map[string]struct{}{
	DeskGeneral:       {},
	DeskSales:         {},
	DeskDocsLogistics: {},
	DeskCompliance:    {},
	DeskFinance:       {},
	DeskAuditor:       {},
}

var deskPresets = map[string][]string{
	DeskGeneral: {
		CapLeadsWrite, CapDocsDraft, CapApprovalsRead,
	},
	DeskSales: {
		CapLeadsWrite, CapApprovalsRead,
	},
	DeskDocsLogistics: {
		CapDocsDraft, CapDocsFinalize, CapProductDocVerify, CapApprovalsRead,
	},
	DeskCompliance: {
		CapSanctionsOverride, CapProductDocVerify, CapAuditRead, CapApprovalsRead, CapApprovalsDecide,
	},
	DeskFinance: {
		CapBankEdit, CapBankApprove, CapCostsView, CapApprovalsRead, CapApprovalsDecide,
	},
	DeskAuditor: {
		CapAuditRead, CapApprovalsRead, CapCostsView,
	},
}

// auditorForbiddenCaps enforces Static SoD: an auditor can NEVER receive write or approve rights.
var auditorForbiddenCaps = map[string]struct{}{
	CapLeadsWrite:            {},
	CapDocsDraft:             {},
	CapDocsFinalize:          {},
	CapDocsApprove:           {},
	CapProductDocVerify:      {},
	CapSanctionsOverride:     {},
	CapBankEdit:              {},
	CapBankApprove:           {},
	CapApprovalsDecide:       {},
	CapGovernancePolicyWrite: {},
}

// IsValidDesk reports whether desk is one of the 6 allowed DB presets.
func IsValidDesk(desk string) bool {
	_, ok := validDesks[strings.ToLower(strings.TrimSpace(desk))]
	return ok
}

// NormalizeDesk normalizes empty desk values to general.
func NormalizeDesk(desk string) string {
	d := strings.ToLower(strings.TrimSpace(desk))
	if d == "" {
		return DeskGeneral
	}
	return d
}

// AllCapabilityKeys returns a copy of known capabilities for validation.
func AllCapabilityKeys() map[string]struct{} {
	return map[string]struct{}{
		CapLeadsWrite:            {},
		CapDocsDraft:             {},
		CapDocsFinalize:          {},
		CapDocsApprove:           {},
		CapProductDocVerify:      {},
		CapSanctionsOverride:     {},
		CapBankEdit:              {},
		CapBankApprove:           {},
		CapCostsView:             {},
		CapAuditRead:             {},
		CapApprovalsRead:         {},
		CapApprovalsDecide:       {},
		CapGovernancePolicyWrite: {},
	}
}

// ValidateDeskAndOverrides checks desk validity and Static SoD constraints on Enterprise permission overrides.
func ValidateDeskAndOverrides(desk string, overrides map[string]bool) error {
	norm := NormalizeDesk(desk)
	if !IsValidDesk(norm) {
		return fmt.Errorf("%w: %q", ErrInvalidDesk, desk)
	}
	if len(overrides) == 0 {
		return nil
	}
	known := AllCapabilityKeys()
	normOverrides := make(map[string]bool, len(overrides))
	for k, enabled := range overrides {
		capKey := strings.ToLower(strings.TrimSpace(k))
		if _, ok := known[capKey]; !ok {
			return fmt.Errorf("unknown capability: %q", k)
		}
		normOverrides[capKey] = enabled
		if norm == DeskAuditor && enabled {
			if _, forbidden := auditorForbiddenCaps[capKey]; forbidden {
				return fmt.Errorf("%w: auditor desk cannot hold %q", ErrSoDConflict, capKey)
			}
		}
	}
	// Forbidden pair: a single user override cannot simultaneously hold sanctions:override AND bank:approve unless Owner.
	if normOverrides[CapSanctionsOverride] && normOverrides[CapBankApprove] {
		return fmt.Errorf("%w: cannot grant both %s and %s on a single desk override", ErrSoDConflict, CapSanctionsOverride, CapBankApprove)
	}
	return nil
}

// ResolveCapabilities computes the effective O(1) capability set for a user role + desk + overrides.
// super_admin intentionally receives NO customer-firm Maker/Checker capabilities.
func ResolveCapabilities(role, desk string, permissionsJSON []byte) map[string]struct{} {
	caps := make(map[string]struct{}, 12)
	r := strings.ToLower(strings.TrimSpace(role))
	normDesk := NormalizeDesk(desk)

	// Vendor super_admin is strictly isolated from acting as Maker/Checker inside customer firms.
	if r == "super_admin" || r == "buyer" || r == "" {
		return caps
	}

	if r == "firm_owner" || r == "individual" {
		for k := range AllCapabilityKeys() {
			caps[k] = struct{}{}
		}
		return caps
	}

	// Base capabilities from desk preset.
	if preset, ok := deskPresets[normDesk]; ok {
		for _, c := range preset {
			caps[c] = struct{}{}
		}
	} else {
		for _, c := range deskPresets[DeskGeneral] {
			caps[c] = struct{}{}
		}
	}

	// Managers inherit Checker baseline unless explicitly placed on Auditor or Sales read-only desk.
	if r == "manager" && normDesk != DeskAuditor {
		caps[CapDocsApprove] = struct{}{}
		caps[CapDocsFinalize] = struct{}{}
		caps[CapProductDocVerify] = struct{}{}
		caps[CapApprovalsRead] = struct{}{}
		caps[CapApprovalsDecide] = struct{}{}
		caps[CapAuditRead] = struct{}{}
		if normDesk == DeskGeneral || normDesk == DeskCompliance {
			caps[CapSanctionsOverride] = struct{}{}
		}
		if normDesk == DeskGeneral || normDesk == DeskFinance {
			caps[CapBankApprove] = struct{}{}
		}
	}

	// Apply Enterprise JSON overrides (still respecting Static SoD for auditor).
	if len(permissionsJSON) > 0 && string(permissionsJSON) != "{}" && string(permissionsJSON) != "null" {
		var overrides map[string]bool
		if err := json.Unmarshal(permissionsJSON, &overrides); err == nil {
			known := AllCapabilityKeys()
			for k, enabled := range overrides {
				capKey := strings.ToLower(strings.TrimSpace(k))
				if _, ok := known[capKey]; !ok {
					continue
				}
				if enabled {
					if normDesk == DeskAuditor {
						if _, forbidden := auditorForbiddenCaps[capKey]; forbidden {
							continue
						}
					}
					caps[capKey] = struct{}{}
				} else {
					delete(caps, capKey)
				}
			}
		}
	}

	return caps
}

// HasCapability checks whether caps contains the required capability in O(1).
func HasCapability(caps map[string]struct{}, required string) bool {
	if len(caps) == 0 || required == "" {
		return false
	}
	_, ok := caps[required]
	return ok
}

// RequiredCheckerCapability returns the capability required to decide a given entity type.
func RequiredCheckerCapability(entityType string) string {
	switch entityType {
	case "generated_doc":
		return CapDocsApprove
	case "product_doc":
		return CapProductDocVerify
	case "sanctions_override":
		return CapSanctionsOverride
	case "bank_change":
		return CapBankApprove
	default:
		return CapApprovalsDecide
	}
}
