package usage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(database *sql.DB) *Store { return &Store{db: database} }

func (s *Store) Report(ctx context.Context, userID int64, scope, rangeName string) (Report, error) {
	if scope != "team" && scope != "my" {
		scope = "my"
	}
	days := 1
	switch rangeName {
	case "7d":
		days = 7
	case "30d":
		days = 30
	default:
		rangeName = "day"
	}
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	report := Report{
		Summary: Summary{Range: rangeName, Scope: scope, ResetAt: now.Truncate(24 * time.Hour).Add(24 * time.Hour), RateLimit: 60},
		Heatmap: []HeatPoint{}, Members: []MemberUsage{}, Trend: []TrendPoint{},
	}
	scopeWhere := "AND true"
	scopeArgs := []any{since, now}
	if scope == "my" {
		scopeWhere = "AND user_id = $3"
		scopeArgs = append(scopeArgs, userID)
	}
	if err := s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(total_tokens),0), COUNT(*), COUNT(DISTINCT user_id)
		FROM request_logs WHERE status='success' AND created_at BETWEEN $1 AND $2 %s`, scopeWhere),
		scopeArgs...).Scan(&report.Summary.UsedCredits, &report.Summary.Requests, &report.Summary.ActiveUsers); err != nil {
		return report, err
	}
	var totalCNY, frozenCNY int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_micro_credits),0),COALESCE(SUM(frozen_micro_credits),0)
		FROM quota_accounts
		WHERE owner_type='user' AND owner_id=$1 AND unit='cny' AND status='active'`, userID).
		Scan(&totalCNY, &frozenCNY); err != nil {
		return report, err
	}
	report.Summary.TotalCredits = totalCNY
	report.Summary.AvailableCredits = totalCNY - frozenCNY
	if report.Summary.TotalCredits > 0 {
		report.Summary.UsageRatio = math.Round(float64(report.Summary.UsedCredits)/float64(report.Summary.TotalCredits)*10000) / 10000
	}
	report.Summary.DailyAverage = report.Summary.UsedCredits / int64(days)
	if err := s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(MAX(active_users),0) FROM (
			SELECT date_trunc('day',created_at) AS day, COUNT(DISTINCT user_id) AS active_users
			FROM request_logs WHERE created_at BETWEEN $1 AND $2 %s GROUP BY 1
		) daily`, scopeWhere), scopeArgs...).Scan(&report.Summary.ActiveUserPeak); err != nil {
		return report, err
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT date_trunc('day',created_at)::date::text, COUNT(*), COALESCE(SUM(total_tokens),0), COUNT(DISTINCT user_id)
		FROM request_logs WHERE status='success' AND created_at BETWEEN $1 AND $2 %s
		GROUP BY 1 ORDER BY 1`, scopeWhere), scopeArgs...)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		point := HeatPoint{}
		if err := rows.Scan(&point.Day, &point.Requests, &point.Credits, &point.ActiveUsers); err != nil {
			return report, err
		}
		report.Heatmap = append(report.Heatmap, point)
		report.Trend = append(report.Trend, TrendPoint{Timestamp: point.Day, Requests: point.Requests, Credits: point.Credits})
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	memberWhere := ""
	memberArgs := []any{since, now}
	if scope == "my" {
		memberWhere = "AND l.user_id=$3"
		memberArgs = append(memberArgs, userID)
	}
	rows, err = s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT u.id,u.email,u.display_name,COUNT(l.id),COALESCE(SUM(l.total_tokens),0)
		FROM request_logs l JOIN users u ON u.id=l.user_id
		WHERE l.status='success' AND l.created_at BETWEEN $1 AND $2 %s
		GROUP BY u.id,u.email,u.display_name ORDER BY SUM(l.total_tokens) DESC LIMIT 20`, memberWhere), memberArgs...)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		member := MemberUsage{}
		if err := rows.Scan(&member.UserID, &member.Email, &member.DisplayName, &member.Requests, &member.Credits); err != nil {
			return report, err
		}
		report.Members = append(report.Members, member)
	}
	return report, rows.Err()
}
