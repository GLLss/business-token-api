package governance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"business-token-api/internal/pricing"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) ModelPrices(ctx context.Context) ([]ModelPrice, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.name,
		       p.input_price_micro_yuan_per_million,p.output_price_micro_yuan_per_million,
		       p.cache_read_price_micro_yuan_per_million,
		       p.input_credit_coeff_micro,p.cached_input_credit_coeff_micro,p.output_credit_coeff_micro,
		       m.status,COALESCE(p.published_at,p.created_at)
		FROM models m
		JOIN model_price_versions p ON p.model=m.name AND p.status='active'
		ORDER BY m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ModelPrice{}
	for rows.Next() {
		item := ModelPrice{}
		var inputCoeff, cachedCoeff, outputCoeff int64
		if err := rows.Scan(&item.Model,
			&item.InputPriceMicroYuanPerMillion, &item.OutputPriceMicroYuanPerMillion,
			&item.CacheReadPriceMicroYuanPerMillion,
			&inputCoeff, &cachedCoeff, &outputCoeff,
			&item.Status, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.InputCoeff = pricing.CoeffFromMicro(inputCoeff)
		item.CachedInputCoeff = pricing.CoeffFromMicro(cachedCoeff)
		item.OutputCoeff = pricing.CoeffFromMicro(outputCoeff)
		item.InputCNYPerMillion = pricing.CNYFromMicroYuan(item.InputPriceMicroYuanPerMillion)
		item.OutputCNYPerMillion = pricing.CNYFromMicroYuan(item.OutputPriceMicroYuanPerMillion)
		item.CacheReadCNYPerMillion = pricing.CNYFromMicroYuan(item.CacheReadPriceMicroYuanPerMillion)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) FinanceCenter(ctx context.Context, userID int64, from, until time.Time) (FinanceCenter, error) {
	result := FinanceCenter{Bills: []Bill{}, Orders: []Order{}, Recharges: []Recharge{}}
	balance := FinanceBalance{}
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_micro_credits),0),COALESCE(SUM(remaining_micro_credits),0),COALESCE(SUM(frozen_micro_credits),0)
		FROM quota_accounts
		WHERE owner_type='user' AND owner_id=$1 AND unit='cny' AND status='active'`, userID).
		Scan(&balance.TotalMicroYuan, &balance.AvailableMicroYuan, &balance.FrozenMicroYuan)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	result.Balance = balance
	rows, err := s.db.QueryContext(ctx, `
		SELECT date_trunc('month',created_at),COALESCE(SUM(cost_cny_micro),0),COUNT(*)
		FROM billing_transactions
		WHERE user_id=$1 AND billing_type='consume' AND status='committed' AND created_at>=$2 AND created_at<$3
		GROUP BY 1 ORDER BY 1 DESC`, userID, from, until)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		bill := Bill{}
		var period time.Time
		if err := rows.Scan(&period, &bill.CostCNYMicro, &bill.Requests); err != nil {
			return result, err
		}
		bill.PeriodStart = period.Format("2006-01-02T15:04:05Z07:00")
		bill.PeriodEnd = period.AddDate(0, 1, 0).Format("2006-01-02T15:04:05Z07:00")
		result.Bills = append(result.Bills, bill)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT order_no,amount,status,external_id,paid_at,created_at
		FROM billing_orders WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, userID)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		order := Order{}
		if err := rows.Scan(&order.OrderNo, &order.Amount, &order.Status, &order.ExternalID, &order.PaidAt, &order.CreatedAt); err != nil {
			return result, err
		}
		result.Orders = append(result.Orders, order)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT order_no,amount,status,sync_status,external_id,synced_at,created_at
		FROM recharges WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, userID)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		item := Recharge{}
		if err := rows.Scan(&item.OrderNo, &item.Amount, &item.Status, &item.SyncStatus, &item.ExternalID, &item.SyncedAt, &item.CreatedAt); err != nil {
			return result, err
		}
		result.Recharges = append(result.Recharges, item)
	}
	return result, rows.Err()
}

func (s *Store) Analysis(ctx context.Context, userID int64, filter AnalysisFilter) (AnalysisReport, error) {
	report := AnalysisReport{Dimension: filter.Dimension, Items: []AnalysisItem{}}
	from, until := normalizeRange(filter.From, filter.Until)
	report.From = from.Format(time.RFC3339)
	report.Until = until.Format(time.RFC3339)
	dimension := "model"
	switch filter.Dimension {
	case "api_key":
		dimension = "api_key_id"
	case "seat":
		dimension = "user_id"
	case "model":
	default:
		return report, errors.New("invalid analysis dimension")
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(CAST(l.%s AS TEXT),''),COUNT(*),COUNT(*) FILTER (WHERE l.status='error'),
			COALESCE(SUM(l.total_tokens),0),COALESCE(SUM(u.total_tokens),0),COALESCE(AVG(l.latency_ms),0),
			COUNT(*) FILTER (WHERE l.error LIKE '%%rate limit%%')
		FROM request_logs l LEFT JOIN usage_requests u ON u.request_id=l.request_id
		WHERE l.user_id=$1 AND l.created_at>=$2 AND l.created_at<$3
		GROUP BY 1 ORDER BY 4 DESC`, dimension), userID, from, until)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		item := AnalysisItem{}
		if err := rows.Scan(&item.DimensionKey, &item.Requests, &item.ErrorRequests, &item.TotalTokens, &item.Credits, &item.AverageLatencyMS, &item.RateLimitHits); err != nil {
			return report, err
		}
		if item.Requests > 0 {
			item.ErrorRate = float64(item.ErrorRequests) / float64(item.Requests)
		}
		report.Items = append(report.Items, item)
	}
	return report, rows.Err()
}

