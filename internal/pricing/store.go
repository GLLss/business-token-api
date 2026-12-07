package pricing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

var ErrPriceUnavailable = errors.New("model price unavailable")

func (s *Store) Price(ctx context.Context, model string, priceVersionID int64) (Price, error) {
	p := Price{Model: model, Version: "model-price-v1"}
	err := s.db.QueryRowContext(ctx, `
		SELECT id,input_price_micro_yuan_per_million,output_price_micro_yuan_per_million,
		       cache_read_price_micro_yuan_per_million,cache_write_price_micro_yuan_per_million,
		       input_credit_coeff_micro,cached_input_credit_coeff_micro,output_credit_coeff_micro
		FROM model_price_versions
		WHERE model=$1 AND status='active' AND ($2=0 OR id=$2)`, model, priceVersionID).
		Scan(&p.ID, &p.InputPriceMicroYuanPerMillion, &p.OutputPriceMicroYuanPerMillion,
			&p.CacheReadPriceMicroYuanPerMillion, &p.CacheWritePriceMicroYuanPerMillion,
			&p.InputCoeffMicro, &p.CachedInputCoeffMicro, &p.OutputCoeffMicro)
	if err != nil {
		return Price{}, fmt.Errorf("%w: %v", ErrPriceUnavailable, err)
	}
	p.Version = fmt.Sprintf("model:%s:v%d", model, p.ID)
	return p, nil
}

