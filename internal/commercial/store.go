package commercial

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"time"
)

type Store struct{ db *sql.DB }

func NewStore(database *sql.DB) *Store { return &Store{db: database} }

// Overview reads the customer entitlement view from the canonical quota_accounts ledger:
// seat credits (Coding Plan / Token Plan windows) plus the CNY cash balance for API mode.
func (s *Store) Overview(ctx context.Context, userID int64) (Overview, error) {
	overview := Overview{Entitlements: []Entitlement{}, Boosters: []Booster{}, Seats: []Seat{}}

	rows, err := s.db.QueryContext(ctx, `
		SELECT q.period_type,q.period_start,q.reset_at,q.total_micro_credits,q.remaining_micro_credits
		FROM quota_accounts q
		JOIN seats st ON st.id=q.owner_id
		WHERE q.owner_type='seat' AND st.user_id=$1 AND q.unit='credit' AND q.status='active'
		  AND q.effective_at<=now() AND (q.expire_at IS NULL OR q.expire_at>now())
		ORDER BY q.priority,q.reset_at NULLS LAST`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		item := Entitlement{}
		if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt,
			&item.TotalCredits, &item.RemainingCredits); err != nil {
			return overview, err
		}
		item.TotalCredits /= 1_000_000
		item.RemainingCredits /= 1_000_000
		overview.Entitlements = append(overview.Entitlements, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `
		SELECT q.period_type,q.period_start,q.reset_at,q.total_micro_credits,q.remaining_micro_credits
		FROM quota_accounts q
		JOIN seat_bindings sb ON sb.seat_id=q.owner_id
		JOIN org_users ou ON ou.org_id=sb.org_id AND ou.user_id=$1
		WHERE q.owner_type='seat' AND q.unit='credit' AND q.status='active'
		  AND q.effective_at<=now() AND (q.expire_at IS NULL OR q.expire_at>now())
		ORDER BY q.priority,q.reset_at NULLS LAST`, userID)
	if err != nil {
		return overview, err
	}
	for rows.Next() {
		item := Entitlement{}
		if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt,
			&item.TotalCredits, &item.RemainingCredits); err != nil {
			return overview, err
		}
		item.TotalCredits /= 1_000_000
		item.RemainingCredits /= 1_000_000
		overview.Entitlements = append(overview.Entitlements, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `
		SELECT id,seat_key,status,bound_at FROM seats WHERE user_id=$1 AND status='active' ORDER BY id`, userID)
	if err != nil {
		return overview, err
	}
	for rows.Next() {
		seat := Seat{Quotas: []Entitlement{}}
		if err := rows.Scan(&seat.ID, &seat.SeatKey, &seat.Status, &seat.BoundAt); err != nil {
			return overview, err
		}
		overview.Seats = append(overview.Seats, seat)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(remaining_micro_credits-frozen_micro_credits),0)
		FROM quota_accounts
		WHERE owner_type='user' AND owner_id=$1 AND unit='cny' AND status='active'`, userID).
		Scan(&overview.Balance); err != nil && err != sql.ErrNoRows {
		return overview, err
	}
	overview.Available = overview.Balance
	for _, item := range overview.Entitlements {
		overview.Available += item.RemainingCredits
	}
	for _, seat := range overview.Seats {
		_ = seat
	}
	if overview.Available < 1000000 {
		overview.Warning = "可用额度不足"
	}
	return overview, nil
}

// ResetPeriods rolls expired period ledgers forward: an account whose window
// ended is expired and replaced by a fresh window of the same size, keeping
// source identity, owner and overflow policy.
func (s *Store) ResetPeriods(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT id,org_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
		       total_micro_credits,overflow_policy,priority,reset_at,expire_at
		FROM quota_accounts
		WHERE status='active' AND period_type IN ('five_hour','weekly','monthly','quarterly','yearly')
		  AND reset_at IS NOT NULL AND reset_at<=now()
		FOR UPDATE`)
	if err != nil {
		return 0, err
	}
	type expiredAccount struct {
		orgID, ownerID                      sql.NullInt64
		id, ownerType, sourceType, sourceID int64
		ownerTypeText, sourceTypeText       string
		sourceIDText, periodType, periodKey string
		total, priority                     int64
		overflow                            string
		resetAt, expireAt                   sql.NullTime
	}
	accounts := []expiredAccount{}
	for rows.Next() {
		item := expiredAccount{}
		if err := rows.Scan(&item.id, &item.orgID, &item.ownerTypeText, &item.ownerID,
			&item.sourceTypeText, &item.sourceIDText, &item.periodType, &item.periodKey,
			&item.total, &item.overflow, &item.priority, &item.resetAt, &item.expireAt); err != nil {
			rows.Close()
			return 0, err
		}
		accounts = append(accounts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	resetCount := 0
	for _, account := range accounts {
		if _, err := tx.ExecContext(ctx, `UPDATE quota_accounts SET status='expired',updated_at=now() WHERE id=$1`, account.id); err != nil {
			return 0, err
		}
		nextKey, nextReset := nextPeriodWindow(account.periodType, account.resetAt.Time)
		if account.expireAt.Valid && account.expireAt.Time.Before(nextReset) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quota_accounts(org_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
				total_micro_credits,remaining_micro_credits,overflow_policy,priority,status,unit,reset_at,effective_at,expire_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10,'active','credit',$11,now(),$12)
			ON CONFLICT (org_id,owner_type,owner_id,source_type,source_id,period_key) DO NOTHING`,
			account.orgID, account.ownerTypeText, account.ownerID,
			account.sourceTypeText, account.sourceIDText, account.periodType, nextKey,
			account.total, account.overflow, account.priority, nextReset, account.expireAt); err != nil {
			return 0, err
		}
		resetCount++
	}
	return resetCount, tx.Commit()
}

func nextPeriodWindow(periodType string, previousReset time.Time) (string, time.Time) {
	switch periodType {
	case "five_hour":
		return "five_hour:" + previousReset.Add(5*time.Hour).Format("200601021504"), previousReset.Add(5 * time.Hour)
	case "weekly":
		next := previousReset.Add(7 * 24 * time.Hour)
		return "weekly:" + next.Format("20060102"), next
	case "quarterly":
		next := previousReset.AddDate(0, 3, 0)
		return "quarterly:" + next.Format("200601"), next
	case "yearly":
		next := previousReset.AddDate(1, 0, 0)
		return "yearly:" + next.Format("2006"), next
	default:
		next := previousReset.AddDate(0, 1, 0)
		return "monthly:" + next.Format("200601"), next
	}
}

// ConsolePlanOverview assembles the user console plan context for one member:
// the org's active subscription of the requested type, the member's seat,
// allocation stats and the member's live credit windows.
func (s *Store) ConsolePlanOverview(ctx context.Context, userID int64, planType string) (*ConsolePlanOverview, error) {
	if planType != "coding_plan" && planType != "token_plan" {
		return nil, fmt.Errorf("plan_type must be coding_plan or token_plan")
	}
	table := "org_coding_plan_subscriptions"
	seatType := planType
	if planType == "token_plan" {
		table = "org_token_plan_subscriptions"
	}
	overview := &ConsolePlanOverview{PlanType: planType, Windows: []ConsolePlanWindow{}}

	var orgID int64
	err := s.db.QueryRowContext(ctx, `
		SELECT org_id FROM org_users WHERE user_id=$1 ORDER BY org_id LIMIT 1`, userID).Scan(&orgID)
	if err == sql.ErrNoRows {
		return overview, nil
	}
	if err != nil {
		return nil, err
	}
	overview.OrganizationID = orgID
	_ = s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM org_users WHERE org_id=$1 AND user_id=$2 AND role='admin'), (
		    SELECT o.name FROM organizations o WHERE o.id=$1)`, orgID, userID).
		Scan(&overview.IsOrgAdmin, &overview.OrgName)

	sub := &PlanSubscriptionVM{}
	var subID, planID, planVersionID sql.NullInt64
	var expiresAt sql.NullTime
	err = s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT sub.id,sub.plan_id,sub.plan_version_id,COALESCE(p.name,sub.tier||' 套餐'),sub.tier,sub.status,sub.seat_count,sub.expires_at
		FROM %s sub LEFT JOIN plans p ON p.id=sub.plan_id
		WHERE sub.org_id=$1 AND sub.status='active'
		ORDER BY sub.id DESC LIMIT 1`, table), orgID).
		Scan(&subID, &planID, &planVersionID, &sub.Name, &sub.Tier, &sub.Status, &overview.TotalSeats, &expiresAt)
	if err == nil {
		if expiresAt.Valid {
			v := expiresAt.Time
			sub.ExpiresAt = &v
		}
		overview.Subscription = sub
	} else if err != sql.ErrNoRows {
		return nil, err
	}

	// Member's own seat in this org for the plan type.
	seat := &MySeatVM{}
	err = s.db.QueryRowContext(ctx, `
		SELECT id,seat_key,seat_type,status FROM seats
		WHERE org_id=$1 AND user_id=$2 AND seat_type=$3 AND status='active'
		ORDER BY id DESC LIMIT 1`, orgID, userID, seatType).
		Scan(&seat.SeatID, &seat.SeatKey, &seat.SeatType, &seat.Status)
	if err == nil {
		overview.MySeat = seat
	} else if err != sql.ErrNoRows {
		return nil, err
	}

	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM seats WHERE org_id=$1 AND seat_type=$2 AND status='active'`,
		orgID, seatType).Scan(&overview.AllocatedSeats); err != nil {
		return nil, err
	}

	// Live credit windows: my seat buckets first, fallback to user-level buckets.
	rows, err := s.db.QueryContext(ctx, `
		SELECT period_type,total_micro_credits,remaining_micro_credits,reset_at
		FROM quota_accounts
		WHERE unit='credit' AND status='active'
		  AND ((owner_type='seat' AND owner_id=$1) OR (owner_type='user' AND owner_id=$2))
		ORDER BY priority,period_type`, seatOrNull(seat), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		window := ConsolePlanWindow{}
		var resetAt sql.NullTime
		if err := rows.Scan(&window.PeriodType, &window.TotalMicro, &window.RemainingMicro, &resetAt); err != nil {
			return nil, err
		}
		if resetAt.Valid {
			v := resetAt.Time
			window.ResetAt = &v
		}
		overview.Windows = append(overview.Windows, window)
	}
	return overview, rows.Err()
}

