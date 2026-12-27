package governance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// FieldDiff represents a single old -> new change rendered in red/green Approval Inbox views.
type FieldDiff struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// CanonicalJSONSHA256 computes a deterministic SHA-256 hex digest over any JSON-serializable value.
// Go's encoding/json sorts map keys lexicographically, guaranteeing canonical key order.
func CanonicalJSONSHA256(v interface{}) (string, error) {
	if v == nil {
		sum := sha256.Sum256([]byte("null"))
		return hex.EncodeToString(sum[:]), nil
	}
	var normalized interface{}
	switch raw := v.(type) {
	case []byte:
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		if err := json.Unmarshal(raw, &normalized); err != nil {
			// Hash raw bytes if not JSON.
			sum := sha256.Sum256(raw)
			return hex.EncodeToString(sum[:]), nil
		}
	case json.RawMessage:
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		if err := json.Unmarshal(raw, &normalized); err != nil {
			sum := sha256.Sum256(raw)
			return hex.EncodeToString(sum[:]), nil
		}
	case string:
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			trimmed = "{}"
		}
		if err := json.Unmarshal([]byte(trimmed), &normalized); err != nil {
			sum := sha256.Sum256([]byte(trimmed))
			return hex.EncodeToString(sum[:]), nil
		}
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		if err := json.Unmarshal(b, &normalized); err != nil {
			sum := sha256.Sum256(b)
			return hex.EncodeToString(sum[:]), nil
		}
	}
	canonical, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// FileBytesSHA256 streams an io.Reader into SHA-256 without buffering the entire file in RAM.
func FileBytesSHA256(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// MaskBankValue masks sensitive account/IBAN/SWIFT values to show only the last 4 characters.
func MaskBankValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "(empty)"
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}

func isSensitiveBankKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	return k == "bank_account_no" || k == "bank_iban" || k == "bank_swift"
}

// BuildFieldDiff computes a deterministic sorted old -> new diff between two maps.
// Sensitive bank keys are automatically masked so full account numbers never enter diffs or alerts.
func BuildFieldDiff(before, after map[string]interface{}) []FieldDiff {
	keysSet := make(map[string]struct{}, len(before)+len(after))
	for k := range before {
		keysSet[k] = struct{}{}
	}
	for k := range after {
		keysSet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keysSet))
	for k := range keysSet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	diffs := make([]FieldDiff, 0)
	for _, k := range keys {
		oldStr := formatDiffValue(k, before[k])
		newStr := formatDiffValue(k, after[k])
		if oldStr != newStr {
			diffs = append(diffs, FieldDiff{
				Field: k,
				Old:   oldStr,
				New:   newStr,
			})
		}
	}
	return diffs
}

func formatDiffValue(key string, v interface{}) string {
	if v == nil {
		return ""
	}
	var s string
	switch x := v.(type) {
	case string:
		s = strings.TrimSpace(x)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			s = fmt.Sprint(x)
		} else {
			s = strings.TrimSpace(string(b))
		}
	}
	if isSensitiveBankKey(key) {
		return MaskBankValue(s)
	}
	return s
}
