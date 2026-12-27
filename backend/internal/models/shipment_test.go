package models

import (
	"testing"
)

func TestFormatShipmentCode(t *testing.T) {
	tests := []struct {
		seq      int
		expected string
	}{
		{0, "A"},
		{1, "A"},
		{2, "B"},
		{3, "C"},
		{26, "Z"},
		{27, "AA"},
		{28, "AB"},
		{52, "AZ"},
		{53, "BA"},
	}

	for _, tc := range tests {
		actual := FormatShipmentCode(tc.seq)
		if actual != tc.expected {
			t.Errorf("FormatShipmentCode(%d) = %s; want %s", tc.seq, actual, tc.expected)
		}
	}
}