func (s *Store) ListAlertRules(ctx context.Context, userID int64) ([]AlertRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,metric,operator,threshold,duration_minutes,enabled,created_at
		FROM alert_rules WHERE user_id=$1 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AlertRule{}
	for rows.Next() {
		item := AlertRule{}
		if err := rows.Scan(&item.ID, &item.Name, &item.Metric, &item.Operator, &item.Threshold, &item.DurationMinutes, &item.Enabled, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateAlertRule(ctx context.Context, userID int64, rule AlertRule) (AlertRule, error) {
	if rule.Name == "" || !validMetric(rule.Metric) || !validOperator(rule.Operator) || rule.DurationMinutes <= 0 || rule.Threshold < 0 {
		return rule, errors.New("invalid alert rule")
	}
	if err := s.db.QueryRowContext(ctx, `
		INSERT INTO alert_rules(user_id,name,metric,operator,threshold,duration_minutes,enabled)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id,created_at`, userID, rule.Name, rule.Metric, rule.Operator, rule.Threshold, rule.DurationMinutes, rule.Enabled).
		Scan(&rule.ID, &rule.CreatedAt); err != nil {
		return rule, err
	}
	return rule, nil
}

func (s *Store) UpdateAlertRule(ctx context.Context, userID, ruleID int64, enabled bool) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE alert_rules SET enabled=$3,updated_at=now() WHERE id=$1 AND user_id=$2`, ruleID, userID, enabled)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ListAlertEvents(ctx context.Context, userID int64) ([]AlertEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id,e.rule_id,r.name,e.metric,e.value,e.status,e.triggered_at
		FROM alert_events e JOIN alert_rules r ON r.id=e.rule_id
		WHERE e.user_id=$1 ORDER BY e.triggered_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AlertEvent{}
	for rows.Next() {
		item := AlertEvent{}
		if err := rows.Scan(&item.ID, &item.RuleID, &item.Name, &item.Metric, &item.Value, &item.Status, &item.TriggeredAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) EvaluateAlerts(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id,r.user_id,r.name,r.metric,r.operator,r.threshold,r.duration_minutes
		FROM alert_rules r WHERE r.enabled=true AND NOT EXISTS (
			SELECT 1 FROM alert_events e WHERE e.rule_id=r.id AND e.triggered_at>now()-make_interval(mins=>r.duration_minutes)
		)`)
	if err != nil {
		return 0, err
	}
	type pendingRule struct {
		id, userID             int64
		name, metric, operator string
		threshold              float64
		duration               int
	}
	rules := []pendingRule{}
	for rows.Next() {
		rule := pendingRule{}
		if err := rows.Scan(&rule.id, &rule.userID, &rule.name, &rule.metric, &rule.operator, &rule.threshold, &rule.duration); err != nil {
			rows.Close()
			return 0, err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()
	count := 0
	for _, rule := range rules {
		value, err := s.metricValue(ctx, rule.userID, rule.metric, rule.duration)
		if err != nil || !compare(value, rule.operator, rule.threshold) {
			continue
		}
		_, err = s.db.ExecContext(ctx, `
			WITH event AS (
				INSERT INTO alert_events(rule_id,user_id,metric,value) VALUES ($1,$2,$3,$4) RETURNING id
			) INSERT INTO notifications(user_id,title,body)
			SELECT $2,$5,$6 FROM event`, rule.id, rule.userID, rule.metric, value, "告警触发："+rule.name,
			fmt.Sprintf("%s 当前值 %.2f，阈值 %.2f", metricName(rule.metric), value, rule.threshold))
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Store) metricValue(ctx context.Context, userID int64, metric string, minutes int) (float64, error) {
	switch metric {
	case "credit_usage":
		var value float64
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(total_tokens),0) FROM usage_requests WHERE user_id=$1 AND status IN ('success','partial_success') AND created_at>=now()-make_interval(mins=>$2)`, userID, minutes).Scan(&value)
		return value, err
	case "error_rate", "latency":
		query := `SELECT COALESCE(COUNT(*) FILTER (WHERE status='error')::numeric/COUNT(*),0)`
		if metric == "latency" {
			query = `SELECT COALESCE(AVG(latency_ms),0)`
		}
		var value float64
		err := s.db.QueryRowContext(ctx, query+` FROM request_logs WHERE user_id=$1 AND created_at>=now()-make_interval(mins=>$2)`, userID, minutes).Scan(&value)
		return value, err
	default:
		var value float64
		err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)::numeric FROM request_logs WHERE user_id=$1 AND error LIKE '%rate limit%' AND created_at>=now()-make_interval(mins=>$2)`, userID, minutes).Scan(&value)
		return value, err
	}
}

func (s *Store) ListNotifications(ctx context.Context, userID int64) ([]Notification, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,title,body,read_at,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		item := Notification{}
		if err := rows.Scan(&item.ID, &item.Title, &item.Body, &item.ReadAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OrgSettings(ctx context.Context, orgID int64) (OrgSettings, error) {
	settings := OrgSettings{IPWhitelist: []string{}}
	var whitelist string
	err := s.db.QueryRowContext(ctx, `
		SELECT mfa_required,ip_whitelist,session_minutes,updated_at FROM org_settings WHERE org_id=$1`, orgID).
		Scan(&settings.MFARequired, &whitelist, &settings.SessionMinutes, &settings.UpdatedAt)
	if whitelist != "" {
		settings.IPWhitelist = strings.Split(whitelist, ",")
	}
	return settings, err
}

func (s *Store) UpdateOrgSettings(ctx context.Context, orgID int64, settings OrgSettings) (OrgSettings, error) {
	if settings.SessionMinutes < 5 || settings.SessionMinutes > 10080 || len(settings.IPWhitelist) > 100 {
		return settings, errors.New("invalid organization settings")
	}
	whitelist := strings.Join(settings.IPWhitelist, ",")
	if err := s.db.QueryRowContext(ctx, `
		UPDATE org_settings SET mfa_required=$2,ip_whitelist=$3,session_minutes=$4,updated_at=now()
		WHERE org_id=$1 RETURNING updated_at`, orgID, settings.MFARequired, whitelist, settings.SessionMinutes).
		Scan(&settings.UpdatedAt); err != nil {
		return settings, err
	}
	settings.IPWhitelist = append([]string{}, settings.IPWhitelist...)
	return settings, nil
}

func (s *Store) ListMembers(ctx context.Context, orgID int64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.user_id,COALESCE(NULLIF(m.email,''),COALESCE(u.email,'')),
		       COALESCE(NULLIF(m.display_name,''),u.display_name),COALESCE(u.phone,''),m.role,u.status,m.created_at
		FROM org_users m JOIN users u ON u.id=m.user_id
		WHERE m.org_id=$1
		ORDER BY m.role='admin' DESC,m.created_at,u.id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Member{}
	for rows.Next() {
		item := Member{}
		if err := rows.Scan(&item.ID, &item.Email, &item.DisplayName, &item.Phone, &item.Role, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func normalizeRange(from, until time.Time) (time.Time, time.Time) {
	if until.IsZero() {
		until = time.Now().UTC()
	}
	if from.IsZero() {
		from = until.AddDate(0, 0, -30)
	}
	return from, until
}

func validMetric(metric string) bool {
	return metric == "credit_usage" || metric == "error_rate" || metric == "latency" || metric == "rate_limit"
}

func validOperator(operator string) bool { return operator == "gt" || operator == "lt" }

func compare(value float64, operator string, threshold float64) bool {
	return (operator == "gt" && value > threshold) || (operator == "lt" && value < threshold)
}

func metricName(metric string) string {
	switch metric {
	case "credit_usage":
		return "额度消耗"
	case "error_rate":
		return "错误率"
	case "latency":
		return "平均延迟"
	default:
		return "限流命中"
	}
}

func (s *Store) ListCustomers(ctx context.Context, riskLevel string) ([]Customer, error) {
	query := `
		SELECT o.id,o.name,o.status,o.health_score,o.risk_level,
		       COALESCE((SELECT SUM(qa.remaining_micro_credits)/1000000 FROM quota_accounts qa
		                 WHERE qa.org_id=o.id AND qa.owner_type='org' AND qa.status='active'),0),
		       GREATEST(
		           COALESCE((SELECT MAX(cs.synced_at) FROM org_coding_plan_subscriptions cs WHERE cs.org_id=o.id),'-infinity'::timestamptz),
		           COALESCE((SELECT MAX(ts.synced_at) FROM org_token_plan_subscriptions ts WHERE ts.org_id=o.id),'-infinity'::timestamptz)
		       ),o.created_at
		FROM organizations o`
	args := []any{}
	if riskLevel == "low" || riskLevel == "medium" || riskLevel == "high" {
		query += ` WHERE o.risk_level=$1`
		args = append(args, riskLevel)
	}
	query += ` GROUP BY o.id ORDER BY o.health_score ASC,o.id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Customer{}
	for rows.Next() {
		item := Customer{}
		if err := rows.Scan(&item.ID, &item.Name, &item.Status, &item.HealthScore, &item.RiskLevel,
			&item.RemainingCredits, &item.SubscriptionSyncedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CustomerDetail(ctx context.Context, customerID int64) (CustomerDetail, error) {
	detail := CustomerDetail{RiskActions: []RiskControl{}, Audits: []AuditActivity{}}
	err := s.db.QueryRowContext(ctx, `
		SELECT o.id,o.name,o.status,o.health_score,o.risk_level,
		       COALESCE((SELECT SUM(qa.remaining_micro_credits)/1000000 FROM quota_accounts qa
		                 WHERE qa.org_id=o.id AND qa.owner_type='org' AND qa.status='active'),0),
		       GREATEST(
		           COALESCE((SELECT MAX(cs.synced_at) FROM org_coding_plan_subscriptions cs WHERE cs.org_id=o.id),'-infinity'::timestamptz),
		           COALESCE((SELECT MAX(ts.synced_at) FROM org_token_plan_subscriptions ts WHERE ts.org_id=o.id),'-infinity'::timestamptz)
		       ),o.created_at
		FROM organizations o
		WHERE o.id=$1 GROUP BY o.id`, customerID).
		Scan(&detail.Customer.ID, &detail.Customer.Name, &detail.Customer.Status, &detail.Customer.HealthScore,
			&detail.Customer.RiskLevel, &detail.Customer.RemainingCredits, &detail.Customer.SubscriptionSyncedAt, &detail.Customer.CreatedAt)
	if err != nil {
		return detail, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(
		           (SELECT p.name||'（Coding Plan · '||cs.tier||'）' FROM org_coding_plan_subscriptions cs
		            LEFT JOIN plans p ON p.id=cs.plan_id
		            WHERE cs.org_id=o.id AND cs.status='active' ORDER BY cs.id DESC LIMIT 1),
		           (SELECT p.name||'（Token Plan · '||ts.tier||'）' FROM org_token_plan_subscriptions ts
		            LEFT JOIN plans p ON p.id=ts.plan_id
		            WHERE ts.org_id=o.id AND ts.status='active' ORDER BY ts.id DESC LIMIT 1),
		           '未订阅'),COUNT(DISTINCT k.id) FILTER (WHERE k.status='active'),COUNT(DISTINCT s.id)
		FROM organizations o
		LEFT JOIN api_keys k ON k.org_id=o.id
		LEFT JOIN seats s ON s.org_id=o.id
		WHERE o.id=$1`, customerID).
		Scan(&detail.Plan, &detail.ActiveKeys, &detail.Seats); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return detail, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,org_id,rule_name,action,status,reason,created_at
		FROM risk_controls WHERE org_id=$1 ORDER BY created_at DESC`, customerID)
	if err != nil {
		return detail, err
	}
	for rows.Next() {
		item := RiskControl{}
		if err := rows.Scan(&item.ID, &item.OrgID, &item.RuleName, &item.Action, &item.Status, &item.Reason, &item.CreatedAt); err != nil {
			rows.Close()
			return detail, err
		}
		detail.RiskActions = append(detail.RiskActions, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return detail, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT resource_type,resource_id,action,created_at FROM operation_audits
		WHERE resource_type='organization' AND resource_id=$1
		ORDER BY created_at DESC LIMIT 20`, customerID)
	if err != nil {
		return detail, err
	}
	for rows.Next() {
		item := AuditActivity{}
		if err := rows.Scan(&item.ResourceType, &item.ResourceID, &item.Action, &item.CreatedAt); err != nil {
			rows.Close()
			return detail, err
		}
		detail.Audits = append(detail.Audits, item)
	}
	return detail, rows.Err()
}

// ---- Customer subscriptions (ops console, manual provisioning until the
// business system integration is live) ----

func orgSubscriptionTable(planType string) (table, seatType string, err error) {
	switch planType {
	case "coding_plan":
		return "org_coding_plan_subscriptions", "coding_plan", nil
	case "token_plan":
		return "org_token_plan_subscriptions", "token_plan", nil
	default:
		return "", "", errors.New("plan_type must be coding_plan or token_plan")
	}
}

// ListOrgSubscriptions returns every subscription record of one plan type
// with per-org allocated seat counts and CNY balance context.
func (s *Store) ListOrgSubscriptions(ctx context.Context, planType string) (OrgSubscriptionList, error) {
	table, seatType, err := orgSubscriptionTable(planType)
	if err != nil {
		return OrgSubscriptionList{}, err
	}
	creditsSelect := "cs.five_hour_credits_micro,cs.weekly_credits_micro,cs.monthly_credits_micro"
	if planType == "token_plan" {
		creditsSelect = "0,0,cs.monthly_credits_micro"
	}
	query := fmt.Sprintf(`
		SELECT cs.id,cs.org_id,o.name,o.code,
		       COALESCE(p.name,''),COALESCE(cs.plan_version_id,0),COALESCE(pv.version_no,0),
		       COALESCE(pv.status,''),COALESCE(pv.price_cny_micro,0),pv.created_at,
		       cs.tier,cs.seat_count,cs.external_id,cs.status,cs.effective_at,cs.expires_at,cs.synced_at,
		       %s,
		       (SELECT COUNT(*) FROM seats s
		        WHERE s.org_id=cs.org_id AND s.seat_type=$1 AND s.status='active'),
		       COALESCE((SELECT SUM(qa.remaining_micro_credits) FROM quota_accounts qa
		                 WHERE qa.org_id=cs.org_id AND qa.unit='cny' AND qa.status='active'),0)
		FROM %s cs
		JOIN organizations o ON o.id=cs.org_id
		LEFT JOIN plans p ON p.id=cs.plan_id
		LEFT JOIN plan_versions pv ON pv.id=cs.plan_version_id
		ORDER BY cs.id DESC`, creditsSelect, table)
	rows, err := s.db.QueryContext(ctx, query, seatType)
	if err != nil {
		return OrgSubscriptionList{}, err
	}
	defer rows.Close()
	list := OrgSubscriptionList{Items: []OrgSubscription{}}
	for rows.Next() {
		item := OrgSubscription{}
		var expiresAt, versionCreatedAt sql.NullTime
		if err := rows.Scan(&item.ID, &item.OrgID, &item.OrgName, &item.OrgCode,
			&item.PlanName, &item.PlanVersionID, &item.VersionNo,
			&item.VersionStatus, &item.VersionPrice, &versionCreatedAt,
			&item.Tier, &item.SeatCount, &item.ExternalID, &item.Status,
			&item.EffectiveAt, &expiresAt, &item.SyncedAt,
			&item.FiveHourCredits, &item.WeeklyCredits, &item.MonthlyCredits,
			&item.AllocatedSeats, &item.OrgBalanceCNY); err != nil {
			return OrgSubscriptionList{}, err
		}
		if expiresAt.Valid {
			v := expiresAt.Time
			item.ExpiresAt = &v
		}
		if versionCreatedAt.Valid {
			v := versionCreatedAt.Time
			item.VersionCreatedAt = &v
		}
		list.Items = append(list.Items, item)
	}
	if err := rows.Err(); err != nil {
		return OrgSubscriptionList{}, err
	}
	seen := map[int64]bool{}
	for _, item := range list.Items {
		list.Summary.TotalSeats += int64(item.SeatCount)
		list.Summary.TotalAllocatedSeats += item.AllocatedSeats
		if !seen[item.OrgID] {
			seen[item.OrgID] = true
			list.Summary.CustomerCount++
		}
	}
	return list, nil
}

// ProvisionOrgSubscriptionInput is the ops-console activation form.
type ProvisionOrgSubscriptionInput struct {
	OrgID         int64
	PlanVersionID int64
	SeatCount     int
	ExpiresAt     *time.Time
}

// ProvisionOrgSubscription activates a customer subscription from the plan
// catalog. Entitlement amounts are snapshotted from the plan version's seat
// template; no credits ledger is issued here (seat windows are provisioned by
// the seat_issue flow and organization balances are synced by the business
// system). An existing active subscription of the same type is expired first:
// latest provisioning wins, matching the sync semantics.
func (s *Store) ProvisionOrgSubscription(ctx context.Context, input ProvisionOrgSubscriptionInput) (OrgSubscription, error) {
	if input.SeatCount <= 0 {
		return OrgSubscription{}, errors.New("seat_count must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrgSubscription{}, err
	}
	defer tx.Rollback()

	var planID, versionID int64
	var planName, billingMode, tier string
	var validityDays sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT pv.id,pv.plan_id,p.name,p.billing_mode,pv.tier,COALESCE(pv.validity_days,0)
		FROM plan_versions pv JOIN plans p ON p.id=pv.plan_id
		WHERE pv.id=$1 AND pv.status='active' AND p.status='active'`, input.PlanVersionID).
		Scan(&versionID, &planID, &planName, &billingMode, &tier, &validityDays)
	if errors.Is(err, sql.ErrNoRows) {
		return OrgSubscription{}, errors.New("plan version must be active")
	}
	if err != nil {
		return OrgSubscription{}, err
	}
	table, seatType, err := orgSubscriptionTable(billingMode)
	if err != nil {
		return OrgSubscription{}, errors.New("plan billing_mode must be coding_plan or token_plan")
	}

	var orgName, orgCode string
	if err := tx.QueryRowContext(ctx, `
		SELECT name,code FROM organizations WHERE id=$1 AND status='active'`, input.OrgID).
		Scan(&orgName, &orgCode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrgSubscription{}, errors.New("organization must be active")
		}
		return OrgSubscription{}, err
	}

	var fiveHour, weekly, monthly int64
	err = tx.QueryRowContext(ctx, `
		SELECT five_hour_credits,weekly_credits,monthly_credits
		FROM plan_version_seat_templates WHERE plan_version_id=$1 AND seat_type=$2`,
		versionID, seatType).Scan(&fiveHour, &weekly, &monthly)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return OrgSubscription{}, err
	}

	expiresAt := input.ExpiresAt
	if expiresAt == nil {
		days := validityDays.Int64
		if days <= 0 {
			days = 365
		}
		defaultExpiry := time.Now().AddDate(0, 0, int(days))
		expiresAt = &defaultExpiry
	}

	externalID := fmt.Sprintf("ops-manual-%d", time.Now().UnixNano())
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(
		`UPDATE %s SET status='expired',updated_at=now() WHERE org_id=$1 AND status='active'`, table),
		input.OrgID); err != nil {
		return OrgSubscription{}, err
	}

	item := OrgSubscription{
		OrgID: input.OrgID, OrgName: orgName, OrgCode: orgCode,
		PlanName: planName, PlanVersionID: versionID, Tier: tier,
		SeatCount: input.SeatCount, ExternalID: externalID, Status: "active",
		ExpiresAt: expiresAt, FiveHourCredits: fiveHour * 1_000_000,
		WeeklyCredits: weekly * 1_000_000, MonthlyCredits: monthly * 1_000_000,
	}
	var effectiveAt, syncedAt time.Time
	insertColumns := "(org_id,plan_id,plan_version_id,external_id,tier,seat_count,five_hour_credits_micro,weekly_credits_micro,monthly_credits_micro,status,expires_at)"
	insertValues := "VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'active',$10)"
	insertArgs := []any{input.OrgID, planID, versionID, externalID, tier, input.SeatCount,
		item.FiveHourCredits, item.WeeklyCredits, item.MonthlyCredits, expiresAt}
	if seatType == "token_plan" {
		// Token Plan records only carry the natural-month grant.
		insertColumns = "(org_id,plan_id,plan_version_id,external_id,tier,seat_count,monthly_credits_micro,status,expires_at)"
		insertValues = "VALUES($1,$2,$3,$4,$5,$6,$7,'active',$8)"
		insertArgs = []any{input.OrgID, planID, versionID, externalID, tier, input.SeatCount,
			item.MonthlyCredits, expiresAt}
	}
	err = tx.QueryRowContext(ctx, fmt.Sprintf(
		`INSERT INTO %s%s %s RETURNING id,effective_at,synced_at`, table, insertColumns, insertValues),
		insertArgs...).
		Scan(&item.ID, &effectiveAt, &syncedAt)
	if err != nil {
		return OrgSubscription{}, err
	}
	item.EffectiveAt = effectiveAt
	item.SyncedAt = syncedAt

	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM seats WHERE org_id=$1 AND seat_type=$2 AND status='active'`,
		input.OrgID, seatType).Scan(&item.AllocatedSeats); err != nil {
		return OrgSubscription{}, err
	}
	return item, tx.Commit()
}

func (s *Store) ListPlanCatalog(ctx context.Context) ([]PlanCatalog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id,p.code,p.name,p.status,pv.price_cny_micro,p.overflow_policy,
			COALESCE(pv.period_type,'monthly')
		FROM plans p
		LEFT JOIN plan_versions pv ON pv.plan_id=p.id AND pv.status='active'
		WHERE p.billing_mode IN ('api','coding_plan','token_plan')
		GROUP BY p.id,pv.id ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PlanCatalog{}
	for rows.Next() {
		item := PlanCatalog{}
		var periodType string
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Status, &item.PriceCredits, &item.OverflowPolicy, &periodType); err != nil {
			return nil, err
		}
		item.Entitlements = []string{periodType}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListChannels(ctx context.Context) ([]ModelChannel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,base_url,status,weight,p95_latency_ms,error_rate,created_at
		FROM channels ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ModelChannel{}
	for rows.Next() {
		item := ModelChannel{}
		if err := rows.Scan(&item.ID, &item.Name, &item.BaseURL, &item.Status, &item.Weight, &item.P95LatencyMS, &item.ErrorRate, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListRoutingRules(ctx context.Context) ([]RoutingRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,model,channel_id,org_scope,region_scope,key_scope,traffic_percent,enabled,created_at
		FROM routing_rules ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RoutingRule{}
	for rows.Next() {
		item := RoutingRule{}
		if err := rows.Scan(&item.ID, &item.Name, &item.Model, &item.ChannelID, &item.OrgScope, &item.RegionScope, &item.KeyScope, &item.TrafficPercent, &item.Enabled, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateConfigVersion(ctx context.Context, userID int64, name string, payload any) (ConfigVersion, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ConfigVersion{}, err
	}
	item := ConfigVersion{}
	var payloadBytes, snapshotBytes []byte
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO config_versions(name,payload,snapshot,created_by)
		VALUES($1,$2,$2,$3)
		RETURNING id,name,payload,snapshot,status,effective_at,released_at,approved_at,created_at`,
		name, encoded, userID).
		Scan(&item.ID, &item.Name, &payloadBytes, &snapshotBytes, &item.Status, &item.EffectiveAt, &item.ReleasedAt, &item.ApprovedAt, &item.CreatedAt)
	if err == nil {
		item.Payload, item.Snapshot, err = decodeJSONColumns(payloadBytes, snapshotBytes)
	}
	return item, err
}

func (s *Store) ListConfigVersions(ctx context.Context) ([]ConfigVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,payload,snapshot,status,effective_at,released_at,approved_at,created_at
		FROM config_versions ORDER BY created_at DESC,id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ConfigVersion{}
	for rows.Next() {
		item := ConfigVersion{}
		var payloadBytes, snapshotBytes []byte
		if err := rows.Scan(&item.ID, &item.Name, &payloadBytes, &snapshotBytes, &item.Status, &item.EffectiveAt, &item.ReleasedAt, &item.ApprovedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Payload, item.Snapshot, err = decodeJSONColumns(payloadBytes, snapshotBytes)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ApproveConfigVersion(ctx context.Context, versionID, approverID int64) (ConfigVersion, error) {
	item := ConfigVersion{}
	var payloadBytes, snapshotBytes []byte
	err := s.db.QueryRowContext(ctx, `
		UPDATE config_versions SET status='approved',approved_by=$2,approved_at=now()
		WHERE id=$1 AND status='draft' AND created_by<>$2
		RETURNING id,name,payload,snapshot,status,effective_at,released_at,approved_at,created_at`,
		versionID, approverID).
		Scan(&item.ID, &item.Name, &payloadBytes, &snapshotBytes, &item.Status, &item.EffectiveAt, &item.ReleasedAt, &item.ApprovedAt, &item.CreatedAt)
	if err == nil {
		item.Payload, item.Snapshot, err = decodeJSONColumns(payloadBytes, snapshotBytes)
	}
	return item, err
}

func (s *Store) ReleaseConfigVersion(ctx context.Context, versionID int64, effectiveAt *time.Time) (ConfigVersion, error) {
	item := ConfigVersion{}
	var payloadBytes, snapshotBytes []byte
	err := s.db.QueryRowContext(ctx, `
		UPDATE config_versions SET status='released',released_at=now(),effective_at=COALESCE($2,now())
		WHERE id=$1 AND status='approved'
		RETURNING id,name,payload,snapshot,status,effective_at,released_at,approved_at,created_at`,
		versionID, effectiveAt).
		Scan(&item.ID, &item.Name, &payloadBytes, &snapshotBytes, &item.Status, &item.EffectiveAt, &item.ReleasedAt, &item.ApprovedAt, &item.CreatedAt)
	if err == nil {
		item.Payload, item.Snapshot, err = decodeJSONColumns(payloadBytes, snapshotBytes)
	}
	return item, err
}

func (s *Store) RollbackConfigVersion(ctx context.Context, versionID int64) (ConfigVersion, error) {
	item := ConfigVersion{}
	var payloadBytes, snapshotBytes []byte
	err := s.db.QueryRowContext(ctx, `
		UPDATE config_versions SET status='rolled_back'
		WHERE id=$1 AND status='released'
		RETURNING id,name,payload,snapshot,status,effective_at,released_at,approved_at,created_at`,
		versionID).
		Scan(&item.ID, &item.Name, &payloadBytes, &snapshotBytes, &item.Status, &item.EffectiveAt, &item.ReleasedAt, &item.ApprovedAt, &item.CreatedAt)
	if err == nil {
		item.Payload, item.Snapshot, err = decodeJSONColumns(payloadBytes, snapshotBytes)
	}
	return item, err
}

func decodeJSONColumns(payloadBytes, snapshotBytes []byte) (any, any, error) {
	var payload, snapshot any
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(snapshotBytes, &snapshot); err != nil {
		return nil, nil, err
	}
	return payload, snapshot, nil
}

func (s *Store) ListReconciliationRuns(ctx context.Context) ([]ReconciliationRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,period_start,period_end,status,total_records,difference_count,run_at
		FROM reconciliation_runs ORDER BY run_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ReconciliationRun{}
	for rows.Next() {
		item := ReconciliationRun{}
		if err := rows.Scan(&item.ID, &item.PeriodStart, &item.PeriodEnd, &item.Status, &item.TotalRecords, &item.DifferenceCount, &item.RunAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateReconciliationRun(ctx context.Context, from, until time.Time) (ReconciliationRun, error) {
	if !from.Before(until) {
		return ReconciliationRun{}, errors.New("invalid reconciliation range")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReconciliationRun{}, err
	}
	defer tx.Rollback()
	var total int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM request_logs WHERE created_at>=$1 AND created_at<$2`, from, until).Scan(&total); err != nil {
		return ReconciliationRun{}, err
	}
	item := ReconciliationRun{PeriodStart: from, PeriodEnd: until, Status: "completed", TotalRecords: total}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO reconciliation_runs(period_start,period_end,status,total_records)
		VALUES($1,$2,'completed',$3) RETURNING id,run_at`, from, until, total).
		Scan(&item.ID, &item.RunAt); err != nil {
		return item, err
	}
	statements := []struct {
		differenceType string
		query          string
	}{
		{"missing_usage", `
			INSERT INTO reconciliation_differences(run_id,user_id,request_id,difference_type,amount)
			SELECT $1,l.user_id,l.request_id,'missing_usage',0 FROM request_logs l
			LEFT JOIN usage_requests u ON u.request_id=l.request_id
			WHERE l.created_at>=$2 AND l.created_at<$3
			  AND l.status IN ('success','partial_success') AND u.id IS NULL`},
		{"missing_billing", `
			INSERT INTO reconciliation_differences(run_id,user_id,request_id,difference_type,amount)
			SELECT $1,u.user_id,u.request_id,'missing_billing',0 FROM usage_requests u
			WHERE u.created_at>=$2 AND u.created_at<$3
			  AND u.billing_status IN ('pending','uncertain') AND u.settled_at IS NULL
			  AND NOT EXISTS (
			    SELECT 1 FROM billing_transactions b
			    WHERE b.request_id=u.request_id AND b.status='committed')`},
		{"frozen_leak", `
			INSERT INTO reconciliation_differences(run_id,user_id,request_id,difference_type,amount)
			SELECT $1,k.user_id,f.request_id,'frozen_leak',f.estimated_micro_credits
			FROM quota_frozen_records f
			LEFT JOIN api_keys k ON k.id=f.api_key_id
			WHERE f.created_at>=$2 AND f.created_at<$3
			  AND f.status='held' AND f.expires_at<now()`},
	}
	for _, statement := range statements {
		result, err := tx.ExecContext(ctx, statement.query, item.ID, from, until)
		if err != nil {
			return item, err
		}
		affected, _ := result.RowsAffected()
		item.DifferenceCount += int(affected)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reconciliation_runs SET difference_count=$2 WHERE id=$1`, item.ID, item.DifferenceCount); err != nil {
		return item, err
	}
	return item, tx.Commit()
}

func (s *Store) ListReconciliationDifferences(ctx context.Context, runID int64) ([]ReconciliationDifference, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,run_id,user_id,request_id,difference_type,amount,status,resolved_at,created_at
		FROM reconciliation_differences WHERE run_id=$1 ORDER BY created_at DESC,id DESC LIMIT 200`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ReconciliationDifference{}
	for rows.Next() {
		item := ReconciliationDifference{}
		if err := rows.Scan(&item.ID, &item.RunID, &item.UserID, &item.RequestID, &item.DifferenceType, &item.Amount, &item.Status, &item.ResolvedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ApproveReconciliationDifference(ctx context.Context, differenceID, approverID int64, reason string) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO reconciliation_approvals(difference_id,approved_by,reason)
		VALUES($1,$2,$3)`, differenceID, approverID, reason)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ResolveReconciliationDifference(ctx context.Context, differenceID, resolverID int64, resolution string) (ReconciliationDifference, error) {
	if resolution != "auto_fixed" && resolution != "manual_confirmed" {
		return ReconciliationDifference{}, errors.New("invalid resolution")
	}
	item := ReconciliationDifference{}
	err := s.db.QueryRowContext(ctx, `
		UPDATE reconciliation_differences SET status=$2,resolved_at=now(),resolved_by=$3
		WHERE id=$1 AND status='open'
		RETURNING id,run_id,user_id,request_id,difference_type,amount,status,resolved_at,created_at`,
		differenceID, resolution, resolverID).
		Scan(&item.ID, &item.RunID, &item.UserID, &item.RequestID, &item.DifferenceType, &item.Amount, &item.Status, &item.ResolvedAt, &item.CreatedAt)
	return item, err
}

func (s *Store) ReverseReconciliationDifference(ctx context.Context, differenceID, actorID int64) (ReconciliationDifference, error) {
	item := ReconciliationDifference{}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return item, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `
		SELECT id,run_id,user_id,request_id,difference_type,amount FROM reconciliation_differences
		WHERE id=$1 AND status='open' FOR UPDATE`, differenceID).
		Scan(&item.ID, &item.RunID, &item.UserID, &item.RequestID, &item.DifferenceType, &item.Amount)
	if err != nil {
		return item, err
	}
	var approved int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM reconciliation_approvals WHERE difference_id=$1`, differenceID).Scan(&approved); err != nil {
		return item, err
	}
	if approved == 0 {
		return item, errors.New("reversal approval required")
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO outbox_events(event_id,topic,event_key,event_type,aggregate_type,aggregate_id,payload,headers,status)
		VALUES($1,'billing.reversal',$1,'reconciliation.reversal','reconciliation',$2,
		       jsonb_build_object('difference_id',$2::bigint,'amount',$3::bigint,'reason',$4::text),
		       '{}'::jsonb,'pending')
		ON CONFLICT (event_id) DO NOTHING`,
		fmt.Sprintf("reconciliation-reversal-%d", differenceID), strconv.FormatInt(differenceID, 10),
		item.Amount, "reconciliation difference reversal"); err != nil {
		return item, err
	}
	if err := tx.QueryRowContext(ctx, `
		UPDATE reconciliation_differences SET status='reversed',resolved_at=now(),resolved_by=$2
		WHERE id=$1 RETURNING created_at`, differenceID, actorID).Scan(&item.CreatedAt); err != nil {
		return item, err
	}
	item.Status = "reversed"
	item.ResolvedAt = &time.Time{}
	if err := tx.QueryRowContext(ctx, `SELECT resolved_at FROM reconciliation_differences WHERE id=$1`, differenceID).Scan(item.ResolvedAt); err != nil {
		return item, err
	}
	return item, tx.Commit()
}

func (s *Store) ListRiskControls(ctx context.Context) ([]RiskControl, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,org_id,rule_name,action,status,reason,created_at
		FROM risk_controls ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RiskControl{}
	for rows.Next() {
		item := RiskControl{}
		if err := rows.Scan(&item.ID, &item.OrgID, &item.RuleName, &item.Action, &item.Status, &item.Reason, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ApplyRiskControl(ctx context.Context, orgID int64, ruleName, action, reason string, actorID int64) (RiskControl, error) {
	item := RiskControl{}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO risk_controls(org_id,rule_name,action,reason,actor_user_id)
		VALUES($1,$2,$3,$4,$5)
		RETURNING id,org_id,rule_name,action,status,reason,created_at`,
		orgID, ruleName, action, reason, actorID).
		Scan(&item.ID, &item.OrgID, &item.RuleName, &item.Action, &item.Status, &item.Reason, &item.CreatedAt)
	return item, err
}

func (s *Store) RemoveRiskControl(ctx context.Context, controlID int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE risk_controls SET status='removed' WHERE id=$1 AND status='active'`, controlID)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) OperationsMetrics(ctx context.Context, from time.Time) (OperationsMetrics, error) {
	metrics := OperationsMetrics{}
	var successCount int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),COUNT(*) FILTER (WHERE status='success'),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms),0),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY first_token_latency_ms),0),
			COUNT(*) FILTER (WHERE error LIKE '%rate limit%')
		FROM request_logs WHERE created_at>=$1`, from).
		Scan(&metrics.Requests, &successCount, &metrics.P95LatencyMS, &metrics.FirstTokenP95MS, &metrics.RateLimitHits)
	if err != nil {
		return metrics, err
	}
	metrics.ErrorRequests = metrics.Requests - successCount
	if metrics.Requests > 0 {
		metrics.SuccessRate = float64(successCount) / float64(metrics.Requests)
		metrics.QPS = float64(metrics.Requests) / max(time.Since(from).Seconds(), 1)
	} else {
		metrics.QPS, metrics.SuccessRate = 0, 1
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM usage_requests WHERE billing_status IN ('pending','uncertain')`).Scan(&metrics.BillingPending)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events WHERE status='pending'`).Scan(&metrics.MQLag)
	return metrics, nil
}

type RatioVersionInput struct {
	ScopeType   string
	Selector    string
	OrgID       *int64
	RatioMicro  int64
	EffectiveAt time.Time
	ExpiresAt   *time.Time
	Reason      string
	Remark      string
	CreatedBy   int64
}

const ratioColumns = `r.id,r.version,r.scope_type,r.selector,r.org_id,r.ratio_micro,r.status,
	r.effective_at,r.expires_at,r.reason,r.remark,r.created_by,COALESCE(c.display_name,''),
	r.approved_by,COALESCE(a.display_name,''),r.created_at`

func scanRatioVersion(scanner interface{ Scan(...any) error }) (RatioVersion, error) {
	item := RatioVersion{}
	var expiresAt sql.NullTime
	if err := scanner.Scan(&item.ID, &item.Version, &item.ScopeType, &item.Selector, &item.OrgID,
		&item.RatioMicro, &item.Status, &item.EffectiveAt, &expiresAt, &item.Reason, &item.Remark,
		&item.CreatedBy, &item.CreatedByName, &item.ApprovedBy, &item.ApprovedByName, &item.CreatedAt); err != nil {
		return item, err
	}
	if expiresAt.Valid {
		value := expiresAt.Time
		item.ExpiresAt = &value
	}
	return item, nil
}

func (s *Store) ListRatioVersions(ctx context.Context, scopeType, status string, orgID int64) ([]RatioVersion, error) {
	query := `SELECT ` + ratioColumns + `
		FROM ratio_versions r
		LEFT JOIN internal_users c ON c.id=r.created_by
		LEFT JOIN internal_users a ON a.id=r.approved_by`
	conditions := []string{}
	args := []any{}
	if scopeType != "" {
		args = append(args, scopeType)
		conditions = append(conditions, fmt.Sprintf("r.scope_type=$%d", len(args)))
	}
	if status != "" {
		args = append(args, status)
		conditions = append(conditions, fmt.Sprintf("r.status=$%d", len(args)))
	}
	if orgID > 0 {
		args = append(args, orgID)
		conditions = append(conditions, fmt.Sprintf("(r.org_id=$%d OR (r.scope_type='global' AND r.org_id IS NULL))", len(args)))
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += ` ORDER BY r.created_at DESC,r.id DESC LIMIT 200`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RatioVersion{}
	for rows.Next() {
		item, err := scanRatioVersion(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateRatioVersion(ctx context.Context, input RatioVersionInput) (RatioVersion, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO ratio_versions(version,scope_type,selector,org_id,ratio_micro,status,effective_at,expires_at,reason,remark,created_by)
		VALUES(
			'ratio-v'||(SELECT COALESCE(MAX(substring(version from '([0-9]+)')::bigint),0)+1 FROM ratio_versions),
			$1,$2,$3,$4,'draft',$5,$6,$7,$8,$9)
		RETURNING id`,
		input.ScopeType, input.Selector, input.OrgID, input.RatioMicro, input.EffectiveAt, input.ExpiresAt,
		input.Reason, input.Remark, input.CreatedBy).Scan(&id)
	if err != nil {
		return RatioVersion{}, err
	}
	return s.GetRatioVersion(ctx, id)
}

func (s *Store) GetRatioVersion(ctx context.Context, id int64) (RatioVersion, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+ratioColumns+`
		FROM ratio_versions r
		LEFT JOIN internal_users c ON c.id=r.created_by
		LEFT JOIN internal_users a ON a.id=r.approved_by
		WHERE r.id=$1`, id)
	return scanRatioVersion(row)
}

func (s *Store) ApproveRatioVersion(ctx context.Context, versionID, approverID int64) (RatioVersion, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE ratio_versions SET status='approved',approved_by=$2
		WHERE id=$1 AND status='draft' AND (created_by IS NULL OR created_by<>$2)`,
		versionID, approverID)
	if err != nil {
		return RatioVersion{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return RatioVersion{}, sql.ErrNoRows
	}
	return s.GetRatioVersion(ctx, versionID)
}

func (s *Store) PublishRatioVersion(ctx context.Context, versionID int64) (RatioVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RatioVersion{}, err
	}
	defer tx.Rollback()
	var scopeType, selector string
	var orgID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `
		UPDATE ratio_versions SET status='active'
		WHERE id=$1 AND status='approved'
		RETURNING scope_type,selector,org_id`, versionID).Scan(&scopeType, &selector, &orgID); err != nil {
		return RatioVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ratio_versions SET status='disabled'
		WHERE scope_type=$1 AND selector=$2 AND COALESCE(org_id,0)=COALESCE($3,0)
		  AND status='active' AND id<>$4`, scopeType, selector, orgID, versionID); err != nil {
		return RatioVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return RatioVersion{}, err
	}
	return s.GetRatioVersion(ctx, versionID)
}

