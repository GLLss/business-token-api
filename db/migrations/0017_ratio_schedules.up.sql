-- M2: time-of-use ratio engine. Schedules resolve request time to a scene tag;
-- ratio_versions remain the single versioned source of billing multipliers.
CREATE TABLE ratio_schedules (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    scope_type TEXT NOT NULL,
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    scene TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    days_of_week SMALLINT[] NOT NULL DEFAULT '{1,2,3,4,5}',
    start_time TIME NOT NULL DEFAULT '09:00',
    end_time TIME NOT NULL DEFAULT '18:00',
    priority INTEGER NOT NULL DEFAULT 100,
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ratio_schedule_scope_check CHECK (scope_type IN ('global','org')),
    CONSTRAINT ratio_schedule_scope_null CHECK ((scope_type='global' AND org_id IS NULL) OR (scope_type='org' AND org_id IS NOT NULL)),
    CONSTRAINT ratio_schedule_status_check CHECK (status IN ('active','disabled')),
    CONSTRAINT ratio_schedule_days_check CHECK (array_ndims(days_of_week)=1 AND cardinality(days_of_week)>0),
    CONSTRAINT ratio_schedule_priority_check CHECK (priority > 0)
);
CREATE INDEX ratio_schedules_lookup_idx ON ratio_schedules(status, priority);

CREATE TABLE holiday_calendars (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT holiday_calendar_status_check CHECK (status IN ('active','disabled'))
);

CREATE TABLE holiday_dates (
    id BIGSERIAL PRIMARY KEY,
    calendar_id BIGINT NOT NULL REFERENCES holiday_calendars(id) ON DELETE CASCADE,
    date DATE NOT NULL,
    day_type TEXT NOT NULL DEFAULT 'holiday',
    name TEXT NOT NULL DEFAULT '',
    CONSTRAINT holiday_date_type_check CHECK (day_type IN ('holiday','working_day')),
    CONSTRAINT holiday_dates_unique UNIQUE (calendar_id, date)
);

CREATE TABLE ratio_schedule_calendars (
    schedule_id BIGINT NOT NULL REFERENCES ratio_schedules(id) ON DELETE CASCADE,
    calendar_id BIGINT NOT NULL REFERENCES holiday_calendars(id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, calendar_id)
);
