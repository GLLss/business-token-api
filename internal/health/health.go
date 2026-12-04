package health

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"time"
)

type Status string

const (
	StatusPass Status = "pass"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

type Dependency struct {
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Latency string `json:"latency"`
	Error   string `json:"error,omitempty"`
}

type Report struct {
	Status            Status       `json:"status"`
	Environment       string       `json:"environment"`
	Version           string       `json:"version"`
	Process           Process      `json:"process"`
	ConfigFingerprint string       `json:"config_fingerprint"`
	Dependencies      []Dependency `json:"dependencies"`
}

type Process struct {
	Service   string `json:"service"`
	PID       int    `json:"pid"`
	StartedAt string `json:"started_at"`
}

type Probe func(ctx context.Context) error

func Check(ctx context.Context, environment, version string, probes map[string]Probe) Report {
	report := Report{Status: StatusPass, Environment: environment, Version: version, Dependencies: []Dependency{}}
	for name, probe := range probes {
		dependency := Dependency{Name: name, Status: StatusPass}
		start := time.Now()
		if probe == nil {
			dependency.Status = StatusWarn
			dependency.Error = "probe not configured"
		} else {
			if err := probe(ctx); err != nil {
				dependency.Status = StatusFail
				dependency.Error = err.Error()
				report.Status = StatusWarn
			}
		}
		dependency.Latency = time.Since(start).String()
		report.Dependencies = append(report.Dependencies, dependency)
	}
	return report
}

func TCPProbe(address string) Probe {
	return func(ctx context.Context) error {
		if address == "" {
			return errors.New("address is empty")
		}
		dialer := net.Dialer{Timeout: 2 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return err
		}
		return conn.Close()
	}
}

func SQLProbe(db *sql.DB) Probe {
	return func(ctx context.Context) error {
		if db == nil {
			return errors.New("database is nil")
		}
		return db.PingContext(ctx)
	}
}