func (s *Store) DisableRatioVersion(ctx context.Context, versionID int64) (RatioVersion, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE ratio_versions SET status='disabled'
		WHERE id=$1 AND status='active'`, versionID)
	if err != nil {
		return RatioVersion{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return RatioVersion{}, sql.ErrNoRows
	}
	return s.GetRatioVersion(ctx, versionID)
}

func (s *Store) RollbackRatioVersion(ctx context.Context, versionID int64) (RatioVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RatioVersion{}, err
	}
	defer tx.Rollback()
	var scopeType, selector string
	var orgID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `
		UPDATE ratio_versions SET status='rolled_back'
		WHERE id=$1 AND status='active'
		RETURNING scope_type,selector,org_id`, versionID).Scan(&scopeType, &selector, &orgID); err != nil {
		return RatioVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ratio_versions SET status='active'
		WHERE id=(SELECT id FROM ratio_versions
		          WHERE scope_type=$1 AND selector=$2 AND COALESCE(org_id,0)=COALESCE($3,0)
		            AND status IN ('disabled','rolled_back') AND id<>$4
		          ORDER BY created_at DESC,id DESC LIMIT 1)`,
		scopeType, selector, orgID, versionID); err != nil {
		return RatioVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return RatioVersion{}, err
	}
	return s.GetRatioVersion(ctx, versionID)
}

