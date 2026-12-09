package governance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type OpsDashboardSummary struct {
	Requests                 int64   `json:"requests"`
	RequestsChange           float64 `json:"requests_change"`
	SuccessRate              float64 `json:"success_rate"`
	SuccessRateChange        float64 `json:"success_rate_change"`
	P95LatencyMS             float64 `json:"p95_latency_ms"`
	P95LatencyChange         float64 `json:"p95_latency_change"`
	ActiveOrganizations      int64   `json:"active_organizations"`
	ActiveOrganizationsTrend float64 `json:"active_organizations_change"`
	CreditsConsumed          float64 `json:"credits_consumed"`
	CreditsChange            float64 `json:"credits_change"`
}

type OpsSeriesPoint struct {
	Bucket       time.Time `json:"bucket"`
	Requests     int64     `json:"requests"`
	Success      int64     `json:"success"`
	Errors       int64     `json:"errors"`
	P95LatencyMS float64   `json:"p95_latency_ms"`
	Credits      float64   `json:"credits"`
}

type OpsModelMix struct {
	Model    string  `json:"model"`
	Requests int64   `json:"requests"`
	Credits  float64 `json:"credits"`
	Share    float64 `json:"share"`
}

type OpsTask struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Type      string    `json:"type"`
	Severity  string    `json:"severity"`
	Count     int64     `json:"count"`
	Href      string    `json:"href"`
	CreatedAt time.Time `json:"created_at"`
}

type OpsDashboard struct {
	Range       string              `json:"range"`
	From        time.Time           `json:"from"`
	Until       time.Time           `json:"until"`
	GeneratedAt time.Time           `json:"generated_at"`
	Summary     OpsDashboardSummary `json:"summary"`
	Series      []OpsSeriesPoint    `json:"series"`
	ModelMix    []OpsModelMix       `json:"model_mix"`
	Tasks       []OpsTask           `json:"tasks"`
}

type OpsModel struct {
	ID                             int64     `json:"id"`
	Name                           string    `json:"name"`
	Status                         string    `json:"status"`
	Version                        string    `json:"version"`
	InputPriceMicroYuanPerMillion  int64     `json:"input_price_micro_yuan_per_million"`
	OutputPriceMicroYuanPerMillion int64     `json:"output_price_micro_yuan_per_million"`
	MonthlyQuotaTokens             int64     `json:"monthly_quota_tokens"`
	MonthlyTokens                  int64     `json:"monthly_tokens"`
	Requests24H                    int64     `json:"requests_24h"`
	ErrorRate                      float64   `json:"error_rate"`
	P95LatencyMS                   float64   `json:"p95_latency_ms"`
	ChannelStatus                  string    `json:"channel_status"`
	ChannelName                    string    `json:"channel_name"`
	UpdatedAt                      time.Time `json:"updated_at"`
}

