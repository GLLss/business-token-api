package gateway

import (
	"context"
	crand "crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"business-token-api/internal/identity"
	"business-token-api/internal/modelcatalog"
	"business-token-api/internal/quota"
)

type DBStore struct {
	db            *sql.DB
	redis         redis.UniversalClient
	encryptionKey string
}

func NewDBStore(db *sql.DB, redisClient redis.UniversalClient, encryptionKey string) *DBStore {
	return &DBStore{db: db, redis: redisClient, encryptionKey: encryptionKey}
}

var ErrModelUnavailable = errors.New("model unavailable")
var ErrModelProtocolUnsupported = errors.New("model protocol unsupported")
var ErrNoProtocolRoute = errors.New("model has no route for protocol")

func nullInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func defaultProtocol(protocol string) string {
	if protocol == "" {
		return "openai_compatible"
	}
	return protocol
}

func nullInt64ID(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

func nullRatio(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

func orgIDHeader(orgID *int64) string {
	if orgID == nil {
		return "personal"
	}
	return fmt.Sprint(*orgID)
}

func (s *DBStore) GetModel(ctx context.Context, name string) (Model, error) {
	m := Model{}
	var contextWindow sql.NullInt64
	var protocols string
	err := s.db.QueryRowContext(ctx, `
		SELECT id,name,display_name,array_to_string(protocols,','),COALESCE(upstream_model,name),context_window,supports_stream,supports_tools,supports_multimodal
		FROM models WHERE name=$1 AND status='active'`, name).
		Scan(&m.ID, &m.Name, &m.DisplayName, &protocols, &m.UpstreamModel, &contextWindow, &m.SupportsStream, &m.SupportsTools, &m.SupportsMultimodal)
	if err != nil {
		return Model{}, ErrModelUnavailable
	}
	if contextWindow.Valid {
		v := int(contextWindow.Int64)
		m.ContextWindow = &v
	}
	m.Protocols = strings.Split(protocols, ",")
	return m, nil
}

func (s *DBStore) AllowedModels(ctx context.Context, gateway identity.GatewayContext) ([]Model, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,display_name,array_to_string(protocols,','),COALESCE(upstream_model,name),context_window,supports_stream,supports_tools,supports_multimodal
		FROM models WHERE status='active' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Model{}
	for rows.Next() {
		m := Model{}
		var contextWindow sql.NullInt64
		var protocols string
		if err := rows.Scan(&m.ID, &m.Name, &m.DisplayName, &protocols, &m.UpstreamModel, &contextWindow, &m.SupportsStream, &m.SupportsTools, &m.SupportsMultimodal); err != nil {
			return nil, err
		}
		m.Protocols = strings.Split(protocols, ",")
		if contextWindow.Valid {
			v := int(contextWindow.Int64)
			m.ContextWindow = &v
		}
		if len(gateway.APIKey.AllowedModels) == 0 {
			result = append(result, m)
			continue
		}
		for _, allowed := range gateway.APIKey.AllowedModels {
			if allowed == m.Name {
				result = append(result, m)
				break
			}
		}
	}
	return result, rows.Err()
}

func (s *DBStore) Route(ctx context.Context, gateway identity.GatewayContext, model Model, region string, protocol string) (RouteDecision, error) {
	if !containsProtocol(model.Protocols, protocol) {
		return RouteDecision{}, ErrModelProtocolUnsupported
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id,b.channel_id,c.name,c.base_url,c.api_key,c.api_key_encoding,
		       b.upstream_model_id,array_to_string(b.protocols,','),b.ratio_micro,b.priority,b.weight,c.region,
		       p.id
		FROM model_channel_bindings b
		JOIN channels c ON c.id=b.channel_id AND c.status='active'
		LEFT JOIN model_price_versions p ON p.model=$3 AND p.status='active'
		WHERE b.model_id=$1 AND b.status='active' AND $2=ANY(b.protocols)
		ORDER BY b.priority ASC,c.name ASC`, model.ID, protocol, model.Name)
	if err != nil {
		return RouteDecision{}, err
	}
	defer rows.Close()
	type candidate struct {
		bindingID, channelID, ratio, priority, priceVersionID                               int64
		channelName, baseURL, encodedKey, encoding, upstreamModel, protocols, channelRegion string
		weight                                                                              int
	}
	candidates := []candidate{}
	for rows.Next() {
		var item candidate
		if err := rows.Scan(&item.bindingID, &item.channelID, &item.channelName, &item.baseURL, &item.encodedKey, &item.encoding,
			&item.upstreamModel, &item.protocols, &item.ratio, &item.priority, &item.weight, &item.channelRegion,
			&item.priceVersionID); err != nil {
			return RouteDecision{}, err
		}
		candidates = append(candidates, item)
	}
	if err := rows.Err(); err != nil {
		return RouteDecision{}, err
	}
	if len(candidates) == 0 {
		return RouteDecision{}, ErrNoProtocolRoute
	}
	selected := candidates[0]
	for i := 1; i < len(candidates); i++ {
		if candidates[i].priority != selected.priority {
			break
		}
		selected = weightedCandidate(selected, selected.weight, candidates[i], candidates[i].weight)
	}
	apiKey := decryptUpstreamKey(selected.encodedKey, selected.encoding, s.encryptionKey)
	decision := RouteDecision{
		BindingID: selected.bindingID, Protocol: protocol, ChannelID: selected.channelID,
		ChannelName: selected.channelName, BaseURL: selected.baseURL, APIKey: apiKey,
		UpstreamModel: selected.upstreamModel, RatioMicro: selected.ratio,
		PriceVersionID: selected.priceVersionID, Region: selected.channelRegion,
		Compliance: selected.channelRegion, Weight: selected.weight, Priority: int(selected.priority),
		Snapshot: map[string]any{
			"strategy": "protocol_binding_routing", "requested_model": model.Name, "upstream_model": selected.upstreamModel,
			"protocol": protocol, "binding_id": selected.bindingID, "channel_id": selected.channelID,
			"ratio_micro": selected.ratio, "priority": selected.priority, "weight": selected.weight,
			"price_version_id": selected.priceVersionID,
		},
	}
	return decision, nil
}

func containsProtocol(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func weightedCandidate[T any](left T, leftWeight int, right T, rightWeight int) T {
	if rightWeight <= 0 {
		return left
	}
	if leftWeight <= 0 {
		return right
	}
	total := leftWeight + rightWeight
	value, err := crand.Int(crand.Reader, big.NewInt(int64(total)))
	if err != nil || value.Int64() < int64(leftWeight) {
		return left
	}
	return right
}

func decryptUpstreamKey(encoded, encoding, encryptionKey string) string {
	if encoding == "gcm-v1" {
		return modelcatalog.DecryptAPIKey(encoded, encryptionKey)
	}
	// Channels configured before encrypted storage supported plaintext values.
	return encoded
}

func encodeSnapshots(route map[string]any, price map[string]any, ratio map[string]any) (routeRaw, priceRaw, ratioRaw []byte) {
	routeRaw, _ = json.Marshal(route)
	priceRaw, _ = json.Marshal(price)
	ratioRaw, _ = json.Marshal(ratio)
	return
}

func (s *DBStore) RecordUsage(ctx context.Context, request identity.UsageRequest) (OutboxEvent, error) {
	routeRaw, priceRaw, ratioRaw := encodeSnapshots(request.RouteSnapshot, request.PriceSnapshot, request.RatioSnapshot)
	payloadMap := map[string]any{
		"event_type": "usage.completed", "request_id": request.RequestID, "org_id": nullInt64(request.OrgID),
		"seat_id": nullInt64(request.SeatID), "user_id": request.UserID, "api_key_id": request.APIKeyID,
		"model": request.Model, "upstream_model": request.UpstreamModel, "status": request.Status,
		"input_tokens": request.InputTokens, "output_tokens": request.OutputTokens,
		"cached_tokens": request.CachedTokens, "cache_write_tokens": request.CacheWriteTokens, "tool_tokens": request.ToolTokens, "total_tokens": request.TotalTokens,
		"base_micro_credits": request.BaseMicroCredits, "final_micro_credits": request.FinalMicroCredits,
		"billing_unit": request.BillingUnit, "cost_cny_micro": request.CostCNYMicro, "cost_credits_micro": request.CostCreditsMicro,
		"price_version": request.PriceVersion, "ratio_version": request.RatioVersion, "trace_id": request.TraceID,
		"protocol": request.Protocol, "binding_id": request.BindingID, "channel_id": request.ChannelID,
		"price_version_id": request.PriceVersionID, "ratio_micro": request.RatioMicro,
		"billing_phase": "usage.completed",
	}
	payload, _ := json.Marshal(payloadMap)
	topic := "gateway.request.usage"
	eventType := "usage.completed"
	if request.Status != "success" && request.Status != "partial_success" {
		topic = "gateway.request.failed"
		eventType = "usage.failed"
	}
	event := OutboxEvent{EventID: "usage-" + request.RequestID, Topic: topic, EventKey: request.RequestID, EventType: eventType,
		AggregateType: "request", AggregateID: request.RequestID, Payload: payload,
		Headers: map[string]string{"request_id": request.RequestID, "trace_id": request.TraceID, "org_id": orgIDHeader(request.OrgID)}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OutboxEvent{}, err
	}
	defer tx.Rollback()
	var modelID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM models WHERE name=$1`, request.Model).Scan(&modelID); err != nil {
		return OutboxEvent{}, err
	}
	request.ModelID = modelID
	if request.BillingStatus == "" {
		request.BillingStatus = "pending"
		if request.Status == "error" || request.Status == "canceled" {
			request.BillingStatus = "not_applicable"
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO usage_requests(request_id,idempotency_key,trace_id,org_id,seat_id,user_id,api_key_id,project_id,
			model_id,model,upstream_model,route_snapshot,protocol,channel_id,binding_id,status,upstream_status,error_code,error,input_tokens,output_tokens,
			cache_write_tokens,cached_tokens,tool_tokens,total_tokens,base_micro_credits,final_micro_credits,billing_unit,cost_cny_micro,cost_credits_micro,price_version,ratio_version,
			price_version_id,ratio_micro,price_snapshot,ratio_snapshot,billing_status,latency_ms,stream,first_token_latency_ms,upstream_disconnected)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40)`,
		request.RequestID, request.IDempotencyKey, request.TraceID, request.OrgID, nullInt64(request.SeatID), request.UserID,
		request.APIKeyID, request.ProjectID, modelID, request.Model, request.UpstreamModel, routeRaw,
		defaultProtocol(request.Protocol), nullInt64ID(request.ChannelID), nullInt64ID(request.BindingID), request.Status,
		request.UpstreamStatus, request.ErrorCode, request.Error, request.InputTokens, request.OutputTokens,
		request.CacheWriteTokens, request.CachedTokens, request.ToolTokens, request.TotalTokens, request.BaseMicroCredits, request.FinalMicroCredits,
		request.BillingUnit, request.CostCNYMicro, request.CostCreditsMicro,
		request.PriceVersion, request.RatioVersion, nullInt64ID(request.PriceVersionID), nullRatio(request.RatioMicro), priceRaw, ratioRaw, request.BillingStatus, request.LatencyMS,
		request.Stream, request.FirstTokenLatencyMS, request.UpstreamDisconnected); err != nil {
		return OutboxEvent{}, err
	}
	// Keep the legacy console operational while services migrate to usage_requests.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO request_logs(user_id,api_key_id,org_id,seat_id,project_id,request_id,trace_id,model,upstream_model,status,
			upstream_status,prompt_tokens,completion_tokens,total_tokens,cached_tokens,tool_tokens,base_micro_credits,
			final_micro_credits,billing_unit,cost_cny_micro,cost_credits_micro,price_version,ratio_version,route_snapshot,price_snapshot,ratio_snapshot,billing_status,
			latency_ms,error,stream,first_token_latency_ms,upstream_disconnected)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32)
		ON CONFLICT DO NOTHING`,
		request.UserID, request.APIKeyID, request.OrgID, nullInt64(request.SeatID), request.ProjectID, request.RequestID,
		request.TraceID, request.Model, request.UpstreamModel, request.Status, request.UpstreamStatus,
		request.InputTokens, request.OutputTokens, request.TotalTokens, request.CachedTokens, request.ToolTokens,
		request.BaseMicroCredits, request.FinalMicroCredits, request.BillingUnit, request.CostCNYMicro, request.CostCreditsMicro,
		request.PriceVersion, request.RatioVersion, routeRaw, priceRaw, ratioRaw,
		request.BillingStatus, request.LatencyMS, sql.NullString{String: request.Error, Valid: request.Error != ""}, request.Stream,
		request.FirstTokenLatencyMS, request.UpstreamDisconnected)
	if err != nil {
		return OutboxEvent{}, err
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO outbox_events(event_id,topic,event_key,event_type,aggregate_type,aggregate_id,payload,headers)
		VALUES($1,$2,$3,$4,'request',$5,$6,$7)
		ON CONFLICT(event_id) DO NOTHING
		RETURNING id,status,available_at`, event.EventID, event.Topic, event.EventKey, event.EventType, event.AggregateID, payload,
		map[string]string{"request_id": request.RequestID, "trace_id": request.TraceID}).
		Scan(&event.ID, &event.Status, &event.AvailableAt); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return OutboxEvent{}, err
		}
		event.Status = "published"
	}
	if err := tx.Commit(); err != nil {
		return OutboxEvent{}, err
	}
	return event, nil
}

func (s *DBStore) SetUsageBilling(ctx context.Context, requestID, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE usage_requests SET billing_status=$2,settled_at=now() WHERE request_id=$1`, requestID, status)
	return err
}

func (s *DBStore) LatestOutbox(ctx context.Context, limit int) ([]OutboxEvent, error) {
	return s.PendingOutbox(ctx, limit)
}

func (s *DBStore) GetOutbox(ctx context.Context, eventID string) (*OutboxEvent, error) {
	e := &OutboxEvent{}
	var payload, headers []byte
	var published sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT id,event_id,topic,event_key,event_type,aggregate_type,aggregate_id,payload,headers,status,attempts,available_at,published_at,created_at
		FROM outbox_events WHERE event_id=$1`, eventID).
		Scan(&e.ID, &e.EventID, &e.Topic, &e.EventKey, &e.EventType, &e.AggregateType, &e.AggregateID, &payload, &headers, &e.Status, &e.Attempts, &e.AvailableAt, &published, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	e.Payload = payload
	_ = json.Unmarshal(headers, &e.Headers)
	if published.Valid {
		e.PublishedAt = &published.Time
	}
	return e, nil
}

func (s *DBStore) PendingOutbox(ctx context.Context, limit int) ([]OutboxEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,event_id,topic,event_key,event_type,aggregate_type,aggregate_id,payload,status,attempts,available_at,created_at
		FROM outbox_events WHERE status='pending' AND available_at<=now() ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []OutboxEvent{}
	for rows.Next() {
		e := OutboxEvent{}
		if err := rows.Scan(&e.ID, &e.EventID, &e.Topic, &e.EventKey, &e.EventType, &e.AggregateType, &e.AggregateID,
			&e.Payload, &e.Status, &e.Attempts, &e.AvailableAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *DBStore) MarkOutboxPublished(ctx context.Context, eventID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE outbox_events SET status='published',attempts=attempts+1,published_at=now() WHERE event_id=$1`, eventID)
	return err
}

func (s *DBStore) MarkOutboxFailed(ctx context.Context, eventID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE outbox_events SET status='failed',attempts=attempts+1 WHERE event_id=$1`, eventID)
	return err
}

func (s *DBStore) LatestReleasedConfig(ctx context.Context) (int64, []byte, error) {
	var version string
	var snapshot []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT version,snapshot FROM config_versions WHERE status='released' ORDER BY released_at DESC,id DESC LIMIT 1`).
		Scan(&version, &snapshot)
	if err != nil {
		return 0, nil, err
	}
	return hashVersion(version), snapshot, nil
}

