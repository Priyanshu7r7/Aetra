package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

const (
	GenesisHash  = "GENESIS"
	LegacyPrefix = "LEGACY_"
)

// escapeField ensures unambiguous canonical boundaries by escaping backslash and pipe delimiters.
func escapeField(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `|`, `\|`)
	return s
}

// formatTimeUTC canonicalizes timestamps at microsecond resolution in UTC so Postgres and SQLite
// match byte-for-byte after round-trip serialization.
func formatTimeUTC(t time.Time) string {
	return t.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

// ComputeEventHash computes a deterministic SHA-256 digest binding the chain link prev_hash
// to all immutable metadata and content attributes of a DealActivity entry.
func ComputeEventHash(ev *models.DealActivity) string {
	if ev == nil {
		return ""
	}
	prev := ev.PrevHash
	if prev == "" {
		prev = GenesisHash
	}

	var b strings.Builder
	b.Grow(256)
	b.WriteString(escapeField(prev))
	b.WriteByte('|')
	fmt.Fprintf(&b, "%d|%d|%s|%s|%s|%d|%s|%s|%s|%s|%s",
		ev.ProductID,
		ev.SeqNo,
		escapeField(ev.EventClass),
		escapeField(ev.Visibility),
		escapeField(ev.SourceEngine),
		ev.ActorUserID,
		escapeField(ev.Platform),
		escapeField(ev.Summary),
		escapeField(ev.DiffJSON),
		escapeField(ev.EvidenceSHA256),
		formatTimeUTC(ev.RecordedAt),
	)

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// VerifyChain performs an O(N) time, O(1) auxiliary space single-pass rolling verification across
// chronologically ordered events for a deal (seq_no ASC).
// Legacy rows sealed during migration 000026 carry LegacyPrefix and act as the verifiable anchor
// from which subsequent native SHA-256 rows chain without gap.
func VerifyChain(events []models.DealActivity) models.LedgerChainReport {
	report := models.LedgerChainReport{
		Valid:       true,
		TotalEvents: len(events),
	}
	if len(events) == 0 {
		return report
	}

	var expectedPrev = GenesisHash
	var expectedSeq int64 = 1

	for i := range events {
		ev := &events[i]
		report.HeadSeq = ev.SeqNo
		report.HeadHash = ev.EventHash

		if ev.SeqNo != expectedSeq {
			report.Valid = false
			report.BrokenAtSeq = expectedSeq
			report.Reason = fmt.Sprintf("sequence gap detected: expected seq %d, found %d", expectedSeq, ev.SeqNo)
			return report
		}

		// Legacy rows created prior to migration 000026 carry LEGACY_<56-hex> hashes.
		if strings.HasPrefix(ev.EventHash, LegacyPrefix) && len(ev.EventHash) > len(LegacyPrefix)+16 {
			report.LegacyCount++
			expectedPrev = ev.EventHash
			expectedSeq++
			continue
		}

		if ev.PrevHash != expectedPrev {
			report.Valid = false
			report.BrokenAtSeq = ev.SeqNo
			report.Reason = fmt.Sprintf("chain link mismatch at seq %d", ev.SeqNo)
			return report
		}

		recomputed := ComputeEventHash(ev)
		if ev.EventHash != recomputed {
			report.Valid = false
			report.BrokenAtSeq = ev.SeqNo
			report.Reason = fmt.Sprintf("payload hash tampered at seq %d", ev.SeqNo)
			return report
		}

		expectedPrev = ev.EventHash
		expectedSeq++
	}

	return report
}
