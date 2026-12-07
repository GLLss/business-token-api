package pricing

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func setupSceneDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := "postgres://token:token@localhost:5432/token_gateway?sslmode=disable"
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Skip("postgres unavailable")
	}
	if err := database.Ping(); err != nil {
		database.Close()
		t.Skip("postgres unavailable")
	}
	t.Cleanup(func() { database.Close() })
	_, err = database.Exec(`DELETE FROM ratio_schedules WHERE name LIKE 'scene-test-%'`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = database.Exec(`DELETE FROM holiday_dates WHERE calendar_id IN (SELECT id FROM holiday_calendars WHERE code LIKE 'scene-test-%')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = database.Exec(`DELETE FROM holiday_calendars WHERE code LIKE 'scene-test-%'`)
	if err != nil {
		t.Fatal(err)
	}
	return database
}

func insertSchedule(t *testing.T, database *sql.DB, name, scope string, orgID *int64, scene, timezone string, days []string, start, end string, priority int, calendarID *int64) {
	t.Helper()
	daysSQL := "'{"
	for index, day := range days {
		if index > 0 {
			daysSQL += ","
		}
		daysSQL += day
	}
	daysSQL += "}'::smallint[]"
	var orgArg any
	if orgID != nil {
		orgArg = *orgID
	}
	var id int64
	err := database.QueryRow(`
		INSERT INTO ratio_schedules(name,scope_type,org_id,scene,timezone,days_of_week,start_time,end_time,priority)
		VALUES($1,$2,$3,$4,$5,`+daysSQL+`,$6,$7,$8) RETURNING id`,
		name, scope, orgArg, scene, timezone, start, end, priority).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if calendarID != nil {
		if _, err := database.Exec(`INSERT INTO ratio_schedule_calendars(schedule_id,calendar_id) VALUES($1,$2)`, id, *calendarID); err != nil {
			t.Fatal(err)
		}
	}
}

func insertCalendar(t *testing.T, database *sql.DB, code string, dates map[string]string) int64 {
	t.Helper()
	var id int64
	if err := database.QueryRow(`
		INSERT INTO holiday_calendars(code,name,timezone) VALUES($1,$1,'Asia/Shanghai') RETURNING id`, code).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for date, dayType := range dates {
		if _, err := database.Exec(`INSERT INTO holiday_dates(calendar_id,date,day_type) VALUES($1,$2,$3)`, id, date, dayType); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestResolveSceneWeekdayWindowAndWeekend(t *testing.T) {
	database := setupSceneDatabase(t)
	store := NewStore(database)
	ctx := context.Background()

	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	insertSchedule(t, database, "scene-test-peak", "global", nil, "peak", "Asia/Shanghai",
		[]string{"1", "2", "3", "4", "5"}, "09:00", "18:00", 100, nil)

	// Wednesday 10:00 in Shanghai: peak.
	resolution, err := store.ResolveScene(ctx, 0, time.Date(2027, 6, 16, 10, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "peak" {
		t.Fatalf("expected peak, got %+v", resolution)
	}
	if resolution.ScheduleID == 0 || resolution.Timezone != "Asia/Shanghai" {
		t.Fatalf("expected schedule context, got %+v", resolution)
	}
	// Saturday 10:00: no match, fallback chat.
	resolution, err = store.ResolveScene(ctx, 0, time.Date(2027, 6, 19, 10, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "chat" {
		t.Fatalf("expected weekend fallback, got %+v", resolution)
	}
}

func TestResolveSceneOvernightWindowAndTimezone(t *testing.T) {
	database := setupSceneDatabase(t)
	store := NewStore(database)
	ctx := context.Background()
	insertSchedule(t, database, "scene-test-night", "global", nil, "night", "Asia/Shanghai",
		[]string{"0", "1", "2", "3", "4", "5", "6"}, "22:00", "06:00", 100, nil)

	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	// Thursday 02:00 local (18:00 UTC previous day) is inside 22:00-06:00.
	resolution, err := store.ResolveScene(ctx, 0, time.Date(2027, 6, 17, 2, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "night" {
		t.Fatalf("expected overnight night scene, got %+v", resolution)
	}
	// The same instant expressed in UTC still resolves in schedule timezone.
	resolution, err = store.ResolveScene(ctx, 0, time.Date(2027, 6, 16, 18, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "night" {
		t.Fatalf("expected timezone conversion to keep night scene, got %+v", resolution)
	}
}

func TestResolveSceneHolidayAndMakeupWorkingDay(t *testing.T) {
	database := setupSceneDatabase(t)
	store := NewStore(database)
	ctx := context.Background()

	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	insertSchedule(t, database, "scene-test-regular", "global", nil, "off_peak", "Asia/Shanghai",
		[]string{"0", "1", "2", "3", "4", "5", "6"}, "00:00", "23:59", 100, nil)
	calendarID := insertCalendar(t, database, "scene-test-cal", map[string]string{
		"2027-10-01": "holiday",
		"2027-10-09": "working_day", // Saturday makeup workday.
	})
	insertSchedule(t, database, "scene-test-holiday", "global", nil, "holiday_promo", "Asia/Shanghai",
		[]string{"0", "1", "2", "3", "4", "5", "6"}, "00:00", "23:59", 10, &calendarID)

	// National holiday: bound calendar rule wins, regular rule is skipped.
	resolution, err := store.ResolveScene(ctx, 0, time.Date(2027, 10, 1, 12, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "holiday_promo" {
		t.Fatalf("expected holiday_promo, got %+v", resolution)
	}
	// Makeup working day (Saturday): regular rule applies again.
	resolution, err = store.ResolveScene(ctx, 0, time.Date(2027, 10, 9, 12, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "off_peak" {
		t.Fatalf("expected makeup working day to use regular scene, got %+v", resolution)
	}
}

func TestResolveSceneOrganizationOverridesGlobal(t *testing.T) {
	database := setupSceneDatabase(t)
	store := NewStore(database)
	ctx := context.Background()

	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	insertSchedule(t, database, "scene-test-global", "global", nil, "peak", "Asia/Shanghai",
		[]string{"1", "2", "3", "4", "5"}, "09:00", "18:00", 100, nil)
	var orgID int64
	if err := database.QueryRow(`SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	insertSchedule(t, database, "scene-test-org", "org", &orgID, "vip_peak", "Asia/Shanghai",
		[]string{"1", "2", "3", "4", "5"}, "09:00", "18:00", 100, nil)

	resolution, err := store.ResolveScene(ctx, orgID, time.Date(2027, 6, 16, 10, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "vip_peak" {
		t.Fatalf("expected organization scene vip_peak, got %+v", resolution)
	}
	resolution, err = store.ResolveScene(ctx, 0, time.Date(2027, 6, 16, 10, 0, 0, 0, shanghai))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Scene != "peak" {
		t.Fatalf("expected global scene peak, got %+v", resolution)
	}
}
