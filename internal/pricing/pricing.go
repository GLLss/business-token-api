package pricing

import (
	"encoding/json"
	"sort"
	"strings"
)

const MicroUnit = int64(1_000_000)

// creditsFormulaDivisor: credits = sum(tokens x coeff) / 10000 (see product spec).
const creditsFormulaDivisor = int64(10_000)

type TokenUsage struct {
	InputTokens      int64
	OutputTokens     int64
	CachedTokens     int64
	CacheWriteTokens int64
	ToolTokens       int64
}

// ToolCallUsage reports MCP tool invocations attached to a request.
type ToolCallUsage struct {
	Name  string `json:"name"`
	Calls int64  `json:"calls"`
}

// ToolCallList accepts either [{"name":"web_search","calls":2}] or {"web_search":2}
// in upstream usage payloads.
type ToolCallList []ToolCallUsage

func (t *ToolCallList) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*t = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []ToolCallUsage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		*t = items
		return nil
	}
	var counts map[string]int64
	if err := json.Unmarshal(data, &counts); err != nil {
		return err
	}
	list := make([]ToolCallUsage, 0, len(counts))
	for name, calls := range counts {
		list = append(list, ToolCallUsage{Name: name, Calls: calls})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	*t = list
	return nil
}

// Price carries both billing tracks for one model version:
//   - CNY track (API mode): micro-yuan per million tokens.
//   - Credits track (Coding Plan / Token Plan): coefficient micro units per 10k tokens.
type Price struct {
	Version string `json:"version"`
	Model   string `json:"model"`
	ID      int64  `json:"id,omitempty"`
	// CNY track (micro-yuan / million tokens).
	InputPriceMicroYuanPerMillion      int64 `json:"input_price_micro_yuan_per_million"`
	OutputPriceMicroYuanPerMillion     int64 `json:"output_price_micro_yuan_per_million"`
	CacheReadPriceMicroYuanPerMillion  int64 `json:"cache_read_price_micro_yuan_per_million"`
	CacheWritePriceMicroYuanPerMillion int64 `json:"cache_write_price_micro_yuan_per_million"`
	// Credits track (coeff x 1e6, per 10k tokens).
	InputCoeffMicro       int64 `json:"input_credit_coeff_micro"`
	CachedInputCoeffMicro int64 `json:"cached_input_credit_coeff_micro"`
	OutputCoeffMicro      int64 `json:"output_credit_coeff_micro"`
}

// ToolCoeff is the per-call billing config of an MCP tool.
type ToolCoeff struct {
	Name                   string
	PriceMicroYuanPerCall  int64
	OutputCreditCoeffMicro int64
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

func applyRatios(value int64, ratios []Ratio) int64 {
	final := value
	for _, ratio := range ratios {
		if ratio.RatioMicro <= 0 {
			continue
		}
		final = ceilDiv(final*ratio.RatioMicro, MicroUnit)
	}
	if final < 0 {
		final = 0
	}
	return final
}

// CalculateCNY prices one request in micro-yuan for the API pay-as-you-go track.
// Tool tokens bill at the output rate; MCP tool calls add their per-call CNY price.
func CalculateCNY(usage TokenUsage, tools []ToolCallUsage, price Price, toolCoeffs map[string]ToolCoeff, ratios []Ratio) (base, final int64) {
	outputTokens := usage.OutputTokens + usage.ToolTokens
	base = ceilDiv(price.InputPriceMicroYuanPerMillion*usage.InputTokens, MicroUnit) +
		ceilDiv(price.OutputPriceMicroYuanPerMillion*outputTokens, MicroUnit) +
		ceilDiv(price.CacheReadPriceMicroYuanPerMillion*usage.CachedTokens, MicroUnit) +
		ceilDiv(price.CacheWritePriceMicroYuanPerMillion*usage.CacheWriteTokens, MicroUnit)
	for _, tool := range tools {
		coeff, ok := toolCoeffs[tool.Name]
		if !ok {
			continue
		}
		base += coeff.PriceMicroYuanPerCall * tool.Calls
	}
	final = applyRatios(base, ratios)
	return base, final
}

// CalculateCredits prices one request in micro-credits for Coding Plan / Token Plan:
// credits = (input x inputCoeff + cached x cachedCoeff + output x outputCoeff) / 10000,
// plus MCP tool calls x per-call coefficient. Cache write tokens follow the input coefficient.
func CalculateCredits(usage TokenUsage, tools []ToolCallUsage, price Price, toolCoeffs map[string]ToolCoeff, ratios []Ratio) (base, final int64) {
	outputTokens := usage.OutputTokens + usage.ToolTokens
	base = ceilDiv(price.InputCoeffMicro*usage.InputTokens, creditsFormulaDivisor) +
		ceilDiv(price.OutputCoeffMicro*outputTokens, creditsFormulaDivisor) +
		ceilDiv(price.CachedInputCoeffMicro*usage.CachedTokens, creditsFormulaDivisor) +
		ceilDiv(price.InputCoeffMicro*usage.CacheWriteTokens, creditsFormulaDivisor)
	for _, tool := range tools {
		coeff, ok := toolCoeffs[tool.Name]
		if !ok {
			continue
		}
		base += coeff.OutputCreditCoeffMicro * tool.Calls
	}
	final = applyRatios(base, ratios)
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
	result := map[string]any{
		"price":          price,
		"cny_formula":    "sum(token * price_micro_yuan_per_million / 1000000), ceil",
		"credit_formula": "sum(token * coeff_micro / 10000), ceil",
	}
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
