package observability

import (
	"context"
	"database/sql"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(database *sql.DB) *Store { return &Store{db: database} }

func (s *Store) Report(ctx context.Context, rangeName string) (Report, error) {
	days := 7
	if rangeName == "30d" {
		days = 30
	} else {
		rangeName = "7d"
	}
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	report := Report{Range: rangeName, Daily: []DailyPoint{}, GeneratedAt: now, Channel: ChannelState{Name: "openai-compatible", Status: "pass"}}
	var latency, firstToken, decode sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'success'),
			COUNT(*) FILTER (WHERE status = 'error'),
			COUNT(*) FILTER (WHERE status = 'canceled'),
			COUNT(*) FILTER (WHERE status = 'partial_success'),
			COUNT(*) FILTER (WHERE status = 'billing_uncertain'),
			COUNT(*) FILTER (WHERE stream),
			COUNT(*) FILTER (WHERE upstream_disconnected),
			percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms),
			percentile_cont(0.95) WITHIN GROUP (ORDER BY first_token_latency_ms),
			avg(completion_tokens::float8 / NULLIF(latency_ms, 0) * 1000)
		FROM request_logs WHERE created_at >= $1`, since).
		Scan(&report.Requests, &report.SuccessRequests, &report.ErrorRequests, &report.CanceledRequests,
			&report.PartialRequests, &report.BillingUncertainRequests, &report.StreamRequests,
			&report.UpstreamDisconnected, &latency, &firstToken, &decode)
	if err != nil {
		return report, err
	}
	report.LatencyP95 = nullableFloat(latency)
	report.FirstTokenP95 = nullableFloat(firstToken)
	report.DecodeTokensPerSecond = nullableFloat(decode)
	if report.Requests > 0 {
		report.SuccessRate = float64(report.SuccessRequests+report.PartialRequests) / float64(report.Requests)
	}
	if report.ErrorRequests > 0 && float64(report.ErrorRequests)/float64(report.Requests) > 0.05 {
		report.Channel.Status = "warn"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT date_trunc('day',created_at)::date::text,
			COUNT(*),
			COUNT(*) FILTER (WHERE status IN ('success','partial_success')),
			percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms),
			percentile_cont(0.95) WITHIN GROUP (ORDER BY first_token_latency_ms)
		FROM request_logs WHERE created_at >= $1 GROUP BY 1 ORDER BY 1`, since)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		point := DailyPoint{}
		var dayLatency, dayFirstToken sql.NullFloat64
		if err := rows.Scan(&point.Day, &point.Requests, &point.SuccessRequests, &dayLatency, &dayFirstToken); err != nil {
			return report, err
		}
		if point.Requests > 0 {
			point.SuccessRate = float64(point.SuccessRequests) / float64(point.Requests)
		}
		point.LatencyP95 = nullableFloat(dayLatency)
		point.FirstTokenP95 = nullableFloat(dayFirstToken)
		report.Daily = append(report.Daily, point)
	}
	return report, rows.Err()
}

func nullableFloat(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	result := value.Float64
	return &result
}
