package commercial

import "testing"

func TestUsageStreaks(t *testing.T) {
	current, longest := usageStreaks([]string{"2026-12-01", "2026-12-02", "2026-12-04", "2026-12-05", "2026-12-06"}, "2026-12-06")
	if current != 3 {
		t.Fatalf("current streak = %d, want 3", current)
	}
	if longest != 3 {
		t.Fatalf("longest streak = %d, want 3", longest)
	}
}