const ratioScheduleColumns = `r.id,r.name,r.scope_type,r.org_id,COALESCE(o.name,''),r.scene,r.timezone,
	array_to_string(r.days_of_week,','),r.start_time::text,r.end_time::text,r.priority,r.status,
	COALESCE(array_to_string(array_agg(rsc.calendar_id) FILTER (WHERE rsc.calendar_id IS NOT NULL),','),''),
	COALESCE(array_to_string(array_agg(hc.name) FILTER (WHERE hc.name IS NOT NULL),'\u0001'),''),
	r.effective_at,r.expires_at,r.created_at`

func scanRatioSchedule(scanner interface{ Scan(...any) error }) (RatioSchedule, error) {
	item := RatioSchedule{DaysOfWeek: []int{}, CalendarIDs: []int64{}, CalendarNames: []string{}}
	var orgID sql.NullInt64
	var daysText, calendarIDsText, calendarNamesText string
	var expiresAt sql.NullTime
	if err := scanner.Scan(&item.ID, &item.Name, &item.ScopeType, &orgID, &item.OrgName, &item.Scene, &item.Timezone,
		&daysText, &item.StartTime, &item.EndTime, &item.Priority, &item.Status,
		&calendarIDsText, &calendarNamesText, &item.EffectiveAt, &expiresAt, &item.CreatedAt); err != nil {
		return item, err
	}
	if orgID.Valid {
		value := orgID.Int64
		item.OrgID = &value
	}
	if expiresAt.Valid {
		value := expiresAt.Time
		item.ExpiresAt = &value
	}
	for _, value := range strings.Split(daysText, ",") {
		day, err := strconv.Atoi(value)
		if err != nil {
			continue
		}
		item.DaysOfWeek = append(item.DaysOfWeek, day)
	}
	if calendarIDsText != "" {
		for _, value := range strings.Split(calendarIDsText, ",") {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				continue
			}
			item.CalendarIDs = append(item.CalendarIDs, id)
		}
	}
	for _, value := range strings.Split(calendarNamesText, "\u0001") {
		if value != "" {
			item.CalendarNames = append(item.CalendarNames, value)
		}
	}
	return item, nil
}