type OpsOrganization struct {
	ID                    int64     `json:"id"`
	Code                  string    `json:"code"`
	Name                  string    `json:"name"`
	Status                string    `json:"status"`
	RiskLevel             string    `json:"risk_level"`
	HealthScore           int       `json:"health_score"`
	MemberCount           int64     `json:"member_count"`
	PlanInfo              string    `json:"plan_info"`
	RemainingMicroCredits int64     `json:"remaining_micro_credits"`
	AccessRegion          string    `json:"access_region"`
	AdminEmail            string    `json:"admin_email"`
	AdminName             string    `json:"admin_name"`
	IPWhitelist           []string  `json:"ip_whitelist"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type OpsOrganizationMember struct {
	UserID       int64      `json:"user_id"`
	Email        string     `json:"email"`
	DisplayName  string     `json:"display_name"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	LastActiveAt *time.Time `json:"last_active_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type OpsUser struct {
	ID           int64      `json:"id"`
	UserType     string     `json:"user_type"`
	Email        string     `json:"email"`
	DisplayName  string     `json:"display_name"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	Organization string     `json:"organization"`
	Department   string     `json:"department"`
	LastActiveAt *time.Time `json:"last_active_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type OpsAudit struct {
	ID                int64          `json:"id"`
	ActorType         string         `json:"actor_type"`
	ActorUserID       int64          `json:"actor_user_id"`
	TargetType        string         `json:"target_type,omitempty"`
	ActorDisplayName  string         `json:"actor_display_name"`
	TargetUserID      int64          `json:"target_user_id,omitempty"`
	TargetDisplayName string         `json:"target_display_name,omitempty"`
	ResourceType      string         `json:"resource_type"`
	ResourceID        int64          `json:"resource_id,omitempty"`
	Action            string         `json:"action"`
	Detail            map[string]any `json:"detail"`
	CreatedAt         time.Time      `json:"created_at"`
}

type OpsRecentRequest struct {
	ID           int64     `json:"id"`
	RequestID    string    `json:"request_id"`
	TraceID      string    `json:"trace_id"`
	Organization string    `json:"organization"`
	Model        string    `json:"model"`
	Status       string    `json:"status"`
	TotalTokens  int64     `json:"total_tokens"`
	LatencyMS    int64     `json:"latency_ms"`
	Credits      float64   `json:"credits"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) OpsDashboard(ctx context.Context, rangeName string, from, until time.Time, bucket string) (OpsDashboard, error) {
	result := OpsDashboard{
		Range: rangeName, From: from, Until: until, GeneratedAt: time.Now().UTC(),
		Series: []OpsSeriesPoint{}, ModelMix: []OpsModelMix{}, Tasks: []OpsTask{},
	}
	current, err := s.opsSummary(ctx, from, until)
	if err != nil {
		return result, err
	}
	window := until.Sub(from)
	previous, err := s.opsSummary(ctx, from.Add(-window), from)
	if err != nil {
		return result, err
	}
	current.RequestsChange = percentChange(float64(current.Requests), float64(previous.Requests))
	current.SuccessRateChange = percentChange(current.SuccessRate, previous.SuccessRate)
	current.P95LatencyChange = percentChange(current.P95LatencyMS, previous.P95LatencyMS)
	current.ActiveOrganizationsTrend = percentChange(float64(current.ActiveOrganizations), float64(previous.ActiveOrganizations))
	current.CreditsChange = percentChange(current.CreditsConsumed, previous.CreditsConsumed)
	result.Summary = current

	if bucket != "hour" && bucket != "day" {
		bucket = "hour"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT date_trunc($1,l.created_at),COUNT(*),
			COUNT(*) FILTER (WHERE l.status='success'),
			COUNT(*) FILTER (WHERE l.status<>'success'),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY l.latency_ms),0),
			COALESCE(SUM(l.cost_credits_micro),0)::numeric/1000000
		FROM request_logs l
		WHERE l.created_at >= $2 AND l.created_at < $3
		GROUP BY 1 ORDER BY 1`, bucket, from, until)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		point := OpsSeriesPoint{}
		if err := rows.Scan(&point.Bucket, &point.Requests, &point.Success, &point.Errors, &point.P95LatencyMS, &point.Credits); err != nil {
			rows.Close()
			return result, err
		}
		result.Series = append(result.Series, point)
	}
	if err := rows.Close(); err != nil {
		return result, err
	}

	rows, err = s.db.QueryContext(ctx, `
		SELECT l.model,COUNT(*),
			COALESCE(SUM(l.cost_credits_micro),0)::numeric/1000000
		FROM request_logs l
		WHERE l.created_at >= $1 AND l.created_at < $2
		GROUP BY l.model ORDER BY 2 DESC LIMIT 8`, from, until)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		item := OpsModelMix{}
		if err := rows.Scan(&item.Model, &item.Requests, &item.Credits); err != nil {
			rows.Close()
			return result, err
		}
		if current.Requests > 0 {
			item.Share = float64(item.Requests) / float64(current.Requests)
		}
		result.ModelMix = append(result.ModelMix, item)
	}
	if err := rows.Close(); err != nil {
		return result, err
	}

	taskDefinitions := []struct {
		id, title, taskType, severity, table, where, href string
	}{
		{"price-reviews", "价格版本等待审批", "approval", "warning", "model_price_versions", "status='draft'", "/ops/finance?tab=pricing"},
		{"release-reviews", "配置版本等待审批", "release", "warning", "config_versions", "status='draft'", "/ops/audit"},
		{"reconciliation", "对账差异等待处理", "finance", "danger", "reconciliation_differences", "status='open'", "/ops/finance?tab=reconciliation"},
		{"risk", "生效中的风险处置", "risk", "danger", "risk_controls", "status='active'", "/ops/organizations"},
	}
	for _, definition := range taskDefinitions {
		var count int64
		query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", definition.table, definition.where)
		if err := s.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
			return result, err
		}
		if count > 0 {
			result.Tasks = append(result.Tasks, OpsTask{
				ID: definition.id, Title: definition.title, Type: definition.taskType,
				Severity: definition.severity, Count: count, Href: definition.href,
				CreatedAt: time.Now().UTC(),
			})
		}
	}
	return result, nil
}

func (s *Store) opsSummary(ctx context.Context, from, until time.Time) (OpsDashboardSummary, error) {
	summary := OpsDashboardSummary{}
	var successRate float64
	var successCount int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COUNT(*) FILTER (WHERE status='success'),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms),0)
		FROM request_logs
		WHERE created_at >= $1 AND created_at < $2`, from, until).
		Scan(&summary.Requests, &successCount, &summary.P95LatencyMS)
	if err != nil {
		return summary, err
	}
	if summary.Requests > 0 {
		successRate = float64(successCount) / float64(summary.Requests)
	}
	summary.SuccessRate = successRate
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT l.org_id)
		FROM request_logs l
		WHERE l.org_id IS NOT NULL AND l.created_at >= $1 AND l.created_at < $2`, from, until).
		Scan(&summary.ActiveOrganizations); err != nil {
		return summary, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(l.cost_credits_micro),0)::numeric/1000000
		FROM request_logs l
		WHERE l.created_at >= $1 AND l.created_at < $2`, from, until).
		Scan(&summary.CreditsConsumed); err != nil {
		return summary, err
	}
	return summary, nil
}