func seatOrNull(seat *MySeatVM) any {
	if seat == nil {
		return int64(-1)
	}
	return seat.SeatID
}

// TeamUsageReport aggregates org-scoped usage for the user console team tab.
// Only accessible to organization admins; the store returns isOrgAdmin=false
// when the caller administers no organization.
func (s *Store) TeamUsage(ctx context.Context, userID int64, planType, rangeName string) (*TeamUsageReport, error) {
	report := &TeamUsageReport{Range: rangeName, IsOrgAdmin: false}

	var orgID int64
	err := s.db.QueryRowContext(ctx, `
		SELECT m.org_id,o.name FROM org_users m JOIN organizations o ON o.id=m.org_id
		WHERE m.user_id=$1 AND m.role='admin' ORDER BY m.org_id LIMIT 1`, userID).
		Scan(&orgID, &report.OrgName)
	if err == sql.ErrNoRows {
		return report, nil
	}
	if err != nil {
		return nil, err
	}
	report.IsOrgAdmin = true

	now := time.Now()
	var since time.Time
	switch rangeName {
	case "day":
		since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	case "30d":
		since = now.AddDate(0, 0, -30)
	default:
		rangeName = "7d"
		since = now.AddDate(0, 0, -7)
	}
	until := now
	window := until.Sub(since)
	prevSince := since.Add(-window)
	report.From = since.Format(time.RFC3339)
	report.To = until.Format(time.RFC3339)

	const metricsSQL = `
		SELECT COALESCE(SUM(cost_credits_micro),0), COALESCE(SUM(total_tokens),0),
		       COALESCE(SUM(cached_tokens)::numeric / NULLIF(SUM(prompt_tokens),0), 0),
		       COALESCE((SUM(total_tokens) FILTER (
		           WHERE EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') < 9
		              OR EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') >= 18))::numeric
		             / NULLIF(SUM(total_tokens), 0), 0)
		FROM request_logs ur
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= $2 AND ur.created_at < $3`
	if err := s.db.QueryRowContext(ctx, metricsSQL, orgID, since, until).
		Scan(&report.Current.CreditsTotal, &report.Current.TokensTotal, &report.Current.CacheHitRate, &report.Current.LowPeakRatio); err != nil {
		return nil, err
	}
	var prevTokens int64
	if err := s.db.QueryRowContext(ctx, metricsSQL, orgID, prevSince, since).
		Scan(new(int64), &prevTokens, new(float64), new(float64)); err != nil {
		return nil, err
	}
	_ = prevTokens

	days := MathMaxInt(1, int(math.Ceil(window.Hours()/24)))
	report.Current.CreditsDailyAvg = report.Current.CreditsTotal / int64(days)

	// Per-day totals + model breakdown for the stacked chart.
	rows, err := s.db.QueryContext(ctx, `
		SELECT date_trunc('day', ur.created_at)::date::text, ur.model,
		       COALESCE(SUM(ur.cost_credits_micro),0), COALESCE(SUM(ur.total_tokens),0)
		FROM request_logs ur
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= $2 AND ur.created_at < $3
		GROUP BY 1,2 ORDER BY 1,2`, orgID, since, until)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var row TeamUsageModelDay
		if err := rows.Scan(&row.Day, &row.Model, &row.Credit, &row.Tokens); err != nil {
			rows.Close()
			return nil, err
		}
		report.ModelDays = append(report.ModelDays, row)
	}
	rows.Close()
	// Collapse into per-day totals for the axis.
	dayIndex := map[string]int{}
	for _, row := range report.ModelDays {
		if idx, ok := dayIndex[row.Day]; ok {
			report.Days[idx].Credit += row.Credit
			report.Days[idx].Tokens += row.Tokens
		} else {
			dayIndex[row.Day] = len(report.Days)
			report.Days = append(report.Days, TeamUsagePoint{Day: row.Day, Credit: row.Credit, Tokens: row.Tokens})
		}
	}

	// 365 天活跃度：每天独立活跃成员数。
	rows, err = s.db.QueryContext(ctx, `
		SELECT date_trunc('day', ur.created_at)::date::text, COUNT(DISTINCT ur.user_id)
		FROM request_logs ur
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= now()-interval '365 days'
		GROUP BY 1 ORDER BY 1`, orgID)
	if err != nil {
		return nil, err
	}
	activityByDay := map[string]int{}
	for rows.Next() {
		var day string
		var users int
		if err := rows.Scan(&day, &users); err != nil {
			rows.Close()
			return nil, err
		}
		activityByDay[day] = users
		if users > report.Activity.DailyPeak {
			report.Activity.DailyPeak = users
			report.Activity.PeakDay = day
		}
	}
	rows.Close()
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT ur.user_id) FROM request_logs ur
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= now()-interval '365 days'`, orgID).
		Scan(&report.Activity.TotalActiveUsers); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM org_users WHERE org_id=$1`, orgID).
		Scan(&report.Activity.TotalUsers); err != nil {
		return nil, err
	}
	// Fill a continuous daily series for the heatmap (365 days).
	start := now.AddDate(-1, 0, 0)
	for i := 0; i < 365; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		users := activityByDay[day]
		report.Activity.Points = append(report.Activity.Points, TeamUsagePoint{Day: day, Users: users})
	}

	// 成员排行：当期聚合 + 上期对比 + 限流命中标记。
	rows, err = s.db.QueryContext(ctx, `
		SELECT u.id,u.display_name,u.email,
		       COALESCE(SUM(ur.cost_credits_micro),0), COALESCE(SUM(ur.total_tokens),0), MAX(ur.created_at)
		FROM request_logs ur
		JOIN users u ON u.id=ur.user_id
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= $2 AND ur.created_at < $3
		GROUP BY u.id,u.display_name,u.email`, orgID, since, until)
	if err != nil {
		return nil, err
	}
	memberIndex := map[int64]int{}
	for rows.Next() {
		member := TeamUsageMember{}
		var lastActive sql.NullTime
		if err := rows.Scan(&member.UserID, &member.Name, &member.Email,
			&member.Credits, &member.Tokens, &lastActive); err != nil {
			rows.Close()
			return nil, err
		}
		if lastActive.Valid {
			v := lastActive.Time
			member.LastActive = &v
		}
		memberIndex[member.UserID] = len(report.Members)
		report.Members = append(report.Members, member)
	}
	rows.Close()

	prevByUser := map[int64]int64{}
	rows, err = s.db.QueryContext(ctx, `
		SELECT ur.user_id, COALESCE(SUM(ur.cost_credits_micro),0)
		FROM request_logs ur
		JOIN org_users om ON om.user_id=ur.user_id AND om.org_id=$1
		WHERE ur.created_at >= $2 AND ur.created_at < $3
		GROUP BY ur.user_id`, orgID, prevSince, since)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var uid, credits int64
		if err := rows.Scan(&uid, &credits); err != nil {
			rows.Close()
			return nil, err
		}
		prevByUser[uid] = credits
	}
	rows.Close()
	for i := range report.Members {
		member := &report.Members[i]
		if prev, ok := prevByUser[member.UserID]; ok && prev > 0 {
			member.TrendPercent = math.Round(float64(member.Credits-prev)/float64(prev)*1000) / 10
		} else if member.Credits > 0 {
			member.TrendPercent = 100
		}
	}

	limited := map[int64]bool{}
	rows, err = s.db.QueryContext(ctx, `
		SELECT rl.user_id FROM request_logs rl
		JOIN org_users om ON om.user_id=rl.user_id AND om.org_id=$1
		WHERE rl.error LIKE '%rate limit%' AND rl.created_at >= $2
		GROUP BY rl.user_id`, orgID, since)
	if err == nil {
		for rows.Next() {
			var uid int64
			if err := rows.Scan(&uid); err == nil {
				limited[uid] = true
			}
		}
	}
	rows.Close()
	for i := range report.Members {
		report.Members[i].RateLimited = limited[report.Members[i].UserID]
	}

	sort.Slice(report.Members, func(i, j int) bool {
		return report.Members[i].Credits > report.Members[j].Credits
	})
	return report, nil
}

func MathMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// MyUsageReport aggregates the signed-in member's own usage. Activity metrics
// are all-time; usage detail follows the selected usage-detail range.
func (s *Store) MyUsage(ctx context.Context, userID int64, rangeName string) (*MyUsageReport, error) {
	now := time.Now()
	since := now.AddDate(0, 0, -7)
	switch rangeName {
	case "day":
		since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	case "30d":
		since = now.AddDate(0, 0, -30)
	default:
		rangeName = "7d"
		since = now.AddDate(0, 0, -7)
	}
	until := now
	report := &MyUsageReport{Range: rangeName, From: since.Format(time.RFC3339), To: until.Format(time.RFC3339)}

	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(cost_credits_micro),0), COALESCE(SUM(total_tokens),0),
		       COALESCE(SUM(cached_tokens)::numeric / NULLIF(SUM(prompt_tokens),0), 0),
		       COALESCE((SUM(total_tokens) FILTER (
		           WHERE EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') < 9
		              OR EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') >= 18))::numeric
		             / NULLIF(SUM(total_tokens), 0), 0)
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success' AND ur.created_at >= $2 AND ur.created_at < $3`,
		userID, since, until).
		Scan(&report.Current.CreditsTotal, &report.Current.TokensTotal, &report.Current.CacheHitRate, &report.Current.LowPeakRatio); err != nil {
		return nil, err
	}
	window := until.Sub(since)
	days := int(math.Ceil(window.Hours() / 24))
	report.Current.CreditsDailyAvg = report.Current.CreditsTotal / int64(MathMaxInt(1, days))

	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(cost_credits_micro),0), COALESCE(SUM(total_tokens),0),
		       COALESCE(SUM(cached_tokens)::numeric / NULLIF(SUM(prompt_tokens),0), 0),
		       COALESCE((SUM(total_tokens) FILTER (
		           WHERE EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') < 9
		              OR EXTRACT(HOUR FROM ur.created_at AT TIME ZONE 'Asia/Shanghai') >= 18))::numeric
		             / NULLIF(SUM(total_tokens), 0), 0)
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success' AND ur.created_at >= $2 AND ur.created_at < $3`,
		userID, since.Add(-window), since).
		Scan(new(int64), &report.Previous.TokensTotal, &report.Previous.CacheHitRate, &report.Previous.LowPeakRatio); err != nil {
		return nil, err
	}
	report.Previous.CreditsDailyAvg = report.Previous.CreditsTotal / int64(MathMaxInt(1, days))

	rows, err := s.db.QueryContext(ctx, `
		SELECT (ur.created_at AT TIME ZONE 'Asia/Shanghai')::date::text, ur.model,
		       COALESCE(SUM(ur.cost_credits_micro),0), COALESCE(SUM(ur.total_tokens),0)
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success' AND ur.created_at >= $2 AND ur.created_at < $3
		GROUP BY 1,2 ORDER BY 1,2`, userID, since, until)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var row TeamUsageModelDay
		if err := rows.Scan(&row.Day, &row.Model, &row.Credit, &row.Tokens); err != nil {
			rows.Close()
			return nil, err
		}
		report.ModelDays = append(report.ModelDays, row)
	}
	rows.Close()
	dayIndex := map[string]int{}
	for _, row := range report.ModelDays {
		if idx, ok := dayIndex[row.Day]; ok {
			report.Days[idx].Credit += row.Credit
			report.Days[idx].Tokens += row.Tokens
		} else {
			dayIndex[row.Day] = len(report.Days)
			report.Days = append(report.Days, TeamUsagePoint{Day: row.Day, Credit: row.Credit, Tokens: row.Tokens})
		}
	}

	// All-time totals and the peak-token day. Keep the peak day deterministic
	// for ties by choosing the latest date.
	if err := s.db.QueryRowContext(ctx, `
		WITH daily AS (
		    SELECT (ur.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
		           COALESCE(SUM(ur.total_tokens),0) AS tokens
		    FROM request_logs ur
		    WHERE ur.user_id=$1 AND ur.status='success'
		    GROUP BY 1
		), totals AS (
		    SELECT COALESCE(SUM(tokens),0) AS total_tokens,
		           COALESCE(MAX(tokens),0) AS peak_tokens
		    FROM daily
		)
		SELECT t.total_tokens,t.peak_tokens,
		       COALESCE((SELECT d.day::text FROM daily d ORDER BY d.tokens DESC,d.day DESC LIMIT 1),'')
		FROM totals t`, userID).
		Scan(&report.Activity.TotalTokens, &report.Activity.PeakTokens, &report.Activity.PeakDay); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(ur.latency_ms),0)
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success'`, userID).
		Scan(&report.Activity.TotalDurationMs); err != nil {
		return nil, err
	}

	activeDays := []string{}
	rows, err = s.db.QueryContext(ctx, `
		SELECT DISTINCT (ur.created_at AT TIME ZONE 'Asia/Shanghai')::date::text
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success'
		ORDER BY 1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			rows.Close()
			return nil, err
		}
		activeDays = append(activeDays, day)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	today := now.In(shanghai).Format("2006-01-02")
	report.Activity.CurrentStreakDays, report.Activity.LongestStreakDays = usageStreaks(activeDays, today)

	// Continuous daily token series for the member heatmap.
	tokenByDay := map[string]int64{}
	rows, err = s.db.QueryContext(ctx, `
		SELECT (ur.created_at AT TIME ZONE 'Asia/Shanghai')::date::text,
		       COALESCE(SUM(ur.total_tokens),0)
		FROM request_logs ur
		WHERE ur.user_id=$1 AND ur.status='success' AND ur.created_at >= now()-interval '365 days'
		GROUP BY 1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var tokens int64
		if err := rows.Scan(&day, &tokens); err != nil {
			rows.Close()
			return nil, err
		}
		tokenByDay[day] = tokens
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	localNow := now.In(shanghai)
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, shanghai).AddDate(-1, 0, 0)
	report.Activity.Points = []TeamUsagePoint{}
	for i := 0; i < 365; i++ {
		day := start.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		report.Activity.Points = append(report.Activity.Points, TeamUsagePoint{Day: key, Tokens: tokenByDay[key]})
	}
	return report, nil
}

func usageStreaks(activeDays []string, today string) (int, int) {
	if len(activeDays) == 0 {
		return 0, 0
	}
	longest, current := 1, 0
	run := 1
	for i := 1; i < len(activeDays); i++ {
		if usageDay(activeDays[i]).Sub(usageDay(activeDays[i-1])) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
	}
	last := activeDays[len(activeDays)-1]
	if last == today || usageDay(last).Equal(usageDay(today).AddDate(0, 0, -1)) {
		current = 1
		for i := len(activeDays) - 2; i >= 0; i-- {
			if usageDay(activeDays[i+1]).Sub(usageDay(activeDays[i])) != 24*time.Hour {
				break
			}
			current++
		}
	}
	return current, longest
}

func usageDay(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02", value, time.UTC)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
