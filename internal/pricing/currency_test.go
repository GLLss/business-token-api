package pricing

import "testing"

func TestMicroYuanRoundTrip(t *testing.T) {
	if got := MicroYuanFromCNY(5.0); got != 5_000_000 {
		t.Fatalf("5 CNY = %d micro yuan", got)
	}
	if got := CNYFromMicroYuan(300_000); got != 0.3 {
		t.Fatalf("cache price = %v", got)
	}
}

func TestCoeffMicroRoundTrip(t *testing.T) {
	if got := CoeffMicroFromFloat(4.6); got != 4_600_000 {
		t.Fatalf("coeff 4.6 = %d", got)
	}
	if got := CoeffFromMicro(1_150_000); got != 1.15 {
		t.Fatalf("coeff from micro = %v", got)
	}
}