func (s *Store) OpsModels(ctx context.Context) ([]OpsModel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id,m.name,m.status,m.monthly_quota_tokens,
			COALESCE(p.input_price_micro_yuan_per_million,0),
			COALESCE(p.output_price_micro_yuan_per_million,0),
			COALESCE((SELECT 'v'||v.id FROM model_price_versions v WHERE v.model=m.name AND v.status='active' ORDER BY v.published_at DESC NULLS LAST,v.id DESC LIMIT 1),'v1'),
			(SELECT COUNT(*) FROM request_logs l WHERE l.model=m.name AND l.created_at>=now()-interval '24 hours'),
			(SELECT COALESCE(SUM(l.total_tokens),0) FROM request_logs l WHERE l.model=m.name AND l.created_at>=date_trunc('month',now())),
			COALESCE((SELECT AVG(l.latency_ms) FROM request_logs l WHERE l.model=m.name AND l.created_at>=now()-interval '24 hours'),0),
			COALESCE((SELECT COUNT(*) FILTER (WHERE l.status<>'success')::numeric/NULLIF(COUNT(*),0) FROM request_logs l WHERE l.model=m.name AND l.created_at>=now()-interval '24 hours'),0),
			COALESCE((SELECT c.status FROM routing_rules r JOIN channels c ON c.id=r.channel_id WHERE r.model=m.name ORDER BY r.enabled DESC,r.id DESC LIMIT 1),'disabled'),
			COALESCE((SELECT c.name FROM routing_rules r JOIN channels c ON c.id=r.channel_id WHERE r.model=m.name ORDER BY r.enabled DESC,r.id DESC LIMIT 1),'未配置渠道'),
			COALESCE((SELECT v.published_at FROM model_price_versions v WHERE v.model=m.name AND v.status='active' ORDER BY v.published_at DESC NULLS LAST LIMIT 1),m.created_at)
		FROM models m
		LEFT JOIN model_price_versions p ON p.model=m.name AND p.status='active'
		ORDER BY m.status DESC,m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsModel{}
	for rows.Next() {
		item := OpsModel{}
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Status, &item.MonthlyQuotaTokens,
			&item.InputPriceMicroYuanPerMillion, &item.OutputPriceMicroYuanPerMillion, &item.Version,
			&item.Requests24H, &item.MonthlyTokens, &item.P95LatencyMS, &item.ErrorRate,
			&item.ChannelStatus, &item.ChannelName, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) UpdateModelStatus(ctx context.Context, name, status string) (OpsModel, error) {
	if status != "active" && status != "disabled" {
		return OpsModel{}, errors.New("invalid model status")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE models SET status=$2 WHERE name=$1`, name, status)
	if err != nil {
		return OpsModel{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return OpsModel{}, sql.ErrNoRows
	}
	items, err := s.OpsModels(ctx)
	if err != nil {
		return OpsModel{}, err
	}
	for _, item := range items {
		if item.Name == name {
			return item, nil
		}
	}
	return OpsModel{}, sql.ErrNoRows
}

func (s *Store) OpsOrganizations(ctx context.Context) ([]OpsOrganization, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id,o.code,o.name,o.status,o.risk_level,o.health_score,
		       COUNT(DISTINCT m.user_id),
		       COALESCE((SELECT 'Coding Plan · '||cs.tier FROM org_coding_plan_subscriptions cs
		                 WHERE cs.org_id=o.id AND cs.status='active' ORDER BY cs.id DESC LIMIT 1),
		                (SELECT 'Token Plan · '||ts.tier FROM org_token_plan_subscriptions ts
		                 WHERE ts.org_id=o.id AND ts.status='active' ORDER BY ts.id DESC LIMIT 1),
		                ''),
		       COALESCE((SELECT SUM(qa.remaining_micro_credits) FROM quota_accounts qa
		                 WHERE qa.org_id=o.id AND qa.owner_type='org' AND qa.status='active'),0),
		       COALESCE((SELECT a.access_region FROM org_access_rules a
		                 WHERE a.org_id=o.id AND a.enabled=true ORDER BY a.id LIMIT 1),'*'),
		       COALESCE((SELECT u.email FROM org_users m JOIN users u ON u.id=m.user_id
		                 WHERE m.org_id=o.id AND m.role='admin' LIMIT 1),''),
		       COALESCE((SELECT u.display_name FROM org_users m JOIN users u ON u.id=m.user_id
		                 WHERE m.org_id=o.id AND m.role='admin' LIMIT 1),''),
		       COALESCE((SELECT os.ip_whitelist FROM org_settings os WHERE os.org_id=o.id),''),
		       o.created_at,o.updated_at
		FROM organizations o
		LEFT JOIN org_users m ON m.org_id=o.id
		GROUP BY o.id
		ORDER BY o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsOrganization{}
	for rows.Next() {
		item := OpsOrganization{}
		var ipWhitelist string
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Status, &item.RiskLevel,
			&item.HealthScore, &item.MemberCount, &item.PlanInfo,
			&item.RemainingMicroCredits, &item.AccessRegion, &item.AdminEmail, &item.AdminName,
			&ipWhitelist, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.IPWhitelist = []string{}
		for _, cidr := range strings.Split(ipWhitelist, ",") {
			if value := strings.TrimSpace(cidr); value != "" {
				item.IPWhitelist = append(item.IPWhitelist, value)
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OpsOrganizationMembers(ctx context.Context, orgID int64) ([]OpsOrganizationMember, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.user_id,u.email,u.display_name,m.role,u.status,
		       (SELECT MAX(r.created_at) FROM request_logs r WHERE r.user_id=u.id),m.created_at
		FROM org_users m
		JOIN users u ON u.id=m.user_id
		WHERE m.org_id=$1
		ORDER BY m.role='admin' DESC,m.created_at,u.id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsOrganizationMember{}
	for rows.Next() {
		item := OpsOrganizationMember{}
		if err := rows.Scan(&item.UserID, &item.Email, &item.DisplayName, &item.Role, &item.Status,
			&item.LastActiveAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OpsUsers(ctx context.Context) ([]OpsUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id,'external',u.email,u.display_name,'user',u.status,
			COALESCE((
				SELECT string_agg(o.name || ' (' || CASE m.role WHEN 'admin' THEN '管理员' ELSE '成员' END || ')', ', ')
				FROM org_users m JOIN organizations o ON o.id=m.org_id
				WHERE m.user_id=u.id
			),'个人'),
			COALESCE((
				SELECT string_agg(m.role, ', ')
				FROM org_users m
				WHERE m.user_id=u.id
			),'个人'),
			(SELECT MAX(l.created_at) FROM request_logs l WHERE l.user_id=u.id),
			u.created_at
		FROM users u
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsUser{}
	for rows.Next() {
		item := OpsUser{}
		if err := rows.Scan(
			&item.ID, &item.UserType, &item.Email, &item.DisplayName, &item.Role, &item.Status,
			&item.Organization, &item.Department, &item.LastActiveAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OpsInternalUsers(ctx context.Context) ([]OpsUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id,'internal',u.email,u.display_name,u.role,u.status,
			'平台内部','运营团队',
			(SELECT MAX(s.created_at) FROM internal_sessions s WHERE s.internal_user_id=u.id),
			u.created_at
		FROM internal_users u
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsUser{}
	for rows.Next() {
		item := OpsUser{}
		if err := rows.Scan(
			&item.ID, &item.UserType, &item.Email, &item.DisplayName, &item.Role, &item.Status,
			&item.Organization, &item.Department, &item.LastActiveAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) UpdateInternalUserRole(ctx context.Context, userID int64, role string) error {
	valid := map[string]bool{
		"ops_super_admin": true, "ops_admin": true, "ops_finance_admin": true,
	}
	if !valid[role] {
		return errors.New("invalid internal role")
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE internal_users SET role=$2 WHERE id=$1`, userID, role)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) BulkUpdateOpsUserStatus(ctx context.Context, userIDs []int64, status string) (int64, error) {
	if status != "active" && status != "suspended" {
		return 0, errors.New("invalid user status")
	}
	if len(userIDs) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var changed int64
	for _, userID := range userIDs {
		result, err := tx.ExecContext(ctx, `UPDATE users SET status=$2 WHERE id=$1`, userID, status)
		if err != nil {
			return 0, err
		}
		affected, _ := result.RowsAffected()
		changed += affected
	}
	return changed, tx.Commit()
}

func (s *Store) OpsAudits(ctx context.Context, limit int) ([]OpsAudit, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id,a.actor_type,a.actor_user_id,COALESCE(actor.display_name,internal_actor.display_name,''),
			COALESCE(a.target_type,''),COALESCE(a.target_user_id,0),COALESCE(target.display_name,internal_target.display_name,''),
			a.resource_type,COALESCE(a.resource_id,0),a.action,a.detail,a.created_at
		FROM operation_audits a
		LEFT JOIN users actor ON a.actor_type='external' AND actor.id=a.actor_user_id
		LEFT JOIN internal_users internal_actor ON a.actor_type='internal' AND internal_actor.id=a.actor_user_id
		LEFT JOIN users target ON a.target_type='external' AND target.id=a.target_user_id
		LEFT JOIN internal_users internal_target ON a.target_type='internal' AND internal_target.id=a.target_user_id
		ORDER BY a.created_at DESC,a.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsAudit{}
	for rows.Next() {
		item := OpsAudit{}
		var detail []byte
		if err := rows.Scan(
			&item.ID, &item.ActorType, &item.ActorUserID, &item.ActorDisplayName,
			&item.TargetType, &item.TargetUserID, &item.TargetDisplayName,
			&item.ResourceType, &item.ResourceID, &item.Action, &detail, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Detail = map[string]any{}
		if len(detail) > 0 {
			if err := json.Unmarshal(detail, &item.Detail); err != nil {
				return nil, err
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OpsRecentRequests(ctx context.Context, limit int) ([]OpsRecentRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id,l.request_id,l.trace_id,COALESCE(o.name,'个人 · '||u.display_name),
			l.model,l.status,l.total_tokens,l.latency_ms,
			(COALESCE(l.cost_credits_micro,0)::numeric/1000000),
			l.created_at
		FROM request_logs l
		JOIN users u ON u.id=l.user_id
		LEFT JOIN organizations o ON o.id=l.org_id
		ORDER BY l.created_at DESC,l.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OpsRecentRequest{}
	for rows.Next() {
		item := OpsRecentRequest{}
		if err := rows.Scan(
			&item.ID, &item.RequestID, &item.TraceID, &item.Organization,
			&item.Model, &item.Status, &item.TotalTokens, &item.LatencyMS,
			&item.Credits, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func percentChange(current, previous float64) float64 {
	if previous == 0 {
		if current == 0 {
			return 0
		}
		return 1
	}
	value := (current - previous) / math.Abs(previous)
	if math.Abs(value) > 9.99 {
		return math.Copysign(9.99, value)
	}
	return value
}

// SetOrgIPWhitelist stores the customer's allowed source addresses in
// org_settings as a comma separated list. Empty slice clears the list.
func (s *Store) SetOrgIPWhitelist(ctx context.Context, orgID int64, cidrs []string) error {
	cleaned := []string{}
	for _, cidr := range cidrs {
		if value := strings.TrimSpace(cidr); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO org_settings(org_id,ip_whitelist) VALUES($1,$2)
		ON CONFLICT (org_id) DO UPDATE SET ip_whitelist=EXCLUDED.ip_whitelist,updated_at=now()`,
		orgID, strings.Join(cleaned, ","))
	return err
}

// SetOrgAdminByEmail promotes (or onboards) the user with the given email to
// the organization's single administrator slot.
func (s *Store) SetOrgAdminByEmail(ctx context.Context, orgID int64, email string) (OrgAdmin, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrgAdmin{}, err
	}
	defer tx.Rollback()
	var userID int64
	var displayName string
	if err := tx.QueryRowContext(ctx, `SELECT id,display_name FROM users WHERE lower(email)=lower($1) AND status='active'`, strings.TrimSpace(email)).
		Scan(&userID, &displayName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrgAdmin{}, fmt.Errorf("user with email %s not found", email)
		}
		return OrgAdmin{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_users(org_id,user_id,role) VALUES($1,$2,'member') ON CONFLICT (org_id,user_id) DO NOTHING`, orgID, userID); err != nil {
		return OrgAdmin{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_users SET role='member' WHERE org_id=$1 AND role='admin'`, orgID); err != nil {
		return OrgAdmin{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_users SET role='admin' WHERE org_id=$1 AND user_id=$2`, orgID, userID); err != nil {
		return OrgAdmin{}, err
	}
	if err := tx.Commit(); err != nil {
		return OrgAdmin{}, err
	}
	return OrgAdmin{OrgID: orgID, UserID: userID, Email: strings.TrimSpace(email), DisplayName: displayName}, nil
}

type OrgAdmin struct {
	OrgID       int64  `json:"org_id"`
	UserID      int64  `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}
