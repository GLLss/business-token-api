package pricing

import "testing"

func TestCalculateAppliesRatiosWithCeiling(t *testing.T) {
	price := Price{InputMicroPerMillion: 1_500_000, OutputMicroPerMillion: 3_000_000}
	base, final := Calculate(TokenUsage{InputTokens: 1_234, OutputTokens: 567}, price, []Ratio{{RatioMicro: 900_000}})
	if base != 3_552 {
		t.Fatalf("base=%d", base)
	}
	if final != 3_197 {
		t.Fatalf("final=%d", final)
	}
}

func TestCalculateCeilsFractionalResult(t *testing.T) {
	_, final := Calculate(TokenUsage{InputTokens: 1}, Price{InputMicroPerMillion: 1}, []Ratio{{RatioMicro: 900_000}})
	if final != 1 {
		t.Fatalf("final=%d", final)
	}
}

func TestCalculateZeroUsageIsFree(t *testing.T) {
	base, final := Calculate(TokenUsage{}, Price{InputMicroPerMillion: 500_000}, []Ratio{{RatioMicro: 900_000}})
	if base != 0 || final != 0 {
		t.Fatalf("unexpected zero usage price: %d/%d", base, final)
	}
}

func TestCalculateChargesCacheWriteAndChannelRatio(t *testing.T) {
	price := Price{InputMicroPerMillion: 1_000_000, OutputMicroPerMillion: 1_000_000,
		CacheReadMicroPerMillion: 100_000, CacheWriteMicroPerMillion: 125_000}
	base, final := Calculate(TokenUsage{InputTokens: 1_000_000, OutputTokens: 1_000_000,
		CachedTokens: 1_000_000, CacheWriteTokens: 1_000_000}, price,
		[]Ratio{{Scope: "channel_binding", Selector: "7", RatioMicro: 1_200_000}})
	if base != 2_225_000 {
		t.Fatalf("base=%d", base)
	}
	if final != 2_670_000 {
		t.Fatalf("final=%d", final)
	}
}
