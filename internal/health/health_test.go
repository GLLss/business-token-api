package health

import (
	"context"
	"errors"
	"testing"
)

func TestCheckPass(t *testing.T) {
	report := Check(context.Background(), "test", "1.0.0", map[string]Probe{"test": func(context.Context) error { return nil }})
	if report.Status != StatusPass {
		t.Fatalf("expected pass, got %s", report.Status)
	}
}

func TestCheckWarn(t *testing.T) {
	report := Check(context.Background(), "test", "1.0.0", map[string]Probe{"test": func(context.Context) error { return errors.New("down") }})
	if report.Status != StatusWarn {
		t.Fatalf("expected warn, got %s", report.Status)
	}
}