func (s *Store) ListRatioSchedules(ctx context.Context) ([]RatioSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+ratioScheduleColumns+`
		FROM ratio_schedules r
		LEFT JOIN organizations o ON o.id=r.org_id
		LEFT JOIN ratio_schedule_calendars rsc ON rsc.schedule_id=r.id
		LEFT JOIN holiday_calendars hc ON hc.id=rsc.calendar_id
		GROUP BY r.id,o.name
		ORDER BY r.priority ASC,r.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RatioSchedule{}
	for rows.Next() {
		item, err := scanRatioSchedule(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type RatioScheduleInput struct {
	Name        string
	ScopeType   string
	OrgID       *int64
	Scene       string
	Timezone    string
	DaysOfWeek  []int
	StartTime   string
	EndTime     string
	Priority    int64
	EffectiveAt *time.Time
	ExpiresAt   *time.Time
	CalendarIDs []int64
}

func (s *Store) CreateRatioSchedule(ctx context.Context, input RatioScheduleInput) (RatioSchedule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RatioSchedule{}, err
	}
	defer tx.Rollback()
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ratio_schedules(name,scope_type,org_id,scene,timezone,days_of_week,start_time,end_time,priority,effective_at,expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,COALESCE($10,now()),$11) RETURNING id`,
		input.Name, input.ScopeType, input.OrgID, input.Scene, input.Timezone,
		intSliceToSmallintArray(input.DaysOfWeek), input.StartTime, input.EndTime, input.Priority,
		input.EffectiveAt, input.ExpiresAt).Scan(&id); err != nil {
		return RatioSchedule{}, err
	}
	if err := bindScheduleCalendars(ctx, tx, id, input.CalendarIDs); err != nil {
		return RatioSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return RatioSchedule{}, err
	}
	return s.getRatioSchedule(ctx, id)
}

