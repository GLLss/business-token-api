package pricing

const MicroCredit = int64(1_000_000)

type TokenUsage struct {
	InputTokens      int64
	OutputTokens     int64
	CachedTokens     int64
	CacheWriteTokens int64
	ToolTokens       int64
}

type Price struct {
	Version                   string `json:"version"`
	Model                     string `json:"model"`
	ID                        int64  `json:"id,omitempty"`
	InputMicroPerMillion      int64  `json:"input_micro_credits_per_million"`
	OutputMicroPerMillion     int64  `json:"output_micro_credits_per_million"`
	CacheReadMicroPerMillion  int64  `json:"cache_read_micro_credits_per_million"`
	CacheWriteMicroPerMillion int64  `json:"cache_write_micro_credits_per_million"`
	ToolMicroPerMillion       int64  `json:"tool_micro_credits_per_million"`
}

type Ratio struct {
	Version    string `json:"version"`
	Scope      string `json:"scope"`
	Selector   string `json:"selector"`
	RatioMicro int64  `json:"ratio_micro"`
}

func ceilDiv(n, d int64) int64 {
	if d <= 0 {
		return 0
	}
	if n <= 0 {
		return 0
	}
	return (n + d - 1) / d
}

func Calculate(usage TokenUsage, price Price, ratios []Ratio) (base, final int64) {
	base = ceilDiv(price.InputMicroPerMillion*usage.InputTokens, MicroCredit) +
		ceilDiv(price.OutputMicroPerMillion*usage.OutputTokens, MicroCredit) +
		ceilDiv(price.CacheReadMicroPerMillion*usage.CachedTokens, MicroCredit) +
		ceilDiv(price.CacheWriteMicroPerMillion*usage.CacheWriteTokens, MicroCredit) +
		ceilDiv(price.ToolMicroPerMillion*usage.ToolTokens, MicroCredit)
	final = base
	for _, ratio := range ratios {
		if ratio.RatioMicro <= 0 {
			continue
		}
		final = ceilDiv(final*ratio.RatioMicro, MicroCredit)
	}
	if final < 0 {
		final = 0
	}
	return base, final
}

func Version(price Price, ratios []Ratio) string {
	version := price.Version
	for _, ratio := range ratios {
		version += ":" + ratio.Version
	}
	return version
}

func Snapshot(price Price, ratios []Ratio) map[string]any {
	result := map[string]any{"price": price, "base_formula": "sum(token * price_per_million / 1000000), ceil"}
	for _, ratio := range ratios {
		result[ratio.Scope+":"+ratio.Selector] = ratio.RatioMicro
	}
	return result
}

func RatioVersion(ratios []Ratio) string {
	result := "v1"
	for _, ratio := range ratios {
		result += ":" + ratio.Version
	}
	return result
}