func hashVersion(version string) int64 { return int64(fnv32(version)) }

func fnv32(value string) uint32 {
	var h uint32 = 2166136261
	for _, r := range value {
		h ^= uint32(r)
		h *= 16777619
	}
	return h
}

var _ = strings.TrimSpace
var _ = time.Now

func (s *DBStore) Freeze(ctx context.Context, reservation *quota.Reservation) error {
	ledger := quota.NewRedisLedger(s.redis, 5*time.Minute)
	if err := ledger.Freeze(ctx, reservation); err != nil {
		return err
	}
	for _, allocation := range reservation.Allocations {
		if _, err := s.db.ExecContext(ctx, `UPDATE quota_accounts SET frozen_micro_credits=frozen_micro_credits+$2,updated_at=now() WHERE id=$1`, allocation.AccountID, allocation.EstimatedMicroCredits); err != nil {
			_ = ledger.Release(ctx, *reservation)
			return err
		}
	}
	return nil
}

func (s *DBStore) Commit(ctx context.Context, reservation quota.Reservation, actual int64) error {
	if actual <= 0 {
		return s.Release(ctx, reservation)
	}
	if reservation.Allocations == nil {
		return errors.New("reservation allocations missing")
	}
	if reservation.Allocations[0].ActualMicroCredits == 0 {
		rawAllocations, err := allocateActualQuota(reservation, actual)
		if err != nil {
			return err
		}
		reservation.Allocations = rawAllocations
	}
	ledger := quota.NewRedisLedger(s.redis, 5*time.Minute)
	if err := ledger.Commit(ctx, reservation); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, allocation := range reservation.Allocations {
		if _, err := tx.ExecContext(ctx, `
			UPDATE quota_accounts SET
				remaining_micro_credits=remaining_micro_credits-$2,
				frozen_micro_credits=GREATEST(frozen_micro_credits-$3,0),updated_at=now()
			WHERE id=$1`, allocation.AccountID, allocation.ActualMicroCredits, allocation.EstimatedMicroCredits); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(reservation.Allocations)
	if err != nil {
		return err
	}
	released := reservation.EstimatedMicroCredits - actual
	idempotency := reservation.IDempotencyKey
	if idempotency == "" {
		idempotency = "commit-" + reservation.RequestID
	}
	userID := reservation.UserID
	if userID == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM api_keys WHERE id=$1`, reservation.APIKeyID).Scan(&userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO billing_transactions(idempotency_key,request_id,org_id,seat_id,api_key_id,user_id,billing_type,
			estimated_micro_credits,actual_micro_credits,released_micro_credits,quota_allocations,status,event_id,
			billing_unit,cost_cny_micro,cost_credits_micro)
		SELECT $1,$2,$3,$4,$5,$6,'consume',$7,$8,$9,$10,'committed',$11,
		       COALESCE(u.billing_unit,'credit'),COALESCE(u.cost_cny_micro,0),COALESCE(u.cost_credits_micro,0)
		FROM (SELECT billing_unit,cost_cny_micro,cost_credits_micro FROM usage_requests WHERE request_id=$2) u
		ON CONFLICT(request_id,billing_type) DO NOTHING`,
		idempotency, reservation.RequestID, nullInt64(reservation.OrgID), nullInt64(reservation.SeatID), reservation.APIKeyID, userID,
		reservation.EstimatedMicroCredits, actual, released, raw, "billing-"+reservation.RequestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE quota_frozen_records SET actual_micro_credits=$2,status='committed',released_at=now()
		WHERE request_id=$1 AND status='held'`, reservation.RequestID, actual); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE usage_requests SET billing_status='committed',settled_at=now() WHERE request_id=$1`, reservation.RequestID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *DBStore) Release(ctx context.Context, reservation quota.Reservation) error {
	ledger := quota.NewRedisLedger(s.redis, 5*time.Minute)
	if err := ledger.Release(ctx, reservation); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, allocation := range reservation.Allocations {
		if _, err := tx.ExecContext(ctx, `
			UPDATE quota_accounts SET frozen_micro_credits=GREATEST(frozen_micro_credits-$2,0),updated_at=now()
			WHERE id=$1`, allocation.AccountID, allocation.EstimatedMicroCredits); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE quota_frozen_records SET status='released',released_at=now()
		WHERE request_id=$1 AND status='held'`, reservation.RequestID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *DBStore) UsageByIdempotencyKey(ctx context.Context, key string) (*identity.UsageRequest, error) {
	if key == "" {
		return nil, sql.ErrNoRows
	}
	request := &identity.UsageRequest{}
	var seatID, orgID sql.NullInt64
	var route, price, ratio []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT request_id,COALESCE(idempotency_key,''),trace_id,org_id,seat_id,user_id,api_key_id,COALESCE(project_id,''),
		       model_id,model,upstream_model,route_snapshot,status,input_tokens,output_tokens,cached_tokens,tool_tokens,total_tokens,
		       base_micro_credits,final_micro_credits,COALESCE(price_version,''),COALESCE(ratio_version,''),price_snapshot,ratio_snapshot,billing_status
		FROM usage_requests WHERE idempotency_key=$1`, key).
		Scan(&request.RequestID, &request.IDempotencyKey, &request.TraceID, &orgID, &seatID, &request.UserID, &request.APIKeyID, &request.ProjectID,
			&request.ModelID, &request.Model, &request.UpstreamModel, &route, &request.Status, &request.InputTokens, &request.OutputTokens,
			&request.CachedTokens, &request.ToolTokens, &request.TotalTokens, &request.BaseMicroCredits, &request.FinalMicroCredits,
			&request.PriceVersion, &request.RatioVersion, &price, &ratio, &request.BillingStatus)
	if err != nil {
		return nil, err
	}
	if orgID.Valid {
		request.OrgID = &orgID.Int64
	}
	if seatID.Valid {
		request.SeatID = &seatID.Int64
	}
	_ = json.Unmarshal(route, &request.RouteSnapshot)
	_ = json.Unmarshal(price, &request.PriceSnapshot)
	_ = json.Unmarshal(ratio, &request.RatioSnapshot)
	return request, nil
}

func allocateActualQuota(reservation quota.Reservation, actual int64) ([]quota.Allocation, error) {
	left := actual
	result := make([]quota.Allocation, len(reservation.Allocations))
	copy(result, reservation.Allocations)
	for i := range result {
		if left <= 0 {
			result[i].ActualMicroCredits = 0
			continue
		}
		take := result[i].EstimatedMicroCredits
		if take > left {
			take = left
		}
		result[i].ActualMicroCredits = take
		left -= take
	}
	if left > 0 {
		return nil, errors.New("cannot allocate actual credits")
	}
	return result, nil
}

func (s *DBStore) AuthenticateGatewayKey(ctx context.Context, plaintext, remoteAddr string) (identity.GatewayContext, error) {
	return identity.NewStore(s.db).AuthenticateGatewayKey(ctx, plaintext, remoteAddr)
}

func (s *DBStore) LoadAccounts(ctx context.Context, owner quota.Owner, seatID *int64, unit string) ([]quota.Account, error) {
	accounts, err := quota.NewDBLedger(s.db).LoadAccounts(ctx, owner, seatID, unit)
	if err != nil {
		return nil, err
	}
	// Hydrate the Redis Cluster hash slot from PostgreSQL. HSETNX only seeds keys
	// that are missing, while negative corruption is repaired to the DB value.
	for _, account := range accounts {
		key := quota.AccountKey(account.OwnerType, account.OwnerID, account.ID)
		pipe := s.redis.Pipeline()
		pipe.HSetNX(ctx, key, "remaining", account.RemainingMicroCredits)
		pipe.HSetNX(ctx, key, "frozen", account.FrozenMicroCredits)
		if _, err := pipe.Exec(ctx); err != nil {
			return nil, err
		}
		values, err := s.redis.HMGet(ctx, key, "remaining", "frozen").Result()
		if err != nil {
			return nil, err
		}
		repair := map[string]any{}
		if value, ok := values[0].(string); ok {
			if parsed, parseErr := strconv.ParseInt(value, 10, 64); parseErr != nil || parsed < 0 {
				repair["remaining"] = account.RemainingMicroCredits
			}
		}
		if value, ok := values[1].(string); ok {
			if parsed, parseErr := strconv.ParseInt(value, 10, 64); parseErr != nil || parsed < 0 {
				repair["frozen"] = account.FrozenMicroCredits
			}
		}
		if len(repair) > 0 {
			if err := s.redis.HMSet(ctx, key, repair).Err(); err != nil {
				return nil, err
			}
		}
	}
	return accounts, nil
}

func (s *DBStore) Reserve(ctx context.Context, requestID, idempotencyKey string, owner quota.Owner, seatID *int64, apiKeyID, estimated int64, accounts []quota.Account) (*quota.Reservation, error) {
	return quota.NewDBLedger(s.db).Reserve(ctx, requestID, idempotencyKey, owner, seatID, apiKeyID, estimated, accounts)
}

type UsageReport struct {
	From              string `json:"from"`
	To                string `json:"to"`
	Requests          int64  `json:"requests"`
	SuccessRequests   int64  `json:"success_requests"`
	InputTokens       int64  `json:"input_tokens"`
	OutputTokens      int64  `json:"output_tokens"`
	CachedTokens      int64  `json:"cached_tokens"`
	ToolTokens        int64  `json:"tool_tokens"`
	BaseMicroCredits  int64  `json:"base_micro_credits"`
	FinalMicroCredits int64  `json:"final_micro_credits"`
}

type ReconciliationRun struct {
	ID              int64     `json:"id"`
	PeriodStart     time.Time `json:"period_start"`
	PeriodEnd       time.Time `json:"period_end"`
	Status          string    `json:"status"`
	TotalRecords    int       `json:"total_records"`
	DifferenceCount int       `json:"difference_count"`
	RunAt           time.Time `json:"run_at"`
}

type ReconciliationDifference struct {
	ID             int64      `json:"id"`
	RunID          int64      `json:"run_id"`
	UserID         int64      `json:"user_id"`
	RequestID      string     `json:"request_id"`
	DifferenceType string     `json:"difference_type"`
	Amount         int64      `json:"amount"`
	Status         string     `json:"status"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (s *DBStore) UsageReport(ctx context.Context, from, until time.Time) (UsageReport, error) {
	report := UsageReport{From: from.Format(time.RFC3339), To: until.Format(time.RFC3339)}
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),COUNT(*) FILTER (WHERE status IN ('success','partial_success')),
		       COALESCE(SUM(input_tokens),0),COALESCE(SUM(output_tokens),0),
		       COALESCE(SUM(cached_tokens),0),COALESCE(SUM(tool_tokens),0),
		       COALESCE(SUM(base_micro_credits),0),COALESCE(SUM(final_micro_credits),0)
		FROM usage_requests WHERE created_at>=$1 AND created_at<$2`, from, until).
		Scan(&report.Requests, &report.SuccessRequests, &report.InputTokens, &report.OutputTokens,
			&report.CachedTokens, &report.ToolTokens, &report.BaseMicroCredits, &report.FinalMicroCredits)
	return report, err
}

