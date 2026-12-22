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