func (s *Store) UpdateRatioSchedule(ctx context.Context, id int64, input RatioScheduleInput) (RatioSchedule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RatioSchedule{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE ratio_schedules SET name=$2,scope_type=$3,org_id=$4,scene=$5,timezone=$6,
			days_of_week=$7,start_time=$8,end_time=$9,priority=$10,
			effective_at=COALESCE($11,effective_at),expires_at=$12
		WHERE id=$1`,
		id, input.Name, input.ScopeType, input.OrgID, input.Scene, input.Timezone,
		intSliceToSmallintArray(input.DaysOfWeek), input.StartTime, input.EndTime, input.Priority,
		input.EffectiveAt, input.ExpiresAt)
	if err != nil {
		return RatioSchedule{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return RatioSchedule{}, sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ratio_schedule_calendars WHERE schedule_id=$1`, id); err != nil {
		return RatioSchedule{}, err
	}
	if err := bindScheduleCalendars(ctx, tx, id, input.CalendarIDs); err != nil {
		return RatioSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return RatioSchedule{}, err
	}
	return s.getRatioSchedule(ctx, id)
}

func (s *Store) SetRatioScheduleStatus(ctx context.Context, id int64, status string) (RatioSchedule, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE ratio_schedules SET status=$2 WHERE id=$1 AND status<>$2`, id, status)
	if err != nil {
		return RatioSchedule{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return RatioSchedule{}, sql.ErrNoRows
	}
	return s.getRatioSchedule(ctx, id)
}

func (s *Store) getRatioSchedule(ctx context.Context, id int64) (RatioSchedule, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+ratioScheduleColumns+`
		FROM ratio_schedules r
		LEFT JOIN organizations o ON o.id=r.org_id
		LEFT JOIN ratio_schedule_calendars rsc ON rsc.schedule_id=r.id
		LEFT JOIN holiday_calendars hc ON hc.id=rsc.calendar_id
		WHERE r.id=$1
		GROUP BY r.id,o.name`, id)
	return scanRatioSchedule(row)
}

func bindScheduleCalendars(ctx context.Context, tx *sql.Tx, scheduleID int64, calendarIDs []int64) error {
	for _, calendarID := range calendarIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ratio_schedule_calendars(schedule_id,calendar_id) VALUES($1,$2)
			ON CONFLICT DO NOTHING`, scheduleID, calendarID); err != nil {
			return err
		}
	}
	return nil
}

