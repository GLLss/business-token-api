package pricing

import "testing"

// GLM-5.4 seed coefficients: input 4.6, cached 1.1, output 16 (credits per 10k tokens).
func glm54Price() Price {
	return Price{InputCoeffMicro: 4_600_000, CachedInputCoeffMicro: 1_100_000, OutputCoeffMicro: 16_000_000}
}

func TestCalculateCreditsMatchesProductFormula(t *testing.T) {
	// 10k input + 10k output on GLM-5.4: (10000x4.6 + 10000x16)/10000 = 20.6 credits.
	base, final := CalculateCredits(TokenUsage{InputTokens: 10_000, OutputTokens: 10_000}, nil, glm54Price(), nil, nil)
	if base != 20_600_000 {
		t.Fatalf("base credits micro = %d, want 20600000", base)
	}
	if final != base {
		t.Fatalf("no ratios must keep final=%d", final)
	}
}

func TestCalculateCreditsCountsCachedAndToolTokens(t *testing.T) {
	// 10k cached (1.1) + 5k cache write (input coeff 4.6) + 2k tool tokens (output coeff 16).
	base, _ := CalculateCredits(TokenUsage{CachedTokens: 10_000, CacheWriteTokens: 5_000, ToolTokens: 2_000}, nil, glm54Price(), nil, nil)
	want := ceilDiv(1_100_000*10_000, 10_000) + ceilDiv(4_600_000*5_000, 10_000) + ceilDiv(16_000_000*2_000, 10_000)
	if base != want {
		t.Fatalf("base=%d want=%d", base, want)
	}
	if want != 1_100_000+2_300_000+3_200_000 {
		t.Fatalf("unexpected manual math: %d", want)
	}
}

func TestCalculateCreditsIncludesMCPToolCalls(t *testing.T) {
	tools := []ToolCallUsage{{Name: "web_search", Calls: 3}}
	coeffs := map[string]ToolCoeff{"web_search": {Name: "web_search", OutputCreditCoeffMicro: 1_200_000}}
	base, _ := CalculateCredits(TokenUsage{}, tools, glm54Price(), coeffs, nil)
	if base != 3_600_000 {
		t.Fatalf("mcp credits = %d, want 3.6 credits", base)
	}
}

func TestCalculateCNYUsesMicroYuanPrices(t *testing.T) {
	// MiniMax-M4: input 5.00, output 20.00, cache read 0.30 CNY per million tokens.
	price := Price{InputPriceMicroYuanPerMillion: 5_000_000, OutputPriceMicroYuanPerMillion: 20_000_000,
		CacheReadPriceMicroYuanPerMillion: 300_000}
	base, final := CalculateCNY(TokenUsage{InputTokens: 1_000_000, OutputTokens: 1_000_000, CachedTokens: 1_000_000}, nil, price, nil, nil)
	if base != 5_000_000+20_000_000+300_000 {
		t.Fatalf("cny base = %d micro yuan", base)
	}
	if final != base {
		t.Fatalf("final = %d", final)
	}
}

func TestCalculateCNYBillsMCPCallsInYuan(t *testing.T) {
	price := Price{InputPriceMicroYuanPerMillion: 5_000_000}
	tools := []ToolCallUsage{{Name: "web_search", Calls: 2}}
	coeffs := map[string]ToolCoeff{"web_search": {PriceMicroYuanPerCall: 30_000}}
	base, _ := CalculateCNY(TokenUsage{}, tools, price, coeffs, nil)
	if base != 60_000 {
		t.Fatalf("mcp cny = %d micro yuan, want 0.06 CNY", base)
	}
}

func TestCalculateAppliesRatiosWithCeiling(t *testing.T) {
	price := Price{InputPriceMicroYuanPerMillion: 1_500_000, OutputPriceMicroYuanPerMillion: 3_000_000}
	base, final := CalculateCNY(TokenUsage{InputTokens: 1_234, OutputTokens: 567}, nil, price, nil, []Ratio{{RatioMicro: 900_000}})
	if base != 3_552 {
		t.Fatalf("base=%d", base)
	}
	if final != 3_197 {
		t.Fatalf("final=%d", final)
	}
}

func TestCalculateZeroUsageIsFree(t *testing.T) {
	baseCNY, finalCNY := CalculateCNY(TokenUsage{}, nil, Price{InputPriceMicroYuanPerMillion: 500_000}, nil, nil)
	baseCR, finalCR := CalculateCredits(TokenUsage{}, nil, glm54Price(), nil, nil)
	if baseCNY != 0 || finalCNY != 0 || baseCR != 0 || finalCR != 0 {
		t.Fatalf("zero usage must be free")
	}
}

func TestUnknownToolCostsNothing(t *testing.T) {
	tools := []ToolCallUsage{{Name: "unknown_tool", Calls: 5}}
	baseCNY, _ := CalculateCNY(TokenUsage{}, tools, Price{}, map[string]ToolCoeff{}, nil)
	baseCR, _ := CalculateCredits(TokenUsage{}, tools, glm54Price(), map[string]ToolCoeff{}, nil)
	if baseCNY != 0 || baseCR != 0 {
		t.Fatalf("unknown tools must be free, got %d/%d", baseCNY, baseCR)
	}
}
