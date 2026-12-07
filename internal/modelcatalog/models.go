package modelcatalog

import "time"

type Model struct {
	ID           int64     `json:"id"`
	ModelID      string    `json:"model_id"`
	DisplayName  string    `json:"display_name"`
	Protocols    []string  `json:"protocols"`
	Status       string    `json:"status"`
	BindingCount int64     `json:"binding_count"`
	ActivePrice  *Price    `json:"active_price,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Bindings     []Binding `json:"bindings,omitempty"`
}

type Price struct {
	ID                                 int64      `json:"id"`
	ModelID                            string     `json:"model_id"`
	VersionNo                          int64      `json:"version_no"`
	InputPriceMicroYuanPerMillion      int64      `json:"input_price_micro_yuan_per_million"`
	OutputPriceMicroYuanPerMillion     int64      `json:"output_price_micro_yuan_per_million"`
	CacheReadPriceMicroYuanPerMillion  int64      `json:"cache_read_price_micro_yuan_per_million"`
	CacheWritePriceMicroYuanPerMillion int64      `json:"cache_write_price_micro_yuan_per_million"`
	InputCreditCoeff                   float64    `json:"input_credit_coeff"`
	CachedInputCreditCoeff             float64    `json:"cached_input_credit_coeff"`
	OutputCreditCoeff                  float64    `json:"output_credit_coeff"`
	Status                             string     `json:"status"`
	Reason                             string     `json:"reason"`
	EffectiveAt                        time.Time  `json:"effective_at"`
	CreatedAt                          time.Time  `json:"created_at"`
	PublishedAt                        *time.Time `json:"published_at,omitempty"`
}

type Channel struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Code         string    `json:"code"`
	BaseURL      string    `json:"base_url"`
	APIKeyLast4  string    `json:"api_key_last4"`
	Status       string    `json:"status"`
	Region       string    `json:"region"`
	P95LatencyMS int       `json:"p95_latency_ms"`
	ErrorRate    float64   `json:"error_rate"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Binding struct {
	ID              int64     `json:"id"`
	ModelID         int64     `json:"model_internal_id,omitempty"`
	ModelCode       string    `json:"model_id,omitempty"`
	ChannelID       int64     `json:"channel_id"`
	ChannelName     string    `json:"channel_name,omitempty"`
	UpstreamModelID string    `json:"upstream_model_id"`
	Protocols       []string  `json:"protocols"`
	RatioMicro      int64     `json:"ratio_micro"`
	Priority        int       `json:"priority"`
	Weight          int       `json:"weight"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CreateModelInput struct {
	ModelID     string
	DisplayName string
	Protocols   []string
	Status      string
	Bindings    []CreateBindingInput
}

type UpdateModelInput struct {
	DisplayName *string
	Protocols   *[]string
	Status      *string
}

type CreateChannelInput struct {
	Name    string
	Code    string
	BaseURL string
	APIKey  string
	Status  string
	Region  string
}

type UpdateChannelInput struct {
	Name    *string
	BaseURL *string
	APIKey  *string
	Status  *string
	Region  *string
}

type CreateBindingInput struct {
	ChannelID       int64
	UpstreamModelID string
	Protocols       []string
	RatioMicro      int64
	Priority        int
	Weight          int
	Status          string
}

type UpdateBindingInput struct {
	UpstreamModelID *string
	Protocols       *[]string
	RatioMicro      *int64
	Priority        *int
	Weight          *int
	Status          *string
}

type CreatePriceInput struct {
	ModelID                            string
	InputPriceMicroYuanPerMillion      int64
	OutputPriceMicroYuanPerMillion     int64
	CacheReadPriceMicroYuanPerMillion  int64
	CacheWritePriceMicroYuanPerMillion int64
	InputCreditCoeffMicro              int64
	CachedInputCreditCoeffMicro        int64
	OutputCreditCoeffMicro             int64
	Reason                             string
	CreatedBy                          int64
	EffectiveAt                        *time.Time
}

var validProtocols = map[string]bool{"openai_compatible": true, "anthropic": true}

func ValidateProtocols(values []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, value := range values {
		if !validProtocols[value] || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
