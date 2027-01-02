package connections

import "testing"

// A free account took a 5 GB file on 2027-01-02, so nothing is held back below 50 GB.
func TestYandexLimits(t *testing.T) {
	l := serviceLimits["yandex"]
	if l.MaxFile != 50_000_000_000 || l.MayMaxFile != 0 {
		t.Fatalf("yandex limits = %+v", l)
	}
}
