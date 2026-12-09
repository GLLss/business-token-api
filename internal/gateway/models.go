package gateway

import (
	"encoding/json"
	"time"
)

type Model struct {
	ID                 int64    `json:"id"`
	Name               string   `json:"model_id"`
	DisplayName        string   `json:"display_name,omitempty"`
	Protocols          []string `json:"protocols,omitempty"`
	UpstreamModel      string   `json:"upstream_model"`
	ContextWindow      *int     `json:"context_window,omitempty"`
	SupportsStream     bool     `json:"supports_stream"`
	SupportsTools      bool     `json:"supports_tools"`
	SupportsMultimodal bool     `json:"supports_multimodal"`
}

type RouteDecision struct {
	BindingID      int64          `json:"binding_id,omitempty"`
	RuleID         int64          `json:"rule_id,omitempty"`
	Protocol       string         `json:"protocol"`
	ChannelID      int64          `json:"channel_id"`
	ChannelName    string         `json:"channel_name"`
	BaseURL        string         `json:"base_url"`
	APIKey         string         `json:"-"`
	UpstreamModel  string         `json:"upstream_model"`
	PriceVersionID int64          `json:"price_version_id,omitempty"`
	Region         string         `json:"region"`
	Compliance     string         `json:"compliance_region"`
	Weight         int            `json:"weight"`
	Priority       int            `json:"priority"`
	Fallback       bool           `json:"fallback"`
	Snapshot       map[string]any `json:"snapshot"`
}

type OutboxEvent struct {
	ID            int64             `json:"id"`
	EventID       string            `json:"event_id"`
	Topic         string            `json:"topic"`
	EventKey      string            `json:"event_key"`
	EventType     string            `json:"event_type"`
	AggregateType string            `json:"aggregate_type"`
	AggregateID   string            `json:"aggregate_id"`
	Payload       json.RawMessage   `json:"payload"`
	Headers       map[string]string `json:"headers"`
	Status        string            `json:"status"`
	Attempts      int               `json:"attempts"`
	AvailableAt   time.Time         `json:"available_at"`
	PublishedAt   *time.Time        `json:"published_at,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
}

// EntitlementEvent is synced from the business system: balances, plan
// subscriptions and seat entitlements. There is no contract concept here.
type EntitlementEvent struct {
	EventID   string         `json:"event_id"`
	EventType string         `json:"event_type"`
	OrgID     int64          `json:"org_id"`
	Payload   map[string]any `json:"payload"`
}