func (s *DBStore) ReconciliationRuns(ctx context.Context) ([]ReconciliationRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,period_start,period_end,status,total_records,difference_count,run_at
		FROM reconciliation_runs ORDER BY run_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ReconciliationRun{}
	for rows.Next() {
		item := ReconciliationRun{}
		if err := rows.Scan(&item.ID, &item.PeriodStart, &item.PeriodEnd, &item.Status, &item.TotalRecords, &item.DifferenceCount, &item.RunAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *DBStore) ReconciliationDifferences(ctx context.Context, runID int64) ([]ReconciliationDifference, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,run_id,user_id,COALESCE(request_id,''),difference_type,amount,status,resolved_at,created_at
		FROM reconciliation_differences WHERE run_id=$1 ORDER BY created_at DESC,id DESC LIMIT 200`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ReconciliationDifference{}
	for rows.Next() {
		item := ReconciliationDifference{}
		var resolved sql.NullTime
		if err := rows.Scan(&item.ID, &item.RunID, &item.UserID, &item.RequestID, &item.DifferenceType, &item.Amount, &item.Status, &resolved, &item.CreatedAt); err != nil {
			return nil, err
		}
		if resolved.Valid {
			item.ResolvedAt = &resolved.Time
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *DBStore) ApplyContractEvent(ctx context.Context, event ContractEvent) error {
	return applyContractEventDB(ctx, s, event)
}

func (s *DBStore) ExpireReservations(ctx context.Context, limit int) (int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT request_id,idempotency_key,owner_type,owner_id,org_id,seat_id,COALESCE(api_key_id,0),allocations
		FROM quota_frozen_records WHERE status='held' AND expires_at<now() ORDER BY expires_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type expired struct {
		reservation quota.Reservation
		allocations []quota.Allocation
	}
	items := []expired{}
	for rows.Next() {
		var item expired
		item.reservation = quota.Reservation{}
		var seatID, orgID sql.NullInt64
		var raw []byte
		if err := rows.Scan(&item.reservation.RequestID, &item.reservation.IDempotencyKey, &item.reservation.OwnerType, &item.reservation.OwnerID, &orgID, &seatID, &item.reservation.APIKeyID, &raw); err != nil {
			return 0, err
		}
		if orgID.Valid {
			item.reservation.OrgID = &orgID.Int64
		}
		if seatID.Valid {
			item.reservation.SeatID = &seatID.Int64
		}
		if err := json.Unmarshal(raw, &item.allocations); err != nil {
			return 0, err
		}
		item.reservation.Allocations = item.allocations
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	ledger := quota.NewRedisLedger(s.redis, 5*time.Minute)
	var released int64
	for _, item := range items {
		if err := ledger.Release(ctx, item.reservation); err == nil {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return released, err
			}
			for _, allocation := range item.allocations {
				if _, err := tx.ExecContext(ctx, `UPDATE quota_accounts SET frozen_micro_credits=GREATEST(frozen_micro_credits-$2,0),updated_at=now() WHERE id=$1`, allocation.AccountID, allocation.EstimatedMicroCredits); err != nil {
					_ = tx.Rollback()
					return released, err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE quota_frozen_records SET status='expired',released_at=now() WHERE request_id=$1`, item.reservation.RequestID); err != nil {
				_ = tx.Rollback()
				return released, err
			}
			if err := tx.Commit(); err != nil {
				return released, err
			}
			released++
		}
	}
	return released, nil
}
