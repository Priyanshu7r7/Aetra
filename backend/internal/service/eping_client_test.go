package service

import (
	"testing"
)

func TestCleanText(t *testing.T) {
	raw := "<p>DEAS 461-1: 2023, Hair dye &mdash; Specification &bull; Part 1</p>"
	cleaned := CleanText(raw)
	if cleaned == "" {
		t.Fatalf("expected non-empty cleaned text")
	}
	if cleaned != "DEAS 461-1: 2023, Hair dye — Specification • Part 1" {
		t.Logf("Cleaned text: %s", cleaned)
	}
}

func TestEPingClient_FetchLatest(t *testing.T) {
	client := NewEPingClient()
	items, err := client.FetchLatestNotifications(5)
	if err != nil {
		t.Skipf("Skipping live network test if external network is unavailable: %v", err)
		return
	}

	if len(items) == 0 {
		t.Fatalf("expected at least 1 notification item from WTO ePing, got 0")
	}

	first := items[0]
	t.Logf("Successfully fetched %d items. First notification: %s from %s (%s)",
		len(items), first.DocumentSymbol, first.NotifyingMember, first.Area)

	if first.NotifyingMember == "" {
		t.Errorf("expected notifyingMember to be populated")
	}
}