func (s *Store) Ratios(ctx context.Context, orgID int64, model, planSelector, seatSelector, scene string) ([]Ratio, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT version,scope_type,selector,ratio_micro
		FROM ratio_versions
		WHERE status='active' AND effective_at<=now() AND (expires_at IS NULL OR expires_at>now())
		  AND (org_id IS NULL OR org_id=$1)
		  AND ((scope_type='global' AND selector='*')
		    OR (scope_type='model' AND selector=$2)
		    OR (scope_type='org' AND org_id=$1)
		    OR (scope_type='plan' AND selector=$3)
		    OR (scope_type='seat' AND selector=$4)
		    OR (scope_type='scene' AND selector=$5))
		ORDER BY CASE scope_type WHEN 'global' THEN 1 WHEN 'model' THEN 2 WHEN 'org' THEN 3
		                      WHEN 'plan' THEN 4 WHEN 'seat' THEN 5 WHEN 'scene' THEN 6 ELSE 7 END`, orgID, model, planSelector, seatSelector, scene)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ratios := []Ratio{}
	for rows.Next() {
		item := Ratio{}
		if err := rows.Scan(&item.Version, &item.Scope, &item.Selector, &item.RatioMicro); err != nil {
			return nil, err
		}
		ratios = append(ratios, item)
	}
	return ratios, rows.Err()
}

type TestStore struct{}

func NewTestStore() TestStore { return TestStore{} }

func (s TestStore) Price(_ context.Context, _ string, _ int64) (Price, error) {
	return Price{Version: "test-v1", InputPriceMicroYuanPerMillion: 1_000_000, OutputPriceMicroYuanPerMillion: 1_000_000,
		InputCoeffMicro: 1_000_000, OutputCoeffMicro: 1_000_000}, nil
}

func (s TestStore) Ratios(context.Context, int64, string, string, string, string) ([]Ratio, error) {
	return nil, nil
}

func (s TestStore) ToolCoeffs(_ context.Context, _ []string) (map[string]ToolCoeff, error) {
	return map[string]ToolCoeff{}, nil
}

type SceneResolution struct {
	Scene      string `json:"scene"`
	ScheduleID int64  `json:"schedule_id,omitempty"`
	Timezone   string `json:"timezone,omitempty"`
}

type scheduleCandidate struct {
	ID          int64
	ScopeType   string
	OrgID       *int64
	Scene       string
	Timezone    string
	DaysOfWeek  []int16
	StartTime   string
	EndTime     string
	Priority    int64
	CalendarIDs []int64
}

const fallbackScene = "chat"

// ResolveScene maps a request timestamp to a scene tag using organization
// timezone, weekday windows, overnight spans and holiday calendars. Bound
// calendars make a schedule holiday-only; unbound schedules skip holidays,
// while working_day overrides restore normal weekday treatment.
func (s *Store) ResolveScene(ctx context.Context, orgID int64, at time.Time) (SceneResolution, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id,r.scope_type,r.org_id,r.scene,r.timezone,
		       array_to_string(r.days_of_week,','),r.start_time::text,r.end_time::text,r.priority,
		       COALESCE(array_to_string(array_agg(rsc.calendar_id) FILTER (WHERE rsc.calendar_id IS NOT NULL),','),'')
		FROM ratio_schedules r
		LEFT JOIN ratio_schedule_calendars rsc ON rsc.schedule_id=r.id
		WHERE r.status='active' AND r.effective_at<=$2
		  AND (r.expires_at IS NULL OR r.expires_at>$2)
		  AND ((r.scope_type='org' AND r.org_id=$1) OR r.scope_type='global')
		GROUP BY r.id
		ORDER BY r.priority ASC, CASE WHEN r.scope_type='org' THEN 0 ELSE 1 END, r.id ASC`,
		orgID, at)
	if err != nil {
		return SceneResolution{Scene: fallbackScene}, err
	}
	candidates := []scheduleCandidate{}
	for rows.Next() {
		item := scheduleCandidate{CalendarIDs: []int64{}}
		var daysText, calendarsText string
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.OrgID, &item.Scene, &item.Timezone,
			&daysText, &item.StartTime, &item.EndTime, &item.Priority, &calendarsText); err != nil {
			rows.Close()
			return SceneResolution{Scene: fallbackScene}, err
		}
		for _, value := range strings.Split(daysText, ",") {
			day, err := strconv.Atoi(value)
			if err != nil {
				continue
			}
			item.DaysOfWeek = append(item.DaysOfWeek, int16(day))
		}
		if calendarsText != "" {
			for _, value := range strings.Split(calendarsText, ",") {
				id, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					continue
				}
				item.CalendarIDs = append(item.CalendarIDs, id)
			}
		}
		candidates = append(candidates, item)
	}
	if err := rows.Err(); err != nil {
		return SceneResolution{Scene: fallbackScene}, err
	}
	rows.Close()
	if len(candidates) == 0 {
		return SceneResolution{Scene: fallbackScene}, nil
	}

	holidayRows, err := s.db.QueryContext(ctx, `
		SELECT hd.calendar_id,hd.date,hd.day_type
		FROM holiday_dates hd
		JOIN holiday_calendars hc ON hc.id=hd.calendar_id AND hc.status='active'
		WHERE hd.date BETWEEN ($1::date - 1) AND ($1::date + 1)`, at.Format("2006-01-02"))
	if err != nil {
		return SceneResolution{Scene: fallbackScene}, err
	}
	type dateInfo struct {
		calendarID int64
		dayType    string
	}
	dates := map[string][]dateInfo{}
	for holidayRows.Next() {
		var calendarID int64
		var date time.Time
		var dayType string
		if err := holidayRows.Scan(&calendarID, &date, &dayType); err != nil {
			holidayRows.Close()
			return SceneResolution{Scene: fallbackScene}, err
		}
		key := date.Format("2006-01-02")
		dates[key] = append(dates[key], dateInfo{calendarID: calendarID, dayType: dayType})
	}
	if err := holidayRows.Err(); err != nil {
		return SceneResolution{Scene: fallbackScene}, err
	}
	holidayRows.Close()

	for _, schedule := range candidates {
		location, err := time.LoadLocation(schedule.Timezone)
		if err != nil {
			location = time.UTC
		}
		local := at.In(location)
		localDate := local.Format("2006-01-02")
		infos := dates[localDate]

		workingDayOverride, holidayAny := false, false
		for _, info := range infos {
			if info.dayType == "working_day" {
				workingDayOverride = true
			}
			if info.dayType == "holiday" {
				holidayAny = true
			}
		}

		if len(schedule.CalendarIDs) > 0 {
			// Holiday-only rule: the request date must be a holiday of one of its calendars.
			boundHoliday := false
			for _, calendarID := range schedule.CalendarIDs {
				for _, info := range infos {
					if info.calendarID == calendarID && info.dayType == "holiday" {
						boundHoliday = true
					}
				}
			}
			if !boundHoliday || workingDayOverride {
				continue
			}
		} else {
			// Regular rule: skip actual holidays; makeup working days stay normal.
			if holidayAny && !workingDayOverride {
				continue
			}
			weekday := int(local.Weekday())
			dayMatched := false
			for _, day := range schedule.DaysOfWeek {
				if int(day) == weekday {
					dayMatched = true
					break
				}
			}
			if !dayMatched {
				continue
			}
		}

		startSeconds, startErr := parseClock(schedule.StartTime)
		endSeconds, endErr := parseClock(schedule.EndTime)
		if startErr != nil || endErr != nil {
			continue
		}
		currentSeconds := local.Hour()*3600 + local.Minute()*60 + local.Second()
		inWindow := startSeconds <= endSeconds
		if inWindow {
			inWindow = currentSeconds >= startSeconds && currentSeconds < endSeconds
		} else {
			inWindow = currentSeconds >= startSeconds || currentSeconds < endSeconds
		}
		if !inWindow {
			continue
		}
		return SceneResolution{Scene: schedule.Scene, ScheduleID: schedule.ID, Timezone: schedule.Timezone}, nil
	}
	return SceneResolution{Scene: fallbackScene}, nil
}

func parseClock(value string) (int, error) {
	parts := strings.SplitN(value, ":", 3)
	if len(parts) < 2 {
		return 0, fmt.Errorf("invalid clock %q", value)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, err
	}
	second := 0
	if len(parts) == 3 {
		if second, err = strconv.Atoi(parts[2]); err != nil {
			return 0, err
		}
	}
	return hour*3600 + minute*60 + second, nil
}

func (s TestStore) ResolveScene(context.Context, int64, time.Time) (SceneResolution, error) {
	return SceneResolution{Scene: fallbackScene}, nil
}

// ToolCoeffs loads active MCP tool billing configs by name.
func (s *Store) ToolCoeffs(ctx context.Context, names []string) (map[string]ToolCoeff, error) {
	if len(names) == 0 {
		return map[string]ToolCoeff{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT name,price_cny_micro_per_call,output_credit_coeff_micro
		FROM mcp_tools WHERE status='active' AND name = ANY($1)`, names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	coeffs := map[string]ToolCoeff{}
	for rows.Next() {
		item := ToolCoeff{}
		if err := rows.Scan(&item.Name, &item.PriceMicroYuanPerCall, &item.OutputCreditCoeffMicro); err != nil {
			return nil, err
		}
		coeffs[item.Name] = item
	}
	return coeffs, rows.Err()
}
