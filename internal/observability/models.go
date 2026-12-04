package observability

import "time"

type Report struct {
	Range                    string       `json:"range"`
	Requests                 int          `json:"requests"`
	SuccessRequests          int          `json:"success_requests"`
	ErrorRequests            int          `json:"error_requests"`
	CanceledRequests         int          `json:"canceled_requests"`
	PartialRequests          int          `json:"partial_requests"`
	BillingUncertainRequests int          `json:"billing_uncertain_requests"`
	StreamRequests           int          `json:"stream_requests"`
	UpstreamDisconnected     int          `json:"upstream_disconnected"`
	SuccessRate              float64      `json:"success_rate"`
	LatencyP95               *float64     `json:"latency_p95"`
	FirstTokenP95            *float64     `json:"first_token_p95"`
	DecodeTokensPerSecond    *float64     `json:"decode_tokens_per_second"`
	Channel                  ChannelState `json:"channel"`
	Daily                    []DailyPoint `json:"daily"`
	GeneratedAt              time.Time    `json:"generated_at"`
}

type ChannelState struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type DailyPoint struct {
	Day             string   `json:"day"`
	Requests        int      `json:"requests"`
	SuccessRequests int      `json:"success_requests"`
	SuccessRate     float64  `json:"success_rate"`
	LatencyP95      *float64 `json:"latency_p95"`
	FirstTokenP95   *float64 `json:"first_token_p95"`
}
