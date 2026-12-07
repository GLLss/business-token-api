package pricing

import "testing"

func TestMicroCreditsFromCNYRoundTrip(t *testing.T) {
	micro := MicroCreditsFromCNY(21)
	if micro != 2_100_000_000_000 {
		t.Fatalf("21 CNY = %d micro credits, want 2.1e12", micro)
	}
	if got := CNYFromMicroCredits(micro); got != 21 {
		t.Fatalf("round trip = %v, want 21", got)
	}
}

func TestCNYPerMillionTokensMatchesSeededModelPrice(t *testing.T) {
	// claude-3-5-sonnet seed: 2100 credits per 1k tokens -> 2.1e12 micro credits per million tokens.
	if got := CNYPerMillionTokens(2_100_000_000_000); got != 21 {
		t.Fatalf("CNY per million tokens = %v, want 21", got)
	}
}

func TestCNYFromMicroParsesSubscriptionPrice(t *testing.T) {
	if got := CNYFromMicro(199_000_000); got != 199 {
		t.Fatalf("subscription price = %v, want 199", got)
	}
}