func intSliceToSmallintArray(values []int) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = strconv.Itoa(value)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func (s *Store) ListHolidayCalendars(ctx context.Context) ([]HolidayCalendar, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id,c.code,c.name,c.timezone,c.status,COUNT(d.id),c.created_at
		FROM holiday_calendars c LEFT JOIN holiday_dates d ON d.calendar_id=c.id
		GROUP BY c.id ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []HolidayCalendar{}
	for rows.Next() {
		item := HolidayCalendar{}
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Timezone, &item.Status, &item.DateCount, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateHolidayCalendar(ctx context.Context, code, name, timezone string) (HolidayCalendar, error) {
	item := HolidayCalendar{}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO holiday_calendars(code,name,timezone) VALUES($1,$2,$3)
		RETURNING id,code,name,timezone,status,0,created_at`, code, name, timezone).
		Scan(&item.ID, &item.Code, &item.Name, &item.Timezone, &item.Status, &item.DateCount, &item.CreatedAt)
	return item, err
}

func (s *Store) ListHolidayDates(ctx context.Context, calendarID int64) ([]HolidayDate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT calendar_id,date::text,day_type,name FROM holiday_dates
		WHERE calendar_id=$1 ORDER BY date`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []HolidayDate{}
	for rows.Next() {
		item := HolidayDate{}
		if err := rows.Scan(&item.CalendarID, &item.Date, &item.DayType, &item.Name); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ImportHolidayDates(ctx context.Context, calendarID int64, dates []HolidayDate) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	inserted := 0
	for _, item := range dates {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO holiday_dates(calendar_id,date,day_type,name) VALUES($1,$2,$3,$4)
			ON CONFLICT (calendar_id,date) DO UPDATE SET day_type=EXCLUDED.day_type,name=EXCLUDED.name`,
			calendarID, item.Date, item.DayType, item.Name)
		if err != nil {
			return 0, err
		}
		if affected, _ := result.RowsAffected(); affected > 0 {
			inserted++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

func (s *Store) DeleteHolidayDate(ctx context.Context, calendarID int64, date string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM holiday_dates WHERE calendar_id=$1 AND date=$2`, calendarID, date)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

type PlanVersionInput struct {
	PlanID         int64
	BillingMode    string
	Tier           string
	PriceCNYMicro  int64
	PeriodType     string
	ValidityDays   *int64
	BaseCredits    int64
	BalanceCredits int64
	OverflowPolicy string
	RateLimitTPS   int64
	RateLimitRPM   int64
	RateLimitTPM   int64
	Concurrency    int64
	Models         []string
	SeatTemplates  []PlanVersionSeatTemplate
	Reason         string
	CreatedBy      int64
	Immediate      bool
}

type PlanShell struct {
	ID             int64     `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	BillingMode    string    `json:"billing_mode"`
	Tier           string    `json:"tier"`
	Status         string    `json:"status"`
	CurrentVersion int64     `json:"current_version_no"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *Store) ListPlans(ctx context.Context) ([]PlanShell, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,code,name,description,billing_mode,tier,status,current_version_no,created_at
		FROM plans ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PlanShell{}
	for rows.Next() {
		item := PlanShell{}
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Description, &item.BillingMode, &item.Tier,
			&item.Status, &item.CurrentVersion, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListPlanVersions(ctx context.Context, planID int64) ([]PlanVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pv.id,pv.plan_id,p.code,p.name,pv.version_no,pv.billing_mode,pv.tier,pv.price_cny_micro,pv.period_type,pv.validity_days,
		       pv.base_credits,pv.balance_credits,pv.overflow_policy,pv.rate_limit_tps,pv.rate_limit_rpm,
		       pv.rate_limit_tpm,pv.concurrency_limit,pv.status,pv.created_by,COALESCE(c.display_name,''),
		       pv.approved_by,COALESCE(a.display_name,''),pv.reason,pv.created_at
		FROM plan_versions pv
		JOIN plans p ON p.id=pv.plan_id
		LEFT JOIN internal_users c ON c.id=pv.created_by
		LEFT JOIN internal_users a ON a.id=pv.approved_by
		WHERE ($1=0 OR pv.plan_id=$1)
		ORDER BY pv.plan_id,pv.version_no DESC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PlanVersion{}
	for rows.Next() {
		item := PlanVersion{Models: []string{}, SeatTemplates: []PlanVersionSeatTemplate{}}
		var validity sql.NullInt64
		if err := rows.Scan(&item.ID, &item.PlanID, &item.PlanCode, &item.PlanName, &item.VersionNo,
			&item.BillingMode, &item.Tier, &item.PriceCNYMicro, &item.PeriodType, &validity, &item.BaseCredits, &item.BalanceCredits,
			&item.OverflowPolicy, &item.RateLimitTPS, &item.RateLimitRPM, &item.RateLimitTPM, &item.Concurrency,
			&item.Status, &item.CreatedBy, &item.CreatedByName, &item.ApprovedBy, &item.ApprovedByName,
			&item.Reason, &item.CreatedAt); err != nil {
			return nil, err
		}
		if validity.Valid {
			value := validity.Int64
			item.ValidityDays = &value
		}
		item.PriceCNY = pricing.CNYFromMicroYuan(item.PriceCNYMicro)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillPlanVersionDetails(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) fillPlanVersionDetails(ctx context.Context, items []PlanVersion) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	args := make([]any, len(items))
	for index, item := range items {
		ids[index] = fmt.Sprintf("$%d", index+1)
		args[index] = item.ID
	}
	rows, err := s.db.QueryContext(ctx, `SELECT plan_version_id,model FROM plan_version_models WHERE plan_version_id IN (`+strings.Join(ids, ",")+`)`, args...)
	if err != nil {
		return err
	}
	models := map[int64][]string{}
	for rows.Next() {
		var versionID int64
		var model string
		if err := rows.Scan(&versionID, &model); err != nil {
			rows.Close()
			return err
		}
		models[versionID] = append(models[versionID], model)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `
		SELECT plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,weekly_credits,monthly_credits,
		       rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy
		FROM plan_version_seat_templates WHERE plan_version_id IN (`+strings.Join(ids, ",")+`)`, args...)
	if err != nil {
		return err
	}
	seats := map[int64][]PlanVersionSeatTemplate{}
	for rows.Next() {
		var versionID int64
		item := PlanVersionSeatTemplate{}
		if err := rows.Scan(&versionID, &item.SeatType, &item.SceneRatioSelector, &item.FiveHourCredits,
			&item.WeeklyCredits, &item.MonthlyCredits, &item.RateLimitTPS, &item.RateLimitRPM,
			&item.RateLimitTPM, &item.ConcurrencyLimit, &item.OverflowPolicy); err != nil {
			rows.Close()
			return err
		}
		seats[versionID] = append(seats[versionID], item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for index := range items {
		if values := models[items[index].ID]; len(values) > 0 {
			items[index].Models = values
		}
		if values := seats[items[index].ID]; len(values) > 0 {
			items[index].SeatTemplates = values
		}
	}
	return nil
}

func (s *Store) CreatePlan(ctx context.Context, code, name, description, billingMode, tier string, input PlanVersionInput) (PlanVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlanVersion{}, err
	}
	defer tx.Rollback()
	var planID int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO plans(code,name,description,billing_mode,tier,current_version_no) VALUES($1,$2,$3,$4,$5,1)
		RETURNING id`, code, name, description, billingMode, tier).Scan(&planID); err != nil {
		return PlanVersion{}, err
	}
	input.PlanID = planID
	versionID, err := insertPlanVersion(ctx, tx, input)
	if err != nil {
		return PlanVersion{}, err
	}
	if input.Immediate {
		if err := activatePlanVersionTx(ctx, tx, versionID); err != nil {
			return PlanVersion{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return PlanVersion{}, err
	}
	return s.getPlanVersion(ctx, versionID)
}

func (s *Store) CreatePlanVersion(ctx context.Context, input PlanVersionInput) (PlanVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlanVersion{}, err
	}
	defer tx.Rollback()
	versionID, err := insertPlanVersion(ctx, tx, input)
	if err != nil {
		return PlanVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlanVersion{}, err
	}
	return s.getPlanVersion(ctx, versionID)
}

func (s *Store) CreatePlanVersionImmediate(ctx context.Context, input PlanVersionInput) (PlanVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlanVersion{}, err
	}
	defer tx.Rollback()
	versionID, err := insertPlanVersion(ctx, tx, input)
	if err != nil {
		return PlanVersion{}, err
	}
	if err := activatePlanVersionTx(ctx, tx, versionID); err != nil {
		return PlanVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlanVersion{}, err
	}
	return s.getPlanVersion(ctx, versionID)
}

func activatePlanVersionTx(ctx context.Context, tx *sql.Tx, versionID int64) error {
	var planID int64
	if err := tx.QueryRowContext(ctx, `
		UPDATE plan_versions SET status='active'
		WHERE id=$1
		RETURNING plan_id`, versionID).Scan(&planID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plan_versions SET status='retired' WHERE plan_id=$1 AND status='active' AND id<>$2`, planID, versionID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE plans
		SET current_version_no=source.version_no,
		    tier=source.tier
		FROM (SELECT version_no,tier FROM plan_versions WHERE id=$2) source
		WHERE plans.id=$1`, planID, versionID); err != nil {
		return err
	}
	return nil
}

func insertPlanVersion(ctx context.Context, tx *sql.Tx, input PlanVersionInput) (int64, error) {
	if input.OverflowPolicy == "" {
		input.OverflowPolicy = "reject"
	}
	if input.PeriodType == "" {
		input.PeriodType = "monthly"
	}
	if input.Tier == "" {
		input.Tier = "standard"
	}
	if err := validatePlanVersionInput(input); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO plan_versions(plan_id,version_no,billing_mode,tier,price_cny_micro,period_type,validity_days,base_credits,balance_credits,
			overflow_policy,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,reason,created_by)
		VALUES($1,(SELECT COALESCE(MAX(version_no),0)+1 FROM plan_versions WHERE plan_id=$1),
		       $2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING id`,
		input.PlanID, input.BillingMode, input.Tier, input.PriceCNYMicro, input.PeriodType, input.ValidityDays,
		input.BaseCredits, input.BalanceCredits,
		input.OverflowPolicy, input.RateLimitTPS, input.RateLimitRPM, input.RateLimitTPM, input.Concurrency,
		input.Reason, input.CreatedBy).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, model := range input.Models {
		if _, err := tx.ExecContext(ctx, `INSERT INTO plan_version_models(plan_version_id,model) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, model); err != nil {
			return 0, err
		}
	}
	for _, seat := range input.SeatTemplates {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO plan_version_seat_templates(plan_version_id,seat_type,scene_ratio_selector,five_hour_credits,
				weekly_credits,monthly_credits,rate_limit_tps,rate_limit_rpm,rate_limit_tpm,concurrency_limit,overflow_policy)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (plan_version_id,seat_type) DO UPDATE SET scene_ratio_selector=EXCLUDED.scene_ratio_selector,
				five_hour_credits=EXCLUDED.five_hour_credits,weekly_credits=EXCLUDED.weekly_credits,
				monthly_credits=EXCLUDED.monthly_credits,rate_limit_tps=EXCLUDED.rate_limit_tps,
				rate_limit_rpm=EXCLUDED.rate_limit_rpm,rate_limit_tpm=EXCLUDED.rate_limit_tpm,
				concurrency_limit=EXCLUDED.concurrency_limit,overflow_policy=EXCLUDED.overflow_policy`,
			id, seat.SeatType, seat.SceneRatioSelector, seat.FiveHourCredits, seat.WeeklyCredits, seat.MonthlyCredits,
			seat.RateLimitTPS, seat.RateLimitRPM, seat.RateLimitTPM, seat.ConcurrencyLimit, seat.OverflowPolicy); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// validatePlanVersionInput enforces the entitlement shape of the three product
// billing modes while keeping legacy mechanism modes permissive.
func validatePlanVersionInput(input PlanVersionInput) error {
	switch input.BillingMode {
	case "api":
		if input.BaseCredits != 0 {
			return fmt.Errorf("api mode must not define periodic base credits")
		}
		if input.OverflowPolicy != "reject" {
			return fmt.Errorf("api mode overflow policy must be reject")
		}
		for _, seat := range input.SeatTemplates {
			if seat.FiveHourCredits != 0 || seat.WeeklyCredits != 0 || seat.MonthlyCredits != 0 {
				return fmt.Errorf("api mode must not define seat entitlement credits")
			}
		}
	case "coding_plan":
		hasCodingSeat := false
		for _, seat := range input.SeatTemplates {
			if seat.SeatType == "coding_plan" {
				hasCodingSeat = true
				if seat.FiveHourCredits <= 0 && seat.WeeklyCredits <= 0 && seat.MonthlyCredits <= 0 {
					return fmt.Errorf("coding_plan seat template requires at least one periodic credit window")
				}
			}
		}
		if !hasCodingSeat && input.BaseCredits <= 0 {
			return fmt.Errorf("coding_plan requires a coding_plan seat template or organization base credits")
		}
	case "token_plan":
		hasTokenSeat := false
		for _, seat := range input.SeatTemplates {
			if seat.SeatType == "token_plan" {
				hasTokenSeat = true
				if seat.MonthlyCredits <= 0 {
					return fmt.Errorf("token_plan seat template requires monthly credits")
				}
			}
		}
		if !hasTokenSeat {
			return fmt.Errorf("token_plan requires a token_plan seat template")
		}
	}
	return nil
}

func (s *Store) getPlanVersion(ctx context.Context, id int64) (PlanVersion, error) {
	items, err := s.ListPlanVersionsByID(ctx, id)
	if err != nil {
		return PlanVersion{}, err
	}
	if len(items) == 0 {
		return PlanVersion{}, sql.ErrNoRows
	}
	return items[0], nil
}

func (s *Store) ListPlanVersionsByID(ctx context.Context, id int64) ([]PlanVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pv.id,pv.plan_id,p.code,p.name,pv.version_no,pv.billing_mode,pv.tier,pv.price_cny_micro,pv.period_type,pv.validity_days,
		       pv.base_credits,pv.balance_credits,pv.overflow_policy,pv.rate_limit_tps,pv.rate_limit_rpm,
		       pv.rate_limit_tpm,pv.concurrency_limit,pv.status,pv.created_by,COALESCE(c.display_name,''),
		       pv.approved_by,COALESCE(a.display_name,''),pv.reason,pv.created_at
		FROM plan_versions pv
		JOIN plans p ON p.id=pv.plan_id
		LEFT JOIN internal_users c ON c.id=pv.created_by
		LEFT JOIN internal_users a ON a.id=pv.approved_by
		WHERE pv.id=$1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PlanVersion{}
	for rows.Next() {
		item := PlanVersion{Models: []string{}, SeatTemplates: []PlanVersionSeatTemplate{}}
		var validity sql.NullInt64
		if err := rows.Scan(&item.ID, &item.PlanID, &item.PlanCode, &item.PlanName, &item.VersionNo,
			&item.BillingMode, &item.Tier, &item.PriceCNYMicro, &item.PeriodType, &validity, &item.BaseCredits, &item.BalanceCredits,
			&item.OverflowPolicy, &item.RateLimitTPS, &item.RateLimitRPM, &item.RateLimitTPM, &item.Concurrency,
			&item.Status, &item.CreatedBy, &item.CreatedByName, &item.ApprovedBy, &item.ApprovedByName,
			&item.Reason, &item.CreatedAt); err != nil {
			return nil, err
		}
		if validity.Valid {
			value := validity.Int64
			item.ValidityDays = &value
		}
		item.PriceCNY = pricing.CNYFromMicroYuan(item.PriceCNYMicro)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillPlanVersionDetails(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ApprovePlanVersion(ctx context.Context, versionID, approverID int64) (PlanVersion, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE plan_versions SET status='approved',approved_by=$2
		WHERE id=$1 AND status='draft' AND (created_by IS NULL OR created_by<>$2)`, versionID, approverID)
	if err != nil {
		return PlanVersion{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return PlanVersion{}, sql.ErrNoRows
	}
	return s.getPlanVersion(ctx, versionID)
}

func (s *Store) PublishPlanVersion(ctx context.Context, versionID int64) (PlanVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlanVersion{}, err
	}
	defer tx.Rollback()
	var planID int64
	if err := tx.QueryRowContext(ctx, `
		UPDATE plan_versions SET status='active'
		WHERE id=$1 AND status='approved'
		RETURNING plan_id`, versionID).Scan(&planID); err != nil {
		return PlanVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plan_versions SET status='retired' WHERE plan_id=$1 AND status='active' AND id<>$2`, planID, versionID); err != nil {
		return PlanVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plans SET current_version_no=(SELECT version_no FROM plan_versions WHERE id=$2) WHERE id=$1`, planID, versionID); err != nil {
		return PlanVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlanVersion{}, err
	}
	return s.getPlanVersion(ctx, versionID)
}

func (s *Store) DisablePlan(ctx context.Context, planID int64) (PlanShell, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlanShell{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE plans SET status='disabled' WHERE id=$1 AND status='active'`, planID); err != nil {
		return PlanShell{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plan_versions SET status='retired' WHERE plan_id=$1 AND status IN ('draft','approved','active')`, planID); err != nil {
		return PlanShell{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlanShell{}, err
	}
	return s.getPlanShell(ctx, planID)
}

func (s *Store) getPlanShell(ctx context.Context, planID int64) (PlanShell, error) {
	item := PlanShell{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id,code,name,description,billing_mode,tier,status,current_version_no,created_at
		FROM plans WHERE id=$1`, planID).
		Scan(&item.ID, &item.Code, &item.Name, &item.Description, &item.BillingMode, &item.Tier, &item.Status, &item.CurrentVersion, &item.CreatedAt)
	return item, err
}
