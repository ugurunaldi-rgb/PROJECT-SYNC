package provider_test

import (
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

func TestNameContains(t *testing.T) {
	for _, c := range []struct {
		name, q string
		want    bool
	}{
		{"FATURA_KASIM.pdf", "fatura kasım", true},
		{"İstanbul Işık.docx", "ISTANBUL ışık", true},
		{"So\u0308zles\u0327me.pdf", "sözleşme", true}, // o + combining dots
		{"rapor.pdf", "rapor 2025", false},
	} {
		if got := provider.NameContains(c.name, c.q); got != c.want {
			t.Errorf("%q in %q = %v", c.q, c.name, got)
		}
	}
}

func TestNameSimilar(t *testing.T) {
	for _, c := range []struct {
		name, q string
		want    bool
	}{
		{"Sözleşme 2025.pdf", "sozlesme", true},    // typed without the dots
		{"tez_son-hali.docx", "tezson", true},      // separators
		{"Fatura Kasım.pdf", "fatuar", true},       // two letters swapped
		{"Fatura Kasım.pdf", "fatra kasim", true},  // a letter missing
		{"muhasebe raporu.xlsx", "muhasabe", true}, // a wrong letter
		{"rapor.pdf", "rapor 2025", false},         // a word that is not there
		{"kira.pdf", "kura", false},                // short words must be right
		{"rapor 2024.pdf", "rapor 2025", false},    // a year is not a typo
		{"vesikalık.jpg", "fatura", false},
	} {
		if got := provider.NameSimilar(c.name, c.q); got != c.want {
			t.Errorf("%q like %q = %v", c.q, c.name, got)
		}
	}
}
